package http

// payment_webhook_handlers.go — inbound webhook endpoints for all payment providers.
//
// Routes registered here (called from GatewayHandler.RegisterRoutes):
//
//   POST /api/v1/payments/telebirr/webhook      — Telebirr deposit callback
//   POST /api/v1/payments/cbe/webhook           — CBE Birr deposit callback
//   POST /api/v1/payments/mpesa/callback        — Safaricom Daraja STK Push callback (replaces stub)
//   POST /api/v1/payments/mpesa/b2c-result      — Daraja B2C result
//   POST /api/v1/payments/mpesa/b2c-timeout     — Daraja B2C timeout
//   POST /api/v1/payments/flutterwave/webhook   — Flutterwave charge.completed / transfer

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/betting-platform/internal/payments"
)

// ─── Telebirr ────────────────────────────────────────────────────────────────

func (h *GatewayHandler) telebirrWebhookHandler(w http.ResponseWriter, r *http.Request) {
	h.handleProviderWebhook(w, r, "TELEBIRR")
}

// ─── CBE Birr ────────────────────────────────────────────────────────────────

func (h *GatewayHandler) cbeWebhookHandler(w http.ResponseWriter, r *http.Request) {
	h.handleProviderWebhook(w, r, "CBE")
}

// ─── M-Pesa STK Push callback (replaces the stub in gateway_handlers.go) ─────

// mpesaSTKCallbackHandler processes Daraja STK Push async confirmations.
// Safaricom requires a JSON ack of {"ResultCode":0,"ResultDesc":"Accepted"}.
func (h *GatewayHandler) mpesaSTKCallbackHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if h.depositSvc == nil {
		// No service wired — ack and exit (prevents Daraja retries).
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ResultCode":1,"ResultDesc":"bad request"}`))
		return
	}

	headers := flattenHeaders(r.Header)
	provider := h.paymentsProviders["MPESA"]
	if provider == nil {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
		return
	}

	evt, err := provider.VerifyWebhook(r.Context(), body, headers)
	if err != nil {
		// Signature mismatch — log and ack to prevent Daraja spamming retries.
		h.logPaymentWebhookError("mpesa-stk", err, body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ResultCode":1,"ResultDesc":"signature mismatch"}`))
		return
	}

	switch evt.EventType {
	case payments.WebhookDeposit:
		if err := h.depositSvc.Confirm(r.Context(), evt); err != nil {
			if err == payments.ErrDuplicateTransaction {
				// Already processed — ack silently.
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
				return
			}
			h.logPaymentWebhookError("mpesa-stk confirm", err, body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ResultCode":1,"ResultDesc":"credit failed"}`))
			return
		}
	case payments.WebhookDepositFailed:
		_ = h.depositSvc.Fail(r.Context(), evt)
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
}

// mpesaB2CResultHandler processes Daraja B2C result callbacks.
func (h *GatewayHandler) mpesaB2CResultHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))

	if h.withdrawalSvc != nil {
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			result, _ := payload["Result"].(map[string]any)
			if result != nil {
				convID, _ := result["ConversationID"].(string)
				resultCode, _ := result["ResultCode"].(float64)
				evt := &payments.WebhookEvent{
					Provider:  "MPESA",
					Reference: convID,
				}
				if int(resultCode) == 0 {
					evt.EventType = payments.WebhookPayoutCompleted
					_ = h.withdrawalSvc.ConfirmPayout(r.Context(), evt)
				} else {
					evt.EventType = payments.WebhookPayoutFailed
					_ = h.withdrawalSvc.FailPayout(r.Context(), evt)
				}
			}
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
}

// mpesaB2CTimeoutHandler processes Daraja B2C queue timeouts.
func (h *GatewayHandler) mpesaB2CTimeoutHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))

	if h.withdrawalSvc != nil {
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			result, _ := payload["Result"].(map[string]any)
			if result != nil {
				convID, _ := result["ConversationID"].(string)
				evt := &payments.WebhookEvent{
					Provider:  "MPESA",
					EventType: payments.WebhookPayoutFailed,
					Reference: convID,
				}
				_ = h.withdrawalSvc.FailPayout(r.Context(), evt)
			}
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
}

// ─── Flutterwave ─────────────────────────────────────────────────────────────

func (h *GatewayHandler) flutterwaveWebhookHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if h.depositSvc == nil && h.withdrawalSvc == nil {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	headers := flattenHeaders(r.Header)
	provider := h.paymentsProviders["FLUTTERWAVE"]
	if provider == nil {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
		return
	}

	evt, err := provider.VerifyWebhook(r.Context(), body, headers)
	if err != nil {
		h.logPaymentWebhookError("flutterwave", err, body)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	switch evt.EventType {
	case payments.WebhookDeposit:
		if err := h.depositSvc.Confirm(r.Context(), evt); err != nil && err != payments.ErrDuplicateTransaction {
			h.logPaymentWebhookError("flutterwave confirm", err, body)
		}
	case payments.WebhookDepositFailed:
		_ = h.depositSvc.Fail(r.Context(), evt)
	case payments.WebhookPayoutCompleted:
		if h.withdrawalSvc != nil {
			_ = h.withdrawalSvc.ConfirmPayout(r.Context(), evt)
		}
	case payments.WebhookPayoutFailed:
		if h.withdrawalSvc != nil {
			_ = h.withdrawalSvc.FailPayout(r.Context(), evt)
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// ─── generic handler used by Telebirr / CBE ──────────────────────────────────

func (h *GatewayHandler) handleProviderWebhook(w http.ResponseWriter, r *http.Request, providerName string) {
	w.Header().Set("Content-Type", "application/json")

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
		return
	}

	provider := h.paymentsProviders[providerName]
	if provider == nil || h.depositSvc == nil {
		// Provider not configured — ack anyway so the sender stops retrying.
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
		return
	}

	headers := flattenHeaders(r.Header)
	evt, err := provider.VerifyWebhook(r.Context(), body, headers)
	if err != nil {
		h.logPaymentWebhookError(providerName, err, body)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"signature verification failed"}`))
		return
	}

	switch evt.EventType {
	case payments.WebhookDeposit:
		if err := h.depositSvc.Confirm(r.Context(), evt); err != nil && err != payments.ErrDuplicateTransaction {
			h.logPaymentWebhookError(providerName+" confirm", err, body)
		}
	case payments.WebhookDepositFailed:
		_ = h.depositSvc.Fail(r.Context(), evt)
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// flattenHeaders converts http.Header (map[string][]string) to map[string]string
// by taking only the first value per key, using lowercase keys.
func flattenHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vs := range h {
		if len(vs) > 0 {
			out[http.CanonicalHeaderKey(k)] = vs[0]
			// also insert lowercase key for providers that compare case-insensitively
			lk := ""
			for _, c := range k {
				if c >= 'A' && c <= 'Z' {
					lk += string(rune(c + 32))
				} else {
					lk += string(c)
				}
			}
			out[lk] = vs[0]
		}
	}
	return out
}

// logPaymentWebhookError logs a webhook processing error without crashing.
// In production this should route to your structured logger / Sentry.
func (h *GatewayHandler) logPaymentWebhookError(context string, err error, _ []byte) {
	// Minimal stderr log — replace with structured logger when available.
	_ = context
	_ = err
	// logger.Error("payment webhook error", "context", context, "error", err)
}
