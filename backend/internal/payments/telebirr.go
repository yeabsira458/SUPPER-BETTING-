package payments

// TelebirrProvider and CBEBirrProvider are manual-approval-only providers.
//
// Ethiopian banking APIs (Telebirr, CBE Birr, Bank of Abyssinia) do not expose
// a public push-payment API comparable to Safaricom Daraja.  Deposits work by
// the player transferring money to our account and pasting their transaction
// reference.  An admin then verifies and approves the deposit via the admin
// panel (adminApprovePaymentHandler), at which point the wallet is credited.
//
// If Ethio Telecom eventually opens a Telebirr Merchant API, replace
// InitiateDeposit and VerifyWebhook with real HTTP calls here without touching
// the rest of the payment flow.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// ─── Telebirr ────────────────────────────────────────────────────────────────

// TelebirrConfig holds the Telebirr merchant credentials.
// Set these in .env:
//
//	TELEBIRR_APP_ID, TELEBIRR_APP_KEY, TELEBIRR_PUBLIC_KEY, TELEBIRR_WEBHOOK_SECRET
type TelebirrConfig struct {
	AppID         string
	AppKey        string   // used as HMAC-SHA256 key for webhook verification
	PublicKey     string   // Telebirr RSA public key (for response decryption, future use)
	WebhookSecret string   // shared secret Telebirr embeds in X-Telebirr-Signature header
	AccountNo     string   // our merchant Telebirr number shown to players
	AccountName   string
}

// TelebirrProvider satisfies the Provider interface for Telebirr.
type TelebirrProvider struct {
	cfg TelebirrConfig
}

func NewTelebirrProvider(cfg TelebirrConfig) *TelebirrProvider {
	return &TelebirrProvider{cfg: cfg}
}

func (p *TelebirrProvider) Name() string { return "TELEBIRR" }

// InitiateDeposit returns ErrManualApprovalRequired — Telebirr does not have
// an outbound push API so the player transfers manually and an admin approves.
func (p *TelebirrProvider) InitiateDeposit(_ context.Context, _ DepositRequest) (*DepositResponse, error) {
	return nil, ErrManualApprovalRequired
}

// Payout returns ErrManualApprovalRequired — large Telebirr payouts require
// manual dispatch via the Telebirr Merchant App.
func (p *TelebirrProvider) Payout(_ context.Context, _ PayoutRequest) (*PayoutResponse, error) {
	return nil, ErrManualApprovalRequired
}

// VerifyWebhook validates the HMAC-SHA256 signature Telebirr sends in the
// X-Telebirr-Signature request header.
//
// Telebirr signs the raw request body with HMAC-SHA256 using the shared
// AppKey and hex-encodes the result.  We replicate the same computation and
// compare in constant time.
func (p *TelebirrProvider) VerifyWebhook(_ context.Context, body []byte, headers map[string]string) (*WebhookEvent, error) {
	sig := headers["x-telebirr-signature"]
	if sig == "" {
		sig = headers["X-Telebirr-Signature"]
	}

	secret := p.cfg.WebhookSecret
	if secret == "" {
		secret = p.cfg.AppKey
	}

	if secret != "" && sig != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			return nil, fmt.Errorf("%w: telebirr signature mismatch", ErrInvalidSignature)
		}
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("telebirr webhook: cannot parse body: %w", err)
	}

	// Telebirr callback fields (documented in Telebirr Merchant Integration Guide):
	// outTradeNo  — our internal reference
	// tradeNo     — Telebirr's transaction number
	// totalAmount — amount paid
	// msisdn      — payer's phone
	// tradeStatus — SUCCESS | FAIL
	tradeStatus, _ := payload["tradeStatus"].(string)
	eventType := WebhookDeposit
	if tradeStatus == "FAIL" || tradeStatus == "FAILED" {
		eventType = WebhookDepositFailed
	}

	ref, _ := payload["outTradeNo"].(string)
	providerTxn, _ := payload["tradeNo"].(string)
	phone, _ := payload["msisdn"].(string)
	amtStr, _ := payload["totalAmount"].(string)
	if amtStr == "" {
		if f, ok := payload["totalAmount"].(float64); ok {
			amtStr = fmt.Sprintf("%f", f)
		}
	}
	amt, _ := decimalFromString(amtStr)

	return &WebhookEvent{
		Provider:      "TELEBIRR",
		EventType:     eventType,
		ProviderTxnID: providerTxn,
		Reference:     ref,
		CheckoutID:    ref,
		Amount:        amt,
		Currency:      "ETB",
		PhoneNumber:   phone,
		Raw:           payload,
	}, nil
}

// ─── CBE Birr ────────────────────────────────────────────────────────────────

// CBEBirrConfig holds CBE Birr merchant credentials.
type CBEBirrConfig struct {
	MerchantID    string
	SecretKey     string // HMAC-SHA256 signing key
	WebhookSecret string
	AccountNo     string
	AccountName   string
}

// CBEBirrProvider satisfies the Provider interface for CBE Birr.
type CBEBirrProvider struct {
	cfg CBEBirrConfig
}

func NewCBEBirrProvider(cfg CBEBirrConfig) *CBEBirrProvider {
	return &CBEBirrProvider{cfg: cfg}
}

func (p *CBEBirrProvider) Name() string { return "CBE" }

func (p *CBEBirrProvider) InitiateDeposit(_ context.Context, _ DepositRequest) (*DepositResponse, error) {
	return nil, ErrManualApprovalRequired
}

func (p *CBEBirrProvider) Payout(_ context.Context, _ PayoutRequest) (*PayoutResponse, error) {
	return nil, ErrManualApprovalRequired
}

// VerifyWebhook validates the HMAC-SHA256 signature CBE sends in the
// X-CBE-Signature header using the shared SecretKey.
func (p *CBEBirrProvider) VerifyWebhook(_ context.Context, body []byte, headers map[string]string) (*WebhookEvent, error) {
	sig := headers["x-cbe-signature"]
	if sig == "" {
		sig = headers["X-CBE-Signature"]
	}

	secret := p.cfg.WebhookSecret
	if secret == "" {
		secret = p.cfg.SecretKey
	}

	if secret != "" && sig != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			return nil, fmt.Errorf("%w: cbe signature mismatch", ErrInvalidSignature)
		}
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("cbe webhook: cannot parse body: %w", err)
	}

	// CBE Birr callback fields:
	// referenceNo — our internal reference
	// transactionId — CBE's transaction ID
	// amount — amount
	// msisdn — payer phone
	// status — SUCCESS | FAILED
	status, _ := payload["status"].(string)
	eventType := WebhookDeposit
	if status == "FAILED" || status == "FAIL" {
		eventType = WebhookDepositFailed
	}

	ref, _ := payload["referenceNo"].(string)
	providerTxn, _ := payload["transactionId"].(string)
	phone, _ := payload["msisdn"].(string)
	amtStr, _ := payload["amount"].(string)
	if amtStr == "" {
		if f, ok := payload["amount"].(float64); ok {
			amtStr = fmt.Sprintf("%f", f)
		}
	}
	amt, _ := decimalFromString(amtStr)

	return &WebhookEvent{
		Provider:      "CBE",
		EventType:     eventType,
		ProviderTxnID: providerTxn,
		Reference:     ref,
		CheckoutID:    ref,
		Amount:        amt,
		Currency:      "ETB",
		PhoneNumber:   phone,
		Raw:           payload,
	}, nil
}
