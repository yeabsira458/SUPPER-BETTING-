package payments

// FlutterwaveProvider wraps the existing tenant/ng and tenant/gh Flutterwave
// adapters and exposes a unified Provider interface.  It supports Nigeria (NGN)
// and Ghana (GHS) via the same Flutterwave account; the currency field on the
// request determines which payment option is surfaced.
//
// Deposit flow:
//   1. InitiateDeposit → creates a Flutterwave hosted-checkout link, returns the
//      redirect URL and Flutterwave transaction reference.
//   2. Player completes payment on Flutterwave's page.
//   3. Flutterwave sends a webhook to POST /api/v1/payments/flutterwave/webhook.
//   4. VerifyWebhook validates the verif-hash header, re-queries Flutterwave to
//      confirm the transaction is "successful", then returns a WebhookEvent.
//   5. DepositService.Confirm credits the wallet atomically.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// FlutterwaveProviderConfig holds the unified Flutterwave credentials.
type FlutterwaveProviderConfig struct {
	SecretKey     string
	PublicKey     string
	WebhookSecret string   // used to compute verif-hash
	BaseURL       string   // defaults to "https://api.flutterwave.com/v3"
	Timeout       time.Duration
}

// FlutterwaveProvider satisfies the Provider interface.
type FlutterwaveProvider struct {
	cfg    FlutterwaveProviderConfig
	client *http.Client
}

// NewFlutterwaveProvider constructs the provider.
func NewFlutterwaveProvider(cfg FlutterwaveProviderConfig) *FlutterwaveProvider {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.flutterwave.com/v3"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &FlutterwaveProvider{
		cfg:    cfg,
		client: &http.Client{Timeout: cfg.Timeout},
	}
}

func (p *FlutterwaveProvider) Name() string { return "FLUTTERWAVE" }

// InitiateDeposit creates a Flutterwave hosted-checkout payment link.
// The returned DepositResponse.CheckoutID is the Flutterwave tx_ref so we can
// reconcile the webhook callback.  RedirectURL is the checkout page URL to
// send the player to.
func (p *FlutterwaveProvider) InitiateDeposit(ctx context.Context, req DepositRequest) (*DepositResponse, error) {
	if p.cfg.SecretKey == "" {
		return nil, ErrProviderUnavailable
	}

	body := map[string]any{
		"tx_ref":       req.Reference,
		"amount":       req.Amount.StringFixed(2),
		"currency":     req.Currency,
		"redirect_url": req.RedirectURL,
		"customer": map[string]string{
			"email":       req.Email,
			"phone_number": req.Phone,
		},
		"customization": map[string]string{
			"title":       "SupperBet Deposit",
			"description": "Deposit funds to your SupperBet wallet",
		},
		"meta": map[string]string{
			"user_id":   req.UserID.String(),
			"reference": req.Reference,
		},
	}

	resp, err := p.post(ctx, "/payments", body)
	if err != nil {
		return nil, fmt.Errorf("flutterwave initiate deposit: %w", err)
	}

	link, _ := resp["link"].(string)
	if link == "" {
		if data, ok := resp["data"].(map[string]any); ok {
			link, _ = data["link"].(string)
		}
	}

	return &DepositResponse{
		CheckoutID:  req.Reference,
		RedirectURL: link,
		Raw:         resp,
	}, nil
}

// Payout initiates a Flutterwave transfer (payout to player's mobile money
// or bank account).  The ConversationID is Flutterwave's transfer ID.
func (p *FlutterwaveProvider) Payout(ctx context.Context, req PayoutRequest) (*PayoutResponse, error) {
	if p.cfg.SecretKey == "" {
		return nil, ErrManualApprovalRequired
	}

	body := map[string]any{
		"account_bank":    "MPS",           // Mobile money — resolved by Flutterwave
		"account_number": req.Phone,
		"amount":         req.Amount.StringFixed(2),
		"currency":       req.Currency,
		"narration":      "SupperBet withdrawal",
		"reference":      req.Reference,
		"callback_url":   req.ResultURL,
		"meta": []map[string]any{
			{"user_id": req.UserID.String()},
		},
	}

	resp, err := p.post(ctx, "/transfers", body)
	if err != nil {
		return nil, fmt.Errorf("flutterwave payout: %w", err)
	}

	var convID string
	if data, ok := resp["data"].(map[string]any); ok {
		if id, ok := data["id"].(float64); ok {
			convID = fmt.Sprintf("%.0f", id)
		}
	}

	return &PayoutResponse{
		ConversationID: convID,
		Raw:            resp,
	}, nil
}

