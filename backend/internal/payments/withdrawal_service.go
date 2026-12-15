package payments

// WithdrawalService owns the full withdrawal lifecycle:
//
//  1. Submit — validate amount, reserve funds via wallet.Service.Debit (PENDING),
//     write the PENDING transaction row.
//     - If amount < autoThreshold AND the provider supports B2C: dispatch Payout,
//       mark transaction COMPLETED immediately.
//     - Otherwise: leave PENDING → admin approves via adminApprovePaymentHandler.
//
//  2. ConfirmPayout — called when a B2C result webhook arrives; marks COMPLETED.
//
//  3. FailPayout — called when a B2C timeout/failure webhook arrives; refunds
//     the reserved funds back to the wallet and marks CANCELLED.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// WithdrawalService manages the full withdrawal lifecycle for all providers.
type WithdrawalService struct {
	db            *sql.DB
	walletSvc     *wallet.Service
	providers     map[string]Provider
	autoThreshold decimal.Decimal // withdrawals below this are auto-dispatched
}

// NewWithdrawalService constructs the service.
// autoThreshold: amounts strictly less than this are auto-dispatched (B2C/transfer).
// Pass decimal.Zero to disable auto-dispatch entirely (all manual).
func NewWithdrawalService(
	db *sql.DB,
	walletSvc *wallet.Service,
	providers map[string]Provider,
	autoThreshold decimal.Decimal,
) *WithdrawalService {
	if autoThreshold.IsZero() {
		autoThreshold = decimal.NewFromFloat(200)
	}
	return &WithdrawalService{
		db:            db,
		walletSvc:     walletSvc,
		providers:     providers,
		autoThreshold: autoThreshold,
	}
}

// ─── WithdrawalResult ────────────────────────────────────────────────────────

// WithdrawalResult is the caller-facing response from Submit.
type WithdrawalResult struct {
	TransactionID     string
	Status            string   // "PENDING" | "COMPLETED"
	RequiresApproval  bool
	NewBalance        decimal.Decimal
}

// ─── Submit ──────────────────────────────────────────────────────────────────

type WithdrawalRequest struct {
	UserID      uuid.UUID
	Amount      decimal.Decimal
	CountryCode string
	Currency    string
	Phone       string   // destination phone / account number
	AccountName string
	ProviderHint string  // optional override (e.g. "MPESA", "TELEBIRR")
	ResultURL   string
	TimeoutURL  string
}

// Submit reserves funds and, where eligible, dispatches the payout.
func (s *WithdrawalService) Submit(ctx context.Context, req WithdrawalRequest) (*WithdrawalResult, error) {
	const minWithdrawal = 50.0
	if req.Amount.LessThan(decimal.NewFromFloat(minWithdrawal)) {
		return nil, fmt.Errorf("minimum withdrawal is %.0f", minWithdrawal)
	}

	country := strings.ToUpper(req.CountryCode)
	if country == "" {
		country = "ET"
	}

	// 1. Reserve funds (atomic debit, creates a PENDING transaction).
	desc := fmt.Sprintf("Withdraw to %s (%s)", req.Phone, req.ProviderHint)
	txn, err := s.walletSvc.Debit(ctx, req.UserID, req.Amount, wallet.Movement{
		Type:          domain.TransactionTypeWithdrawal,
		ReferenceType: "WITHDRAWAL",
		Description:   desc,
		ProviderName:  req.ProviderHint,
		ProviderTxnID: req.Phone,
		CountryCode:   country,
	})
	if err != nil {
		return nil, fmt.Errorf("withdraw: reserve funds: %w", err)
	}

	// Mark the wallet transaction as PENDING (wallet service writes COMPLETED by
	// default; we override here to signal the admin queue).
	if s.db != nil {
		_, _ = s.db.ExecContext(ctx,
			`UPDATE transactions SET status = 'PENDING', completed_at = NULL WHERE id = $1`,
			txn.ID,
		)
	}

	// 2. Decide auto-dispatch vs manual review.
	requiresApproval := true
	if req.Amount.LessThan(s.autoThreshold) {
		provider := s.pickProviderForCountry(country, req.ProviderHint)
		if provider != nil {
			payoutResp, payoutErr := provider.Payout(ctx, PayoutRequest{
				UserID:      req.UserID,
				Reference:   txn.ID.String(),
				Phone:       req.Phone,
				Amount:      req.Amount,
				Currency:    req.Currency,
				CountryCode: country,
				ResultURL:   req.ResultURL,
				TimeoutURL:  req.TimeoutURL,
			})
			switch {
			case payoutErr == nil:
				// Auto-dispatch succeeded: mark COMPLETED now.
				requiresApproval = false
				if s.db != nil {
					_, _ = s.db.ExecContext(ctx, `
						UPDATE transactions
						SET status = 'COMPLETED',
						    provider_txn_id = $1,
						    completed_at    = NOW()
						WHERE id = $2`, payoutResp.ConversationID, txn.ID)
				}
			case errors.Is(payoutErr, ErrManualApprovalRequired),
				errors.Is(payoutErr, ErrProviderUnavailable):
				// Fall through — stays PENDING for admin review.
			default:
				// Hard provider error — refund and surface to caller.
				s.refundReserved(ctx, req.UserID, req.Amount, txn.ID, country, "payout dispatch failed: "+payoutErr.Error())
				return nil, fmt.Errorf("withdraw: payout dispatch: %w", payoutErr)
			}
		}
	}

	status := "PENDING"
	if !requiresApproval {
		status = "COMPLETED"
	}

	return &WithdrawalResult{
		TransactionID:    txn.ID.String(),
		Status:           status,
		RequiresApproval: requiresApproval,
		NewBalance:       txn.BalanceAfter,
	}, nil
}

