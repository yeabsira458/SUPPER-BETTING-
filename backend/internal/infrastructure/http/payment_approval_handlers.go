package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/http/middleware"
	"github.com/betting-platform/internal/payments"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/shopspring/decimal"
)

type paymentMethodInfo struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ShortName   string  `json:"short_name"`
	Color       string  `json:"color"`
	AccountNo   string  `json:"account_no"`
	AccountName string  `json:"account_name"`
	Instructions string `json:"instructions"`
	MinDeposit  float64 `json:"min_deposit"`
	MinWithdraw float64 `json:"min_withdraw"`
}

var supportedPaymentMethods = []paymentMethodInfo{
	{
		ID:           "TELEBIRR",
		Name:         "Telebirr",
		ShortName:    "Telebirr",
		Color:        "#8B5CF6",
		AccountNo:    "+251 911 000 111",
		AccountName:  "SupperBet ET",
		Instructions: "Send ETB via Telebirr to +251 911 000 111 and paste your Transaction ID below.",
		MinDeposit:   10,
		MinWithdraw:  50,
	},
	{
		ID:           "CBE",
		Name:         "CBE (Commercial Bank of Ethiopia)",
		ShortName:    "CBE",
		Color:        "#3B82F6",
		AccountNo:    "1000 4589 22109",
		AccountName:  "SupperBet Trading PLC",
		Instructions: "Transfer to CBE Account 1000 4589 22109 (SupperBet Trading PLC) and enter your FT reference.",
		MinDeposit:   10,
		MinWithdraw:  50,
	},
	{
		ID:           "ABYSSINIA",
		Name:         "Bank of Abyssinia (BOA)",
		ShortName:    "Abyssinia",
		Color:        "#F59E0B",
		AccountNo:    "9948 1200 5541",
		AccountName:  "SupperBet Trading PLC",
		Instructions: "Transfer to Bank of Abyssinia 9948 1200 5541 and enter your receipt reference.",
		MinDeposit:   10,
		MinWithdraw:  50,
	},
	{
		ID:           "MPESA",
		Name:         "M-Pesa",
		ShortName:    "M-Pesa",
		Color:        "#22C55E",
		AccountNo:    "Paybill 522533 · Acc: SUPPERBET",
		AccountName:  "SupperBet Mobile Money",
		Instructions: "Send via M-Pesa to Paybill 522533 (Account: SUPPERBET) and enter your M-Pesa code.",
		MinDeposit:   10,
		MinWithdraw:  50,
	},
}

func normalizePaymentMethod(raw any) string {
	switch v := raw.(type) {
	case string:
		s := strings.ToUpper(strings.TrimSpace(v))
		switch s {
		case "TELEBIRR", "0":
			return "TELEBIRR"
		case "CBE", "CBE_BIRR", "1":
			return "CBE"
		case "ABYSSINIA", "BOA", "BANK", "2":
			return "ABYSSINIA"
		case "MPESA", "M-PESA", "3":
			return "MPESA"
		default:
			if s != "" {
				return s
			}
		}
	case float64:
		idx := int(v)
		if idx >= 0 && idx < len(supportedPaymentMethods) {
			return supportedPaymentMethods[idx].ID
		}
	}
	return "TELEBIRR"
}

