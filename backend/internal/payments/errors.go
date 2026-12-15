package payments

import "errors"

var (
	// ErrManualApprovalRequired is returned by providers that do not support
	// automated API-initiated deposits or payouts (Telebirr, CBE Birr).
	// The caller should keep the record PENDING and route it to the admin queue.
	ErrManualApprovalRequired = errors.New("provider requires manual approval")

	// ErrInvalidSignature is returned when webhook HMAC/token verification fails.
	ErrInvalidSignature = errors.New("invalid webhook signature")

	// ErrDuplicateTransaction is returned when a provider_txn_id has already
	// been credited, ensuring idempotent webhook processing.
	ErrDuplicateTransaction = errors.New("transaction already processed")

	// ErrProviderUnavailable is returned when the provider API is unreachable
	// and the caller should fall back to manual-approval mode.
	ErrProviderUnavailable = errors.New("payment provider temporarily unavailable")
)
