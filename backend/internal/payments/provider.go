// Package payments provides a unified interface for all payment providers
// (Telebirr, CBE Birr, M-Pesa Daraja, Flutterwave).
//
// Flow for deposits:
//
//	POST /payments/deposit → DepositService.Initiate
//	    → Provider.InitiateDeposit   (may be a no-op for manual-approval providers)
//	    → write PENDING row in transactions + provider table
//	    ← return {status: PENDING, reference_id}
//
//	Provider webhook arrives → WebhookHandler verifies signature
//	    → DepositService.Confirm(providerTxnID)
//	        → wallet.Service.Credit  (atomic, idempotent on provider_txn_id)
//	        → update transaction to COMPLETED
//
// Flow for withdrawals:
//
//	POST /payments/withdraw → WithdrawalService.Submit
//	    → reserve funds (wallet.Service.Debit → PENDING)
//	    → if amount < threshold AND provider supports auto-payout:
//	           Provider.Payout → update to COMPLETED
//	    → else stay PENDING → admin approves via existing adminApprovePaymentHandler
package payments

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Provider is the minimal interface every payment adapter must satisfy.
// Providers that only support manual transfers (Telebirr, CBE Birr) return
// ErrManualApprovalRequired from InitiateDeposit and Payout; the caller
// keeps the record PENDING and routes it to the admin queue.
type Provider interface {
	// Name returns the provider identifier used in DB records (e.g. "MPESA").
	Name() string

	// InitiateDeposit asks the provider to push a payment request to the user
	// (e.g. STK Push for M-Pesa, hosted checkout for Flutterwave).
	// For manual providers this is a no-op that returns nil, nil.
	InitiateDeposit(ctx context.Context, req DepositRequest) (*DepositResponse, error)

	// Payout dispatches a real B2C / transfer to the user's account.
	// For manual providers this returns ErrManualApprovalRequired.
	Payout(ctx context.Context, req PayoutRequest) (*PayoutResponse, error)

	// VerifyWebhook validates the raw body and provider-specific signature
	// header, then extracts the event details.  Returns ErrInvalidSignature on
	// HMAC/token mismatch.
	VerifyWebhook(ctx context.Context, body []byte, headers map[string]string) (*WebhookEvent, error)
}

// DepositRequest carries user and payment details for initiating a deposit.
type DepositRequest struct {
	UserID      uuid.UUID
	Reference   string          // our internal reference stored in provider table
	Phone       string          // normalised international format, e.g. "254712345678"
	Email       string
	Amount      decimal.Decimal
	Currency    string
	CallbackURL string // webhook URL the provider should POST back to
	RedirectURL string // for hosted-checkout flows (Flutterwave)
	CountryCode string
}

// DepositResponse is what the provider returns after initiating a deposit.
type DepositResponse struct {
	// CheckoutID is the provider's reference for async reconciliation,
	// e.g. Daraja CheckoutRequestID or Flutterwave transaction_id.
	CheckoutID    string
	MerchantReqID string
	// RedirectURL is populated for hosted-checkout providers.
	RedirectURL string
	// Raw is the full provider response for audit logging.
	Raw map[string]any
}

// PayoutRequest carries details for a B2C / outbound transfer.
type PayoutRequest struct {
	UserID      uuid.UUID
	Reference   string
	Phone       string
	Email       string
	Amount      decimal.Decimal
	Currency    string
	CountryCode string
	ResultURL   string
	TimeoutURL  string
}

// PayoutResponse is the provider's immediate acknowledgement of a payout.
type PayoutResponse struct {
	ConversationID string
	Raw            map[string]any
}

// WebhookEvent is the normalised event extracted from a provider callback.
type WebhookEvent struct {
	Provider      string
	EventType     WebhookEventType
	ProviderTxnID string          // the provider's transaction ID (receipt number, flw_ref, etc.)
	CheckoutID    string          // our reference or the provider's checkout request ID
	Reference     string          // our internal reference embedded in the payment
	Amount        decimal.Decimal
	Currency      string
	PhoneNumber   string
	Raw           map[string]any
}

// WebhookEventType is the event category.
type WebhookEventType string

const (
	WebhookDeposit         WebhookEventType = "DEPOSIT"
	WebhookDepositFailed   WebhookEventType = "DEPOSIT_FAILED"
	WebhookPayoutCompleted WebhookEventType = "PAYOUT_COMPLETED"
	WebhookPayoutFailed    WebhookEventType = "PAYOUT_FAILED"
)