type paymentRequestRecord struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	UserName      string    `json:"user_name,omitempty"`
	UserPhone     string    `json:"user_phone,omitempty"`
	Type          string    `json:"type"`
	Amount        float64   `json:"amount"`
	Currency      string    `json:"currency"`
	ProviderName  string    `json:"provider_name"`
	ProviderTxnID string    `json:"provider_txn_id"`
	Status        string    `json:"status"`
	Description   string    `json:"description"`
	CreatedAt     time.Time `json:"created_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

func (h *GatewayHandler) getPaymentMethodsV1Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"methods": supportedPaymentMethods})
}

func (h *GatewayHandler) submitPendingDepositHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	var req struct {
		Amount        decimal.Decimal `json:"amount"`
		Method        any             `json:"method"`
		SenderAccount string          `json:"sender_account"`
		ReferenceID   string          `json:"reference_id"`
		Note          string          `json:"note"`
		Phone         string          `json:"phone"`    // for M-Pesa STK Push
		Email         string          `json:"email"`    // for Flutterwave
		Currency      string          `json:"currency"` // for Flutterwave
		RedirectURL   string          `json:"redirect_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload"})
		return
	}
	if req.Amount.LessThan(decimal.NewFromInt(10)) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "minimum deposit is 10"})
		return
	}

	provider := normalizePaymentMethod(req.Method)
	refID := strings.TrimSpace(req.ReferenceID)
	if refID == "" {
		refID = "DEP-" + strings.ToUpper(uuid.New().String()[:8])
	}
	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		// Try to get phone from the user record when not provided in the request.
		if h.userRepo != nil {
			if u, err := h.userRepo.GetByID(r.Context(), claims.UserID); err == nil && u != nil {
				phone = u.PhoneNumber
			}
		}
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "ETB"
	}
	countryCode := claims.CountryCode
	if countryCode == "" {
		countryCode = "ET"
	}

	// ── Route through DepositService when it is wired ────────────────────────
	if h.depositSvc != nil {
		result, err := h.depositSvc.Initiate(r.Context(), claims.UserID, payments.DepositRequest{
			UserID:      claims.UserID,
			Reference:   refID,
			Phone:       phone,
			Email:       req.Email,
			Amount:      req.Amount,
			Currency:    currency,
			CountryCode: countryCode,
			CallbackURL: "", // resolved from env inside the service
			RedirectURL: req.RedirectURL,
		})
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		amtF, _ := req.Amount.Float64()
		resp := map[string]any{
			"id":             result.TransactionID,
			"transaction_id": result.TransactionID,
			"status":         result.Status,
			"method":         result.Method,
			"amount":         amtF,
			"reference_id":   refID,
			"is_manual":      result.IsManual,
			"message":        "Deposit request submitted.",
		}
		if result.RedirectURL != "" {
			resp["redirect_url"] = result.RedirectURL
			resp["message"] = "Redirect the user to the checkout URL."
		} else if result.CheckoutID != "" {
			resp["checkout_id"] = result.CheckoutID
			resp["message"] = "STK Push sent to your phone. Enter your M-Pesa PIN to complete."
		} else {
			resp["message"] = "Transfer funds to our account and your wallet will be credited after admin verification."
		}

		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	// ── Fallback: admin-queue mode (no DepositService injected) ──────────────
	desc := fmt.Sprintf("Deposit via %s", provider)
	if strings.TrimSpace(req.SenderAccount) != "" {
		desc += fmt.Sprintf(" | Sender: %s", strings.TrimSpace(req.SenderAccount))
	}
	if strings.TrimSpace(req.Note) != "" {
		desc += fmt.Sprintf(" | Note: %s", strings.TrimSpace(req.Note))
	}

	txnID := uuid.New()
	now := time.Now().UTC()
	amtF, _ := req.Amount.Float64()

	if h.db != nil && h.walletRepo != nil {
		wal, err := h.walletRepo.GetByUserID(r.Context(), claims.UserID)
		if err != nil || wal == nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "wallet not found"})
			return
		}
		country := claims.CountryCode
		if country == "" {
			country = "ET"
		}
		_, err = h.db.ExecContext(r.Context(), `
			INSERT INTO transactions (
				id, wallet_id, user_id, type, amount, currency,
				balance_before, balance_after, reference_type,
				provider_txn_id, provider_name, status, description,
				created_at, country_code
			) VALUES ($1, $2, $3, 'DEPOSIT', $4, $5, $6, $6, 'DEPOSIT', $7, $8, 'PENDING', $9, $10, $11)`,
			txnID, wal.ID, claims.UserID, req.Amount, wal.Currency,
			wal.Balance, refID, provider, desc, now, country,
		)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to create deposit request: " + err.Error()})
			return
		}
	} else if h.cache != nil {
		rec := paymentRequestRecord{
			ID:            txnID.String(),
			UserID:        claims.UserID.String(),
			Type:          "DEPOSIT",
			Amount:        amtF,
			Currency:      "ETB",
			ProviderName:  provider,
			ProviderTxnID: refID,
			Status:        "PENDING",
			Description:   desc,
			CreatedAt:     now,
		}
		h.savePaymentToCache(r.Context(), rec)
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":             txnID.String(),
		"transaction_id": txnID.String(),
		"status":         "PENDING",
		"method":         provider,
		"amount":         amtF,
		"reference_id":   refID,
		"message":        "Deposit request submitted. Pending admin approval.",
	})
}

