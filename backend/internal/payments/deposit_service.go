package payments

// DepositService owns the full deposit lifecycle:
//
//  1. Initiate — validate amount, pick the right provider, write a PENDING row,
//     fire the provider API (or flag as manual-approval).
//  2. Confirm — called from a webhook handler after signature verification;
//     credits the wallet atomically, idempotent on provider_txn_id.
//  3. Fail — marks the row FAILED; no wallet movement.
//
// It also implements the DepositLookup interface that the existing MPesaHandler
// (mpesa_handlers.go) uses, so that code path continues to work unchanged.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/repository/postgres"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// DepositService manages the full deposit lifecycle for all providers.
type DepositService struct {
	db          *sql.DB
	walletSvc   *wallet.Service
	mpesaRepo   *postgres.MPesaDepositRepository
	fwRepo      *postgres.FlutterwaveDepositRepository
	providers   map[string]Provider
	minDeposit  decimal.Decimal
}

// NewDepositService constructs the service.
// providers is a map of provider.Name() → Provider, e.g. "MPESA" → mpesaProvider.
func NewDepositService(
	db *sql.DB,
	walletSvc *wallet.Service,
	mpesaRepo *postgres.MPesaDepositRepository,
	fwRepo *postgres.FlutterwaveDepositRepository,
	providers map[string]Provider,
	minDeposit decimal.Decimal,
) *DepositService {
	if minDeposit.IsZero() {
		minDeposit = decimal.NewFromInt(10)
	}
	return &DepositService{
		db:         db,
		walletSvc:  walletSvc,
		mpesaRepo:  mpesaRepo,
		fwRepo:     fwRepo,
		providers:  providers,
		minDeposit: minDeposit,
	}
}

// ─── InitiateDepositResult ───────────────────────────────────────────────────

// InitiateResult is the caller-facing response from Initiate.
type InitiateResult struct {
	TransactionID string
	CheckoutID    string   // provider's checkout/checkout request ID
	RedirectURL   string   // non-empty for hosted-checkout providers
	Status        string   // "PENDING" always
	Method        string   // normalised provider name
	IsManual      bool     // true if admin approval is needed (Telebirr, CBE)
}

// ─── Initiate ────────────────────────────────────────────────────────────────

// Initiate starts a deposit.  It writes the pending record and, for automated
// providers, calls their API.  For manual providers it returns IsManual=true so
// the handler can show the player the bank-transfer instructions.
func (s *DepositService) Initiate(ctx context.Context, userID uuid.UUID, req DepositRequest) (*InitiateResult, error) {
	if req.Amount.LessThan(s.minDeposit) {
		return nil, fmt.Errorf("minimum deposit is %s", s.minDeposit.StringFixed(2))
	}

	provider, ok := s.providers[req.CountryCode+"_"+req.Currency]
	if !ok {
		// Fall back to the provider registered under just its name.
		// The gateway sets CountryCode on req before calling here.
		provider = s.pickProviderForCountry(req.CountryCode)
	}
	if provider == nil {
		// No configured provider — write a PENDING transaction for manual approval.
		txnID, err := s.writePendingTransaction(ctx, userID, req.Amount, "MANUAL", req.Reference)
		if err != nil {
			return nil, err
		}
		return &InitiateResult{
			TransactionID: txnID.String(),
			Status:        "PENDING",
			Method:        "MANUAL",
			IsManual:      true,
		}, nil
	}

	reference := req.Reference
	if reference == "" {
		reference = "DEP-" + uuid.New().String()[:8]
	}
	req.Reference = reference

	// Try the provider API.  On ErrManualApprovalRequired or ErrProviderUnavailable
	// we fall through to writing a PENDING record for the admin queue.
	var checkoutID, redirectURL string
	isManual := false

	provResp, err := provider.InitiateDeposit(ctx, req)
	switch {
	case err == nil:
		checkoutID = provResp.CheckoutID
		redirectURL = provResp.RedirectURL
	case errors.Is(err, ErrManualApprovalRequired), errors.Is(err, ErrProviderUnavailable):
		isManual = true
	default:
		return nil, fmt.Errorf("deposit initiation failed (%s): %w", provider.Name(), err)
	}

	// Persist to the appropriate provider table + transactions.
	txnID, storeErr := s.storeInitiatedDeposit(ctx, userID, provider.Name(), reference, checkoutID, req, isManual)
	if storeErr != nil {
		return nil, storeErr
	}

	return &InitiateResult{
		TransactionID: txnID.String(),
		CheckoutID:    checkoutID,
		RedirectURL:   redirectURL,
		Status:        "PENDING",
		Method:        provider.Name(),
		IsManual:      isManual,
	}, nil
}

