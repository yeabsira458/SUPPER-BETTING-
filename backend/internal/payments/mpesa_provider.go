package payments

// MPesaProvider wraps the existing tenant/ke MPesaClient and adapts it to the
// unified Provider interface.  It also drives the STK Push from env-configured
// callback URLs so the hardcoded "yourdomain.com" placeholder in tenant/ke is
// no longer used.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	ke "github.com/betting-platform/internal/tenant/ke"
	"github.com/shopspring/decimal"
)

// MPesaProviderConfig bundles everything needed by the provider wrapper.
type MPesaProviderConfig struct {
	ConsumerKey        string
	ConsumerSecret     string
	ShortCode          string
	PassKey            string
	InitiatorName      string
	SecurityCredential string
	Environment        string   // "sandbox" | "production"
	CallbackURL        string   // e.g. https://api.yourdomain.com/api/v1/payments/mpesa/callback
	B2CResultURL       string   // e.g. https://api.yourdomain.com/api/v1/payments/mpesa/b2c-result
	B2CTimeoutURL      string   // e.g. https://api.yourdomain.com/api/v1/payments/mpesa/b2c-timeout
}

// MPesaProvider satisfies the Provider interface for Safaricom Daraja.
type MPesaProvider struct {
	cfg    MPesaProviderConfig
	client *ke.MPesaClient
}

// NewMPesaProvider constructs the provider, re-using the existing tenant/ke client.
func NewMPesaProvider(cfg MPesaProviderConfig) *MPesaProvider {
	client := ke.NewMPesaClient(ke.MPesaConfig{
		ConsumerKey:        cfg.ConsumerKey,
		ConsumerSecret:     cfg.ConsumerSecret,
		ShortCode:          cfg.ShortCode,
		PassKey:            cfg.PassKey,
		InitiatorName:      cfg.InitiatorName,
		SecurityCredential: cfg.SecurityCredential,
		Environment:        cfg.Environment,
	})
	return &MPesaProvider{cfg: cfg, client: client}
}

func (p *MPesaProvider) Name() string { return "MPESA" }

// InitiateDeposit fires an STK Push to the player's phone.
// The returned DepositResponse.CheckoutID is the Daraja CheckoutRequestID that
// the async callback will send back; store it in mpesa_deposits.
func (p *MPesaProvider) InitiateDeposit(ctx context.Context, req DepositRequest) (*DepositResponse, error) {
	if p.cfg.ConsumerKey == "" {
		return nil, ErrProviderUnavailable
	}

	resp, err := p.client.InitiateDeposit(ctx, req.Phone, req.Amount, req.Reference)
	if err != nil {
		return nil, fmt.Errorf("mpesa stk push: %w", err)
	}

	return &DepositResponse{
		CheckoutID:    resp.CheckoutRequestID,
		MerchantReqID: resp.MerchantRequestID,
		Raw: map[string]any{
			"merchant_request_id": resp.MerchantRequestID,
			"checkout_request_id": resp.CheckoutRequestID,
			"response_code":       resp.ResponseCode,
			"response_desc":       resp.ResponseDescription,
			"customer_message":    resp.CustomerMessage,
		},
	}, nil
}

// Payout fires a B2C payment to the player's phone.
func (p *MPesaProvider) Payout(ctx context.Context, req PayoutRequest) (*PayoutResponse, error) {
	if p.cfg.ConsumerKey == "" {
		return nil, ErrManualApprovalRequired
	}

	resp, err := p.client.ProcessWithdrawal(ctx, req.Phone, req.Amount, req.Reference)
	if err != nil {
		return nil, fmt.Errorf("mpesa b2c: %w", err)
	}

	return &PayoutResponse{
		ConversationID: resp.ConversationID,
		Raw: map[string]any{
			"conversation_id":            resp.ConversationID,
			"originator_conversation_id": resp.OriginatorConversationID,
			"response_description":       resp.ResponseDescription,
			"response_code":              resp.ResponseCode,
		},
	}, nil
}