// ─── ConfirmPayout ───────────────────────────────────────────────────────────

// ConfirmPayout is called when a B2C result webhook arrives confirming success.
// It marks the PENDING transaction COMPLETED.  Idempotent.
func (s *WithdrawalService) ConfirmPayout(ctx context.Context, evt *WebhookEvent) error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE transactions
		SET status = 'COMPLETED',
		    provider_txn_id = $1,
		    completed_at    = NOW()
		WHERE provider_txn_id = $2 AND status = 'PENDING' AND type = 'WITHDRAWAL'`,
		evt.ProviderTxnID, evt.Reference,
	)
	return err
}

// ─── FailPayout ──────────────────────────────────────────────────────────────

// FailPayout is called when a B2C timeout or failure webhook arrives.
// It refunds the reserved funds and marks the transaction CANCELLED.
func (s *WithdrawalService) FailPayout(ctx context.Context, evt *WebhookEvent) error {
	if s.db == nil {
		return nil
	}

	var userID uuid.UUID
	var amount decimal.Decimal
	var txnUUID uuid.UUID
	var country string
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id, ABS(amount), id, country_code
		FROM transactions
		WHERE provider_txn_id = $1 AND type = 'WITHDRAWAL' AND status = 'PENDING'
		LIMIT 1`, evt.Reference,
	).Scan(&userID, &amount, &txnUUID, &country)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil // already processed or not found — silent
		}
		return err
	}

	s.refundReserved(ctx, userID, amount, txnUUID, country, "B2C payout failed")
	return nil
}

// ─── internal helpers ─────────────────────────────────────────────────────────

func (s *WithdrawalService) pickProviderForCountry(countryCode, hint string) Provider {
	if hint != "" {
		if p, ok := s.providers[strings.ToUpper(hint)]; ok {
			return p
		}
	}
	switch countryCode {
	case "KE":
		if p, ok := s.providers["MPESA"]; ok {
			return p
		}
	case "NG", "GH":
		if p, ok := s.providers["FLUTTERWAVE"]; ok {
			return p
		}
	}
	return nil
}

// refundReserved credits the wallet back for a failed/rejected withdrawal and
// marks the original transaction CANCELLED.
func (s *WithdrawalService) refundReserved(
	ctx context.Context,
	userID uuid.UUID,
	amount decimal.Decimal,
	txnUUID uuid.UUID,
	countryCode, reason string,
) {
	refID := txnUUID
	_, _ = s.walletSvc.Credit(ctx, userID, amount, wallet.Movement{
		Type:          domain.TransactionTypeBetRefund,
		ReferenceID:   &refID,
		ReferenceType: "WITHDRAWAL_REFUND",
		Description:   "Withdrawal refund: " + reason,
		CountryCode:   countryCode,
	})
	if s.db != nil {
		_, _ = s.db.ExecContext(ctx, `
			UPDATE transactions
			SET status = 'CANCELLED', completed_at = NOW()
			WHERE id = $1 AND status = 'PENDING'`, txnUUID)
	}
}