// ─── Confirm ─────────────────────────────────────────────────────────────────

// Confirm is called by the webhook handler after it has verified the provider
// signature.  It credits the wallet atomically and marks the deposit COMPLETED.
// Idempotent: if providerTxnID has already been processed, returns nil.
func (s *DepositService) Confirm(ctx context.Context, evt *WebhookEvent) error {
	if evt.ProviderTxnID != "" && s.db != nil {
		var exists bool
		_ = s.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM transactions WHERE provider_txn_id = $1 AND status = 'COMPLETED')`,
			evt.ProviderTxnID,
		).Scan(&exists)
		if exists {
			return ErrDuplicateTransaction
		}
	}

	// Look up the pending deposit row by CheckoutID (or Reference).
	userID, amount, txnUUID, err := s.findPendingDeposit(ctx, evt)
	if err != nil {
		return fmt.Errorf("confirm deposit: lookup: %w", err)
	}

	// Use the amount from the wallet record if the webhook omits it.
	creditAmount := evt.Amount
	if creditAmount.IsZero() {
		creditAmount = amount
	}

	refID := txnUUID
	_, creditErr := s.walletSvc.Credit(ctx, userID, creditAmount, wallet.Movement{
		Type:          domain.TransactionTypeDeposit,
		ReferenceID:   &refID,
		ReferenceType: "DEPOSIT",
		ProviderName:  evt.Provider,
		ProviderTxnID: evt.ProviderTxnID,
		Description:   fmt.Sprintf("%s deposit confirmed", evt.Provider),
		CountryCode:   evt.Currency, // best-effort; country is on the user record
	})
	if creditErr != nil {
		return fmt.Errorf("confirm deposit: credit wallet: %w", creditErr)
	}

	// Mark the pending transaction COMPLETED.
	if s.db != nil {
		_, _ = s.db.ExecContext(ctx, `
			UPDATE transactions
			SET status = 'COMPLETED',
			    provider_txn_id = $1,
			    completed_at = NOW()
			WHERE id = $2 AND status = 'PENDING'`,
			evt.ProviderTxnID, txnUUID,
		)
	}

	// Mark the provider-specific table row.
	s.markProviderDepositCompleted(ctx, evt)
	return nil
}

// ─── Fail ─────────────────────────────────────────────────────────────────────

// Fail marks a deposit FAILED without touching the wallet.
func (s *DepositService) Fail(ctx context.Context, evt *WebhookEvent) error {
	_, _, txnUUID, err := s.findPendingDeposit(ctx, evt)
	if err != nil {
		return nil // row may not exist — silent no-op
	}

	if s.db != nil {
		_, _ = s.db.ExecContext(ctx, `
			UPDATE transactions
			SET status = 'FAILED', completed_at = NOW()
			WHERE id = $1 AND status = 'PENDING'`,
			txnUUID,
		)
	}

	s.markProviderDepositFailed(ctx, evt)
	return nil
}

// ─── DepositLookup interface (used by legacy mpesa_handlers.go) ──────────────

// FindByCheckoutID resolves a Daraja CheckoutRequestID to the initiating user.
func (s *DepositService) FindByCheckoutID(ctx context.Context, checkoutID string) (uuid.UUID, decimal.Decimal, error) {
	if s.mpesaRepo == nil {
		return uuid.Nil, decimal.Zero, fmt.Errorf("mpesa repository not available")
	}
	dep, err := s.mpesaRepo.GetByCheckoutRequestID(ctx, checkoutID)
	if err != nil {
		return uuid.Nil, decimal.Zero, err
	}
	return dep.UserID, dep.Amount, nil
}

// MarkCompleted marks the mpesa_deposits row completed (called by legacy handler).
func (s *DepositService) MarkCompleted(ctx context.Context, checkoutID, providerTxnID string) error {
	if s.mpesaRepo == nil {
		return nil
	}
	dep, err := s.mpesaRepo.GetByCheckoutRequestID(ctx, checkoutID)
	if err != nil {
		return err
	}
	now := time.Now()
	return s.mpesaRepo.UpdateStatus(ctx, dep.ID, domain.MPesaDepositStatusCompleted,
		&providerTxnID, &now, nil, nil)
}

// MarkFailed marks the mpesa_deposits row failed (called by legacy handler).
func (s *DepositService) MarkFailed(ctx context.Context, checkoutID, reason string) error {
	if s.mpesaRepo == nil {
		return nil
	}
	dep, err := s.mpesaRepo.GetByCheckoutRequestID(ctx, checkoutID)
	if err != nil {
		return err
	}
	code := "1"
	return s.mpesaRepo.UpdateStatus(ctx, dep.ID, domain.MPesaDepositStatusFailed,
		nil, nil, &code, &reason)
}

// ─── internal helpers ─────────────────────────────────────────────────────────

func (s *DepositService) pickProviderForCountry(countryCode string) Provider {
	// Priority order per country:
	switch countryCode {
	case "KE":
		if p, ok := s.providers["MPESA"]; ok {
			return p
		}
	case "NG":
		if p, ok := s.providers["FLUTTERWAVE"]; ok {
			return p
		}
	case "GH":
		if p, ok := s.providers["FLUTTERWAVE"]; ok {
			return p
		}
	case "ET":
		// Ethiopian providers are manual-approval only.
		if p, ok := s.providers["TELEBIRR"]; ok {
			return p
		}
		if p, ok := s.providers["CBE"]; ok {
			return p
		}
	}
	return nil
}

// storeInitiatedDeposit writes both the transactions row (PENDING) and the
// provider-specific audit row.
func (s *DepositService) storeInitiatedDeposit(
	ctx context.Context,
	userID uuid.UUID,
	providerName, reference, checkoutID string,
	req DepositRequest,
	isManual bool,
) (uuid.UUID, error) {
	txnUUID := uuid.New()

	if s.db == nil {
		return txnUUID, nil // in-memory mode — no DB persistence
	}

	// Write to transactions table.
	var walletID uuid.UUID
	var currency string
	var currentBalance decimal.Decimal
	_ = s.db.QueryRowContext(ctx,
		`SELECT id, currency, balance FROM wallets WHERE user_id = $1`, userID,
	).Scan(&walletID, &currency, &currentBalance)

	country := req.CountryCode
	if country == "" {
		country = "ET"
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO transactions (
			id, wallet_id, user_id, type, amount, currency,
			balance_before, balance_after,
			reference_type, provider_txn_id, provider_name,
			status, description, created_at, country_code
		) VALUES ($1, $2, $3, 'DEPOSIT', $4, $5, $6, $6, 'DEPOSIT', $7, $8, 'PENDING', $9, NOW(), $10)`,
		txnUUID, walletID, userID, req.Amount, currency,
		currentBalance,
		reference, providerName,
		fmt.Sprintf("Deposit via %s (ref: %s)", providerName, reference),
		country,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("store deposit transaction: %w", err)
	}

	// Write M-Pesa-specific audit row.
	if providerName == "MPESA" && s.mpesaRepo != nil && checkoutID != "" {
		mpDep := &domain.MPesaDeposit{
			ID:                uuid.New(),
			UserID:            userID,
			PhoneNumber:       req.Phone,
			Amount:            req.Amount,
			Currency:          "KES",
			Status:            domain.MPesaDepositStatusPending,
			Reference:         reference,
			Description:       "M-Pesa STK deposit",
			CheckoutRequestID: checkoutID,
			CreatedAt:         time.Now().UTC(),
			UpdatedAt:         time.Now().UTC(),
		}
		_ = s.mpesaRepo.Create(ctx, mpDep)
	}

	return txnUUID, nil
}