func (h *GatewayHandler) submitPendingWithdrawHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	var req struct {
		Amount      decimal.Decimal `json:"amount"`
		Method      any             `json:"method"`
		Account     string          `json:"account"`
		AccountName string          `json:"account_name"`
		Currency    string          `json:"currency"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload"})
		return
	}
	if req.Amount.LessThan(decimal.NewFromInt(50)) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "minimum withdrawal is 50"})
		return
	}

	provider := normalizePaymentMethod(req.Method)
	account := strings.TrimSpace(req.Account)
	if account == "" {
		account = "+251912345678"
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "ETB"
	}
	countryCode := claims.CountryCode
	if countryCode == "" {
		countryCode = "ET"
	}

	// ── Route through WithdrawalService when it is wired ─────────────────────
	if h.withdrawalSvc != nil {
		result, err := h.withdrawalSvc.Submit(r.Context(), payments.WithdrawalRequest{
			UserID:       claims.UserID,
			Amount:       req.Amount,
			CountryCode:  countryCode,
			Currency:     currency,
			Phone:        account,
			AccountName:  req.AccountName,
			ProviderHint: provider,
		})
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		amtF, _ := req.Amount.Float64()
		newBalF, _ := result.NewBalance.Float64()
		msg := "Withdrawal submitted (funds reserved). Pending admin approval."
		if !result.RequiresApproval {
			msg = "Withdrawal dispatched automatically. Funds should arrive shortly."
		}

		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":                result.TransactionID,
			"transaction_id":    result.TransactionID,
			"status":            result.Status,
			"method":            provider,
			"amount":            amtF,
			"account":           account,
			"new_balance":       newBalF,
			"requires_approval": result.RequiresApproval,
			"message":           msg,
		})
		return
	}

	// ── Fallback: admin-queue mode (no WithdrawalService injected) ────────────
	desc := fmt.Sprintf("Withdraw to %s (%s)", account, provider)
	if strings.TrimSpace(req.AccountName) != "" {
		desc = fmt.Sprintf("Withdraw to %s - %s (%s)", account, strings.TrimSpace(req.AccountName), provider)
	}

	amtF, _ := req.Amount.Float64()
	var txnID string
	var newBalF float64

	if h.db != nil && h.walletSvc != nil {
		country := countryCode
		txn, err := h.walletSvc.Debit(r.Context(), claims.UserID, req.Amount, wallet.Movement{
			Type:          domain.TransactionTypeWithdrawal,
			ReferenceType: "WITHDRAWAL",
			Description:   desc,
			ProviderName:  provider,
			ProviderTxnID: account,
			CountryCode:   country,
		})
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		// Keep withdrawal PENDING until admin approves (funds are reserved via Debit)
		_, _ = h.db.ExecContext(r.Context(),
			`UPDATE transactions SET status = 'PENDING', completed_at = NULL WHERE id = $1`, txn.ID)
		txnID = txn.ID.String()
		newBalF, _ = txn.BalanceAfter.Float64()
	} else if h.cache != nil {
		balKey := "wallet:balance:" + claims.UserID.String()
		currBal := decimal.NewFromFloat(1000.0)
		if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
			if parsed, err := decimal.NewFromString(s); err == nil {
				currBal = parsed
			}
		}
		if req.Amount.GreaterThan(currBal) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "insufficient wallet balance"})
			return
		}
		newBal := currBal.Sub(req.Amount)
		_ = h.cache.SetString(r.Context(), balKey, newBal.StringFixed(2), 0)
		newBalF, _ = newBal.Float64()
		txnID = uuid.New().String()
		h.savePaymentToCache(r.Context(), paymentRequestRecord{
			ID:            txnID,
			UserID:        claims.UserID.String(),
			Type:          "WITHDRAWAL",
			Amount:        amtF,
			Currency:      "ETB",
			ProviderName:  provider,
			ProviderTxnID: account,
			Status:        "PENDING",
			Description:   desc,
			CreatedAt:     time.Now().UTC(),
		})
	}

	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":                txnID,
		"transaction_id":    txnID,
		"status":            "PENDING",
		"method":            provider,
		"amount":            amtF,
		"account":           account,
		"new_balance":       newBalF,
		"requires_approval": true,
		"message":           "Withdrawal submitted (funds reserved). Pending admin approval.",
	})
}

func (h *GatewayHandler) getUserPaymentHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	if h.db != nil {
		rows, err := h.db.QueryContext(r.Context(), `
			SELECT id, user_id, type, ABS(amount), currency, COALESCE(provider_name,''), COALESCE(provider_txn_id,''),
			       status, COALESCE(description,''), created_at, completed_at
			FROM transactions
			WHERE user_id = $1 AND type IN ('DEPOSIT', 'WITHDRAWAL')
			ORDER BY created_at DESC
			LIMIT 50`, claims.UserID)
		if err == nil {
			defer rows.Close()
			list := make([]paymentRequestRecord, 0)
			for rows.Next() {
				var rec paymentRequestRecord
				var compAt sql.NullTime
				if rows.Scan(&rec.ID, &rec.UserID, &rec.Type, &rec.Amount, &rec.Currency,
					&rec.ProviderName, &rec.ProviderTxnID, &rec.Status, &rec.Description,
					&rec.CreatedAt, &compAt) == nil {
					if compAt.Valid {
						t := compAt.Time
						rec.CompletedAt = &t
					}
					list = append(list, rec)
				}
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"transactions": list})
			return
		}
	}

	all := h.loadPaymentsFromCache(r.Context())
	filtered := make([]paymentRequestRecord, 0)
	uid := claims.UserID.String()
	for _, rec := range all {
		if rec.UserID == uid {
			filtered = append(filtered, rec)
		}
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"transactions": filtered})
}

func (h *GatewayHandler) adminListPaymentsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	statusFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))

	if h.db != nil {
		q := `
			SELECT t.id, t.user_id, COALESCE(u.full_name,''), COALESCE(u.phone_number,''),
			       t.type, ABS(t.amount), t.currency, COALESCE(t.provider_name,''), COALESCE(t.provider_txn_id,''),
			       t.status, COALESCE(t.description,''), t.created_at, t.completed_at
			FROM transactions t
			LEFT JOIN users u ON u.id = t.user_id
			WHERE t.type IN ('DEPOSIT', 'WITHDRAWAL')`
		var args []any
		if statusFilter != "" && statusFilter != "ALL" {
			q += ` AND t.status = $1`
			args = append(args, statusFilter)
		}
		q += ` ORDER BY t.created_at DESC LIMIT 100`

		rows, err := h.db.QueryContext(r.Context(), q, args...)
		if err == nil {
			defer rows.Close()
			list := make([]paymentRequestRecord, 0)
			for rows.Next() {
				var rec paymentRequestRecord
				var compAt sql.NullTime
				if rows.Scan(&rec.ID, &rec.UserID, &rec.UserName, &rec.UserPhone,
					&rec.Type, &rec.Amount, &rec.Currency, &rec.ProviderName, &rec.ProviderTxnID,
					&rec.Status, &rec.Description, &rec.CreatedAt, &compAt) == nil {
					if compAt.Valid {
						t := compAt.Time
						rec.CompletedAt = &t
					}
					list = append(list, rec)
				}
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"requests": list})
			return
		}
	}

	all := h.loadPaymentsFromCache(r.Context())
	list := make([]paymentRequestRecord, 0, len(all))
	for _, rec := range all {
		if statusFilter == "" || statusFilter == "ALL" || rec.Status == statusFilter {
			list = append(list, rec)
		}
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"requests": list})
}

func (h *GatewayHandler) adminApprovePaymentHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	txnIDStr := mux.Vars(r)["id"]

	if h.db != nil {
		txnUUID, err := uuid.Parse(txnIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid transaction id"})
			return
		}

		dbTx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = dbTx.Rollback() }()

		var walletID, userID uuid.UUID
		var txType, status string
		var amount decimal.Decimal
		err = dbTx.QueryRowContext(r.Context(), `
			SELECT wallet_id, user_id, type, ABS(amount), status
			FROM transactions
			WHERE id = $1
			FOR UPDATE`, txnUUID).Scan(&walletID, &userID, &txType, &amount, &status)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "transaction not found"})
			return
		}
		if status != "PENDING" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "transaction already processed: " + status})
			return
		}

		var newBalance decimal.Decimal
		if txType == "DEPOSIT" {
			var currBal decimal.Decimal
			var version int64
			if err := dbTx.QueryRowContext(r.Context(), `
				SELECT balance, version FROM wallets WHERE id = $1 FOR UPDATE`, walletID).Scan(&currBal, &version); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "wallet not found"})
				return
			}
			newBalance = currBal.Add(amount)
			if _, err := dbTx.ExecContext(r.Context(), `
				UPDATE wallets SET balance = $1, version = version + 1, updated_at = NOW()
				WHERE id = $2 AND version = $3`, newBalance, walletID, version); err != nil {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "wallet conflict"})
				return
			}
			_, _ = dbTx.ExecContext(r.Context(), `
				UPDATE transactions
				SET status = 'COMPLETED', balance_before = $1, balance_after = $2, completed_at = NOW()
				WHERE id = $3`, currBal, newBalance, txnUUID)
		} else {
			// WITHDRAWAL was already debited when submitted
			_ = dbTx.QueryRowContext(r.Context(), `SELECT balance FROM wallets WHERE id = $1`, walletID).Scan(&newBalance)
			_, _ = dbTx.ExecContext(r.Context(), `
				UPDATE transactions
				SET status = 'COMPLETED', completed_at = NOW()
				WHERE id = $1`, txnUUID)
		}

		if err := dbTx.Commit(); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "commit failed"})
			return
		}

		newBalF, _ := newBalance.Float64()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          txnIDStr,
			"type":        txType,
			"status":      "COMPLETED",
			"new_balance": newBalF,
		})
		return
	}

	// Cache fallback mode
	if h.cache != nil {
		all := h.loadPaymentsFromCache(r.Context())
		for i, rec := range all {
			if rec.ID == txnIDStr {
				if rec.Status != "PENDING" {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "already processed"})
					return
				}
				now := time.Now().UTC()
				all[i].Status = "COMPLETED"
				all[i].CompletedAt = &now
				var newBalF float64
				if rec.Type == "DEPOSIT" {
					balKey := "wallet:balance:" + rec.UserID
					curr := decimal.NewFromFloat(1000.0)
					if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
						if p, err := decimal.NewFromString(s); err == nil {
							curr = p
						}
					}
					nb := curr.Add(decimal.NewFromFloat(rec.Amount))
					_ = h.cache.SetString(r.Context(), balKey, nb.StringFixed(2), 0)
					newBalF, _ = nb.Float64()
				}
				h.saveAllPaymentsToCache(r.Context(), all)
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"id":          txnIDStr,
					"type":        rec.Type,
					"status":      "COMPLETED",
					"new_balance": newBalF,
				})
				return
			}
		}
	}

	w.WriteHeader(http.StatusNotFound)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "transaction not found"})
}

func (h *GatewayHandler) adminRejectPaymentHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	txnIDStr := mux.Vars(r)["id"]
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Reason == "" {
		body.Reason = "Rejected by admin"
	}

	if h.db != nil {
		txnUUID, err := uuid.Parse(txnIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid transaction id"})
			return
		}

		dbTx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = dbTx.Rollback() }()

		var walletID, userID uuid.UUID
		var txType, status, currency, country string
		var amount decimal.Decimal
		err = dbTx.QueryRowContext(r.Context(), `
			SELECT wallet_id, user_id, type, ABS(amount), status, currency, country_code
			FROM transactions
			WHERE id = $1
			FOR UPDATE`, txnUUID).Scan(&walletID, &userID, &txType, &amount, &status, &currency, &country)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "transaction not found"})
			return
		}
		if status != "PENDING" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "transaction already processed: " + status})
			return
		}

		var newBalance decimal.Decimal
		_ = dbTx.QueryRowContext(r.Context(), `SELECT balance FROM wallets WHERE id = $1 FOR UPDATE`, walletID).Scan(&newBalance)

		if txType == "WITHDRAWAL" {
			// Refund reserved funds back to wallet
			var version int64
			_ = dbTx.QueryRowContext(r.Context(), `SELECT version FROM wallets WHERE id = $1`, walletID).Scan(&version)
			currBal := newBalance
			newBalance = currBal.Add(amount)
			_, _ = dbTx.ExecContext(r.Context(), `
				UPDATE wallets SET balance = $1, version = version + 1, updated_at = NOW()
				WHERE id = $2 AND version = $3`, newBalance, walletID, version)
			_, _ = dbTx.ExecContext(r.Context(), `
				INSERT INTO transactions (
					id, wallet_id, user_id, type, amount, currency,
					balance_before, balance_after, reference_id, reference_type,
					status, description, created_at, completed_at, country_code
				) VALUES ($1, $2, $3, 'BET_REFUND', $4, $5, $6, $7, $8, 'WITHDRAWAL_REFUND', 'COMPLETED', $9, NOW(), NOW(), $10)`,
				uuid.New(), walletID, userID, amount, currency, currBal, newBalance, txnUUID, "Withdrawal refund: "+body.Reason, country)
		}

		_, _ = dbTx.ExecContext(r.Context(), `
			UPDATE transactions
			SET status = 'CANCELLED', description = COALESCE(description,'') || ' | ' || $1, completed_at = NOW()
			WHERE id = $2`, body.Reason, txnUUID)

		if err := dbTx.Commit(); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "commit failed"})
			return
		}

		newBalF, _ := newBalance.Float64()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          txnIDStr,
			"type":        txType,
			"status":      "CANCELLED",
			"new_balance": newBalF,
		})
		return
	}

	if h.cache != nil {
		all := h.loadPaymentsFromCache(r.Context())
		for i, rec := range all {
			if rec.ID == txnIDStr {
				if rec.Status != "PENDING" {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "already processed"})
					return
				}
				now := time.Now().UTC()
				all[i].Status = "CANCELLED"
				all[i].CompletedAt = &now
				all[i].Description += " | " + body.Reason
				var newBalF float64
				if rec.Type == "WITHDRAWAL" {
					balKey := "wallet:balance:" + rec.UserID
					curr := decimal.NewFromFloat(1000.0)
					if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
						if p, err := decimal.NewFromString(s); err == nil {
							curr = p
						}
					}
					nb := curr.Add(decimal.NewFromFloat(rec.Amount))
					_ = h.cache.SetString(r.Context(), balKey, nb.StringFixed(2), 0)
					newBalF, _ = nb.Float64()
				}
				h.saveAllPaymentsToCache(r.Context(), all)
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"id":          txnIDStr,
					"type":        rec.Type,
					"status":      "CANCELLED",
					"new_balance": newBalF,
				})
				return
			}
		}
	}

	w.WriteHeader(http.StatusNotFound)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "transaction not found"})
}

func (h *GatewayHandler) loadPaymentsFromCache(ctx context.Context) []paymentRequestRecord {
	if h.cache == nil {
		return nil
	}
	raw, err := h.cache.GetString(ctx, "payments:requests")
	if err != nil || raw == "" {
		return nil
	}
	var list []paymentRequestRecord
	_ = json.Unmarshal([]byte(raw), &list)
	return list
}

func (h *GatewayHandler) savePaymentToCache(ctx context.Context, rec paymentRequestRecord) {
	existing := h.loadPaymentsFromCache(ctx)
	existing = append([]paymentRequestRecord{rec}, existing...)
	h.saveAllPaymentsToCache(ctx, existing)
}

func (h *GatewayHandler) saveAllPaymentsToCache(ctx context.Context, list []paymentRequestRecord) {
	if h.cache == nil {
		return
	}
	if b, err := json.Marshal(list); err == nil {
		_ = h.cache.SetString(ctx, "payments:requests", string(b), 0)
	}
}