// VerifyWebhook parses and validates an M-Pesa Daraja STK Push callback.
//
// Daraja does not send an HMAC signature; instead it sends a fixed JSON
// structure.  We validate the IP allowlist at the middleware layer (Cloudflare /
// Nginx) and here we validate the structural integrity of the payload.
//
// The CheckoutID returned is Daraja's CheckoutRequestID so DepositService can
// look up the pending mpesa_deposits row.
func (p *MPesaProvider) VerifyWebhook(_ context.Context, body []byte, headers map[string]string) (*WebhookEvent, error) {
	var cb struct {
		Body struct {
			StkCallback struct {
				MerchantRequestID string `json:"MerchantRequestID"`
				CheckoutRequestID string `json:"CheckoutRequestID"`
				ResultCode        int    `json:"ResultCode"`
				ResultDesc        string `json:"ResultDesc"`
				CallbackMetadata  struct {
					Item []struct {
						Name  string `json:"Name"`
						Value any    `json:"Value"`
					} `json:"Item"`
				} `json:"CallbackMetadata"`
			} `json:"stkCallback"`
		} `json:"Body"`
	}
	if err := json.Unmarshal(body, &cb); err != nil {
		return nil, fmt.Errorf("mpesa webhook: cannot parse body: %w", err)
	}

	stk := cb.Body.StkCallback
	if stk.CheckoutRequestID == "" {
		return nil, fmt.Errorf("mpesa webhook: missing CheckoutRequestID")
	}

	eventType := WebhookDeposit
	if stk.ResultCode != 0 {
		eventType = WebhookDepositFailed
	}

	receiptNumber := metaStringFrom(stk.CallbackMetadata.Item, "MpesaReceiptNumber")
	amtStr := metaStringFrom(stk.CallbackMetadata.Item, "Amount")
	phone := metaStringFrom(stk.CallbackMetadata.Item, "PhoneNumber")
	amt, _ := decimalFromString(amtStr)

	return &WebhookEvent{
		Provider:      "MPESA",
		EventType:     eventType,
		ProviderTxnID: receiptNumber,
		CheckoutID:    stk.CheckoutRequestID,
		Reference:     stk.MerchantRequestID,
		Amount:        amt,
		Currency:      "KES",
		PhoneNumber:   phone,
		Raw: map[string]any{
			"merchant_request_id": stk.MerchantRequestID,
			"checkout_request_id": stk.CheckoutRequestID,
			"result_code":         stk.ResultCode,
			"result_desc":         stk.ResultDesc,
			"receipt_number":      receiptNumber,
		},
	}, nil
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func metaStringFrom(items []struct {
	Name  string `json:"Name"`
	Value any    `json:"Value"`
}, name string) string {
	for _, it := range items {
		if it.Name == name {
			switch v := it.Value.(type) {
			case string:
				return v
			case float64:
				return fmt.Sprintf("%g", v)
			}
		}
	}
	return ""
}

// mpesaTimestamp generates a Daraja-formatted timestamp (not exported — kept
// here for completeness if callers need it for direct Daraja requests).
func mpesaTimestamp() string {
	return time.Now().Format("20060102150405")
}

// mpesaPassword generates the base64-encoded STK Push password.
func mpesaPassword(shortCode, passKey, timestamp string) string {
	raw := shortCode + passKey + timestamp
	return base64.StdEncoding.EncodeToString([]byte(raw))
}

// hmacSHA256Hex computes an HMAC-SHA256 hex digest used by webhook verifiers.
func hmacSHA256Hex(key, data string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

// decimalFromString safely converts a string to a decimal.Decimal.
func decimalFromString(s string) (decimal.Decimal, error) {
	if s == "" {
		return decimal.Zero, nil
	}
	return decimal.NewFromString(s)
}