func (s *DepositService) writePendingTransaction(
	ctx context.Context,
	userID uuid.UUID,
	amount decimal.Decimal,
	providerName, reference string,
) (uuid.UUID, error) {
	txnUUID := uuid.New()
	if s.db == nil {
		return txnUUID, nil
	}
	var walletID uuid.UUID
	var currency string
	var bal decimal.Decimal
	_ = s.db.QueryRowContext(ctx,
		`SELECT id, currency, balance FROM wallets WHERE user_id = $1`, userID,
	).Scan(&walletID, &currency, &bal)

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO transactions (
			id, wallet_id, user_id, type, amount, currency,
			balance_before, balance_after,
			reference_type, provider_txn_id, provider_name,
			status, description, created_at, country_code
		) VALUES ($1, $2, $3, 'DEPOSIT', $4, $5, $6, $6, 'DEPOSIT', $7, $8, 'PENDING', $9, NOW(), 'ET')`,
		txnUUID, walletID, userID, amount, currency, bal,
		reference, providerName,
		fmt.Sprintf("Deposit via %s (manual)", providerName),
	)
	return txnUUID, err
}

// findPendingDeposit resolves a WebhookEvent to the wallet user and pending
// transaction UUID by searching CheckoutID then Reference across all tables.
func (s *DepositService) findPendingDeposit(ctx context.Context, evt *WebhookEvent) (uuid.UUID, decimal.Decimal, uuid.UUID, error) {
	if s.db == nil {
		return uuid.Nil, decimal.Zero, uuid.Nil, fmt.Errorf("no database connection")
	}

	// Try M-Pesa provider table first (most specific).
	if evt.Provider == "MPESA" && s.mpesaRepo != nil && evt.CheckoutID != "" {
		dep, err := s.mpesaRepo.GetByCheckoutRequestID(ctx, evt.CheckoutID)
		if err == nil {
			txnUUID := s.lookupTransactionByProviderRef(ctx, dep.CheckoutRequestID, dep.Reference)
			return dep.UserID, dep.Amount, txnUUID, nil
		}
	}

	// Fall back to transactions table by provider_txn_id or reference.
	var userID uuid.UUID
	var amount decimal.Decimal
	var txnUUID uuid.UUID

	row := s.db.QueryRowContext(ctx, `
		SELECT user_id, ABS(amount), id
		FROM transactions
		WHERE (provider_txn_id = $1 OR provider_txn_id = $2)
		  AND type = 'DEPOSIT' AND status = 'PENDING'
		LIMIT 1`,
		evt.CheckoutID, evt.Reference,
	)
	err := row.Scan(&userID, &amount, &txnUUID)
	if err == nil {
		return userID, amount, txnUUID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, decimal.Zero, uuid.Nil, err
	}

	return uuid.Nil, decimal.Zero, uuid.Nil, fmt.Errorf("pending deposit not found for event %+v", evt)
}

func (s *DepositService) lookupTransactionByProviderRef(ctx context.Context, checkoutID, reference string) uuid.UUID {
	var id uuid.UUID
	_ = s.db.QueryRowContext(ctx, `
		SELECT id FROM transactions
		WHERE provider_txn_id IN ($1, $2) AND type = 'DEPOSIT' AND status = 'PENDING'
		LIMIT 1`, checkoutID, reference,
	).Scan(&id)
	return id
}

func (s *DepositService) markProviderDepositCompleted(ctx context.Context, evt *WebhookEvent) {
	if evt.Provider == "MPESA" && s.mpesaRepo != nil && evt.CheckoutID != "" {
		dep, err := s.mpesaRepo.GetByCheckoutRequestID(ctx, evt.CheckoutID)
		if err == nil {
			now := time.Now()
			_ = s.mpesaRepo.UpdateStatus(ctx, dep.ID, domain.MPesaDepositStatusCompleted,
				&evt.ProviderTxnID, &now, nil, nil)
		}
	}
}

func (s *DepositService) markProviderDepositFailed(ctx context.Context, evt *WebhookEvent) {
	if evt.Provider == "MPESA" && s.mpesaRepo != nil && evt.CheckoutID != "" {
		dep, err := s.mpesaRepo.GetByCheckoutRequestID(ctx, evt.CheckoutID)
		if err == nil {
			code := "1"
			reason := "Payment failed"
			_ = s.mpesaRepo.UpdateStatus(ctx, dep.ID, domain.MPesaDepositStatusFailed,
				nil, nil, &code, &reason)
		}
	}
}