// VerifyWebhook validates the Flutterwave webhook using the verif-hash header.
//
// Flutterwave computes HMAC-SHA256(payload, secret_hash) and sends the hex
// digest in the "verif-hash" header.  After signature validation we re-verify
// the transaction status directly with the Flutterwave API (paranoid
// re-verification) to protect against replayed successful-event spoofing.
func (p *FlutterwaveProvider) VerifyWebhook(ctx context.Context, body []byte, headers map[string]string) (*WebhookEvent, error) {
	sig := headers["verif-hash"]
	if sig == "" {
		sig = headers["Verif-Hash"]
	}

	if p.cfg.WebhookSecret != "" && sig != "" {
		mac := hmac.New(sha256.New, []byte(p.cfg.WebhookSecret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			return nil, fmt.Errorf("%w: flutterwave verif-hash mismatch", ErrInvalidSignature)
		}
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("flutterwave webhook: cannot parse body: %w", err)
	}

	eventType, _ := payload["event"].(string) // "charge.completed", "transfer.completed", etc.

	var webhookEvt WebhookEventType
	switch eventType {
	case "charge.completed":
		webhookEvt = WebhookDeposit
	case "charge.failed":
		webhookEvt = WebhookDepositFailed
	case "transfer.completed":
		webhookEvt = WebhookPayoutCompleted
	case "transfer.failed":
		webhookEvt = WebhookPayoutFailed
	default:
		// Treat unknown events as a deposit attempt to let the service decide.
		webhookEvt = WebhookDeposit
	}

	data, _ := payload["data"].(map[string]any)
	if data == nil {
		data = map[string]any{}
	}

	txRef, _ := data["tx_ref"].(string)
	flwRef, _ := data["flw_ref"].(string)
	currency, _ := data["currency"].(string)
	amtRaw, _ := data["amount"].(float64)
	phone := ""
	if customer, ok := data["customer"].(map[string]any); ok {
		phone, _ = customer["phone_number"].(string)
	}

	// Paranoid re-verification: only trust COMPLETED status from Flutterwave
	// re-query, not from the webhook body alone.
	if webhookEvt == WebhookDeposit && p.cfg.SecretKey != "" && txRef != "" {
		verified, err := p.verifyTransaction(ctx, txRef)
		if err != nil || !verified {
			webhookEvt = WebhookDepositFailed
		}
	}

	return &WebhookEvent{
		Provider:      "FLUTTERWAVE",
		EventType:     webhookEvt,
		ProviderTxnID: flwRef,
		CheckoutID:    txRef,
		Reference:     txRef,
		Amount:        decimal.NewFromFloat(amtRaw),
		Currency:      currency,
		PhoneNumber:   phone,
		Raw:           payload,
	}, nil
}

// verifyTransaction re-queries Flutterwave to confirm the transaction status.
// Returns true only when Flutterwave reports the transaction as "successful".
func (p *FlutterwaveProvider) verifyTransaction(ctx context.Context, txRef string) (bool, error) {
	url := p.cfg.BaseURL + "/transactions/verify_by_reference?tx_ref=" + txRef
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+p.cfg.SecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}

	data, ok := result["data"].(map[string]any)
	if !ok {
		return false, nil
	}
	status, _ := data["status"].(string)
	return status == "successful", nil
}

// post sends a POST request to the Flutterwave API and returns the decoded response.
func (p *FlutterwaveProvider) post(ctx context.Context, endpoint string, payload any) (map[string]any, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.cfg.SecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("flutterwave API %d: %s", resp.StatusCode, string(body))
	}

	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	return result, nil
}
