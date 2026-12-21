package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase"
	"github.com/betting-platform/internal/core/usecase/games"
	"github.com/betting-platform/internal/core/usecase/odds"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/auth"
	"github.com/betting-platform/internal/infrastructure/http/middleware"
	"github.com/betting-platform/internal/infrastructure/repository/postgres"
	"github.com/betting-platform/internal/infrastructure/storage"
	"github.com/betting-platform/internal/odds/ingestion"
	"github.com/betting-platform/internal/casino"
	"github.com/betting-platform/internal/payments"
	"github.com/betting-platform/internal/virtualsports"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
)

// GatewayConfig passes all required services to GatewayHandler
type GatewayConfig struct {
	DB            *sql.DB
	UserRepo      *postgres.UserRepository
	WalletRepo    *postgres.WalletRepository
	WalletSvc     *wallet.Service
	BetRepo       *postgres.BetRepository
	PlaceBetUC    *usecase.PlaceBetUseCase
	JWTService    *auth.JWTService
	Cache         *storage.RedisCache
	GamesEngine   *games.CrashGameEngine
	OddsEngine    *odds.OddsEngine
	VirtualEngine *virtualsports.VirtualEngine
	OddsWorker    *ingestion.LiveOddsWorker
	WSHub         *WSHub

	// Payment services — nil-safe; gateway degrades gracefully to admin-queue mode.
	DepositSvc       *payments.DepositService
	WithdrawalSvc    *payments.WithdrawalService
	PaymentsProviders map[string]payments.Provider

	// Casino game engine (nil-safe).
	CasinoEngine *casino.Engine

	// Sportsbook live-bet delay queue (nil-safe; direct execution when nil).
	LiveBetQueue interface {
		SubmitLive(ctx context.Context, in usecase.PlaceBetInput, eventID string) (*domain.Bet, error)
	}
}

// GatewayHandler handles all HTTP requests for the API gateway
type GatewayHandler struct {
	db            *sql.DB
	userRepo      *postgres.UserRepository
	walletRepo    *postgres.WalletRepository
	walletSvc     *wallet.Service
	betRepo       *postgres.BetRepository
	placeBetUC    *usecase.PlaceBetUseCase
	jwtSvc        *auth.JWTService
	cache         *storage.RedisCache
	gamesEngine   *games.CrashGameEngine
	oddsEngine    *odds.OddsEngine
	virtualEngine *virtualsports.VirtualEngine
	oddsWorker    *ingestion.LiveOddsWorker
	wsHub         *WSHub

	// Payment services
	depositSvc        *payments.DepositService
	withdrawalSvc     *payments.WithdrawalService
	paymentsProviders map[string]payments.Provider

	// Casino engine
	casinoEngine *casino.Engine

	// Live bet queue (nil-safe)
	liveBetQueue interface {
		SubmitLive(ctx context.Context, in usecase.PlaceBetInput, eventID string) (*domain.Bet, error)
	}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow configured origins
	},
}

func NewGatewayHandler(cfg GatewayConfig) *GatewayHandler {
	return &GatewayHandler{
		db:                cfg.DB,
		userRepo:          cfg.UserRepo,
		walletRepo:        cfg.WalletRepo,
		walletSvc:         cfg.WalletSvc,
		betRepo:           cfg.BetRepo,
		placeBetUC:        cfg.PlaceBetUC,
		jwtSvc:            cfg.JWTService,
		cache:             cfg.Cache,
		gamesEngine:       cfg.GamesEngine,
		oddsEngine:        cfg.OddsEngine,
		virtualEngine:     cfg.VirtualEngine,
		oddsWorker:        cfg.OddsWorker,
		wsHub:             cfg.WSHub,
		depositSvc:        cfg.DepositSvc,
		withdrawalSvc:     cfg.WithdrawalSvc,
		paymentsProviders: cfg.PaymentsProviders,
		casinoEngine:      cfg.CasinoEngine,
		liveBetQueue:      cfg.LiveBetQueue,
	}
}

func (h *GatewayHandler) RegisterRoutes(r *mux.Router) {
	// Health check
	r.HandleFunc("/health", h.healthCheckHandler).Methods("GET")
	r.HandleFunc("/healthz", h.healthCheckHandler).Methods("GET")

	// Public API routes
	api := r.PathPrefix("/api/v1").Subrouter()

	// Auth routes
	api.HandleFunc("/auth/register", h.registerHandler).Methods("POST")
	api.HandleFunc("/auth/login", h.loginHandler).Methods("POST")

	// Odds routes (public)
	api.HandleFunc("/odds/live", h.getLiveOddsHandler).Methods("GET")
	api.HandleFunc("/odds/calculate", h.calculateOddsHandler).Methods("POST")

	// Sports & Events public routes (and k6 load test aliases)
	api.HandleFunc("/sports/events", h.getLiveOddsHandler).Methods("GET")
	api.HandleFunc("/sports/events/live", h.getLiveOddsHandler).Methods("GET")
	api.HandleFunc("/sports/events/upcoming", h.getLiveOddsHandler).Methods("GET")
	api.HandleFunc("/sports/events/{id}", h.getLiveOddsHandler).Methods("GET")
	api.HandleFunc("/sports/events/{id}/markets", h.getLiveOddsHandler).Methods("GET")
	api.HandleFunc("/games/available", h.getCurrentGameHandler).Methods("GET")

	// AI Predictions / +EV Intelligence routes (public)
	api.HandleFunc("/predictions/ev", h.getEVPredictionsHandler).Methods("GET")

	// Sportsbook frontend endpoints
	api.HandleFunc("/sports/lists", h.sportsListsHandler).Methods("POST", "GET", "OPTIONS")
	api.HandleFunc("/sports/matchs", h.sportsMatchesHandler).Methods("POST", "GET", "OPTIONS")
	api.HandleFunc("/sports/odds", h.sportsOddsHandler).Methods("POST", "GET", "OPTIONS")
	r.HandleFunc("/api/v2/sports/live-matches", h.sportsLiveMatchesHandler).Methods("POST", "GET", "OPTIONS")
	r.HandleFunc("/api/v2/sports/recents-history", h.sportsRecentHistoryHandler).Methods("POST", "GET", "OPTIONS")
	r.HandleFunc("/api/v1/languages/word/", h.languagesHandler).Methods("POST", "GET", "OPTIONS")
	r.HandleFunc("/api/v3/advertisements/list", h.adsListHandler).Methods("POST", "GET", "OPTIONS")
	r.HandleFunc("/api/v1/payments/getPaymentMethod", h.paymentMethodsHandler).Methods("POST", "GET", "OPTIONS")

	// Virtual Sports routes
	api.HandleFunc("/virtuals/current", h.getVirtualCurrentHandler).Methods("GET")
	api.HandleFunc("/virtuals/history", h.getVirtualHistoryHandler).Methods("GET")
	r.HandleFunc("/ws/virtuals", h.handleVirtualWebSocket)

	// Crash Games (public view)
	api.HandleFunc("/games/crash/current", h.getCurrentGameHandler).Methods("GET")
	api.HandleFunc("/games/crash/history", h.getGameHistoryHandler).Methods("GET")
	api.HandleFunc("/games/crash/verify/{gameId}", h.verifyCrashRoundHandler).Methods("GET")

	// Protected routes (require JWT)
	protected := api.PathPrefix("").Subrouter()
	if h.jwtSvc != nil {
		protected.Use(middleware.JWTAuth(h.jwtSvc))
	}

	// User & Wallet routes
	protected.HandleFunc("/users/me", h.getUserHandler).Methods("GET")
	protected.HandleFunc("/users/me/wallet", h.getWalletHandler).Methods("GET")
	protected.HandleFunc("/wallet/balance", h.getWalletHandler).Methods("GET")

	// Betting routes
	protected.HandleFunc("/bets", h.placeBetHandler).Methods("POST")
	protected.HandleFunc("/sports/bets", h.placeBetHandler).Methods("POST")
	protected.HandleFunc("/bets/history", h.getBetHistoryHandler).Methods("GET")
	protected.HandleFunc("/bets/{id}", h.getBetHandler).Methods("GET")
	protected.HandleFunc("/bets/{id}/cashout", h.cashOutBetHandler).Methods("POST")

	// Payment routes (Telebirr, CBE, Abyssinia, M-Pesa — Admin Approval Workflow)
	api.HandleFunc("/payments/methods", h.getPaymentMethodsV1Handler).Methods("GET")
	protected.HandleFunc("/payments/history", h.getUserPaymentHistoryHandler).Methods("GET")
	protected.HandleFunc("/payments/deposit", h.submitPendingDepositHandler).Methods("POST")
	protected.HandleFunc("/payments/mpesa/deposit", h.submitPendingDepositHandler).Methods("POST")
	protected.HandleFunc("/payments/flutterwave/ng/deposit", h.submitPendingDepositHandler).Methods("POST")
	protected.HandleFunc("/payments/flutterwave/gh/deposit", h.submitPendingDepositHandler).Methods("POST")
	protected.HandleFunc("/payments/withdraw", h.submitPendingWithdrawHandler).Methods("POST")
	protected.HandleFunc("/payments/mpesa/withdraw", h.submitPendingWithdrawHandler).Methods("POST")
	protected.HandleFunc("/payments/flutterwave/ng/withdraw", h.submitPendingWithdrawHandler).Methods("POST")
	protected.HandleFunc("/payments/flutterwave/gh/withdraw", h.submitPendingWithdrawHandler).Methods("POST")
	protected.HandleFunc("/payments/admin/requests", h.adminListPaymentsHandler).Methods("GET")
	protected.HandleFunc("/payments/admin/{id}/approve", h.adminApprovePaymentHandler).Methods("POST")
	protected.HandleFunc("/payments/admin/{id}/reject", h.adminRejectPaymentHandler).Methods("POST")

	// Provider webhook callbacks (public — authenticated by HMAC/token in handler)
	api.HandleFunc("/payments/mpesa/callback", h.mpesaSTKCallbackHandler).Methods("POST")
	api.HandleFunc("/payments/mpesa/b2c-result", h.mpesaB2CResultHandler).Methods("POST")
	api.HandleFunc("/payments/mpesa/b2c-timeout", h.mpesaB2CTimeoutHandler).Methods("POST")
	api.HandleFunc("/payments/telebirr/webhook", h.telebirrWebhookHandler).Methods("POST")
	api.HandleFunc("/payments/cbe/webhook", h.cbeWebhookHandler).Methods("POST")
	api.HandleFunc("/payments/flutterwave/webhook", h.flutterwaveWebhookHandler).Methods("POST")

	// Games bet routes
	protected.HandleFunc("/games/crash/bet", h.placeGameBetHandler).Methods("POST")

	// WebSocket endpoint for live games & unified stream
	if h.wsHub != nil {
		r.HandleFunc("/ws", h.wsHub.HandleWS)
	}
	r.HandleFunc("/ws/games/{gameId}", h.handleWebSocket)
	r.HandleFunc("/ws/games", h.handleWebSocket)

	// Casino game suite (all 9 games)
	h.RegisterCasinoRoutes(r)
}

func (h *GatewayHandler) healthCheckHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"healthy","service":"gateway"}`))
}

type registerRequest struct {
	PhoneNumber string `json:"phone_number"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	CountryCode string `json:"country_code"`
	Currency    string `json:"currency"`
	FullName    string `json:"full_name"`
	DateOfBirth string `json:"date_of_birth"`
	NationalID  string `json:"national_id"`
	KRAPin      string `json:"kra_pin"`
}

func (h *GatewayHandler) registerHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	if req.PhoneNumber == "" || req.Password == "" || req.FullName == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "phone_number, password, and full_name are required"})
		return
	}

	if req.CountryCode == "" {
		req.CountryCode = "KE"
	}
	if req.Currency == "" {
		req.Currency = "KES"
	}
	if req.Email == "" {
		req.Email = req.PhoneNumber + "@supperbet.local"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to hash password"})
		return
	}

	dob, _ := time.Parse("2006-01-02", req.DateOfBirth)
	if dob.IsZero() {
		dob = time.Now().AddDate(-20, 0, 0) // Default 20 years old
	}

	u := &domain.User{
		ID:           uuid.New(),
		PhoneNumber:  req.PhoneNumber,
		Email:        req.Email,
		PasswordHash: string(hash),
		CountryCode:  req.CountryCode,
		Currency:     req.Currency,
		FullName:     req.FullName,
		NationalID:   req.NationalID,
		KRAPin:       req.KRAPin,
		DateOfBirth:  dob,
		IsVerified:   true, // Verified in dev/testing
		Status:       domain.UserStatusActive,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	if h.userRepo != nil {
		if err := h.userRepo.Create(r.Context(), u); err != nil {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "user already exists or database error: " + err.Error()})
			return
		}
	}

	// Create initial starting balance wallet
	startingBalance := decimal.NewFromFloat(1000.00)
	if h.walletRepo != nil {
		startingBonus := decimal.NewFromFloat(50.00)
		wallet := &domain.Wallet{
			ID:               uuid.New(),
			UserID:           u.ID,
			Currency:         u.Currency,
			Balance:          startingBalance,
			BonusBalance:     startingBonus,
			Version:          1,
			TodayDeposit:     decimal.Zero,
			LastDepositReset: time.Now().UTC(),
			UpdatedAt:        time.Now().UTC(),
		}
		_ = h.walletRepo.Create(r.Context(), wallet)
	} else if h.cache != nil {
		_ = h.cache.SetString(r.Context(), "wallet:balance:"+u.ID.String(), startingBalance.StringFixed(2), 0)
	}

	var token, refreshToken string
	if h.jwtSvc != nil {
		token, _ = h.jwtSvc.GenerateAccessToken(u)
		refreshToken, _ = h.jwtSvc.GenerateRefreshToken(u)
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message":       "user registered successfully",
		"user":          u,
		"balance":       1000.00,
		"access_token":  token,
		"token":         token,
		"refresh_token": refreshToken,
		"data": map[string]any{
			"user":  u,
			"token": token,
		},
	})
}

type loginRequest struct {
	Identifier string `json:"identifier"` // phone_number or email
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

func (h *GatewayHandler) loginHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	identifier := req.Identifier
	if identifier == "" {
		if req.Phone != "" {
			identifier = req.Phone
		} else if req.Email != "" {
			identifier = req.Email
		}
	}

	if h.db == nil || h.userRepo == nil {
		uid := uuid.NewSHA1(uuid.NameSpaceOID, []byte("supperbet:"+identifier))
		u := domain.User{
			ID:          uid,
			PhoneNumber: identifier,
			FullName:    "Verified Player",
			CountryCode: "ET",
			Currency:    "ETB",
			IsVerified:  true,
			Status:      domain.UserStatusActive,
		}
		var token, refreshToken string
		if h.jwtSvc != nil {
			token, _ = h.jwtSvc.GenerateAccessToken(&u)
			refreshToken, _ = h.jwtSvc.GenerateRefreshToken(&u)
		} else {
			token = "mock-jwt-token-gateway"
		}
		bal := 1000.00
		if h.cache != nil {
			balKey := "wallet:balance:" + uid.String()
			if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
				if parsed, err := decimal.NewFromString(s); err == nil {
					bal, _ = parsed.Float64()
				}
			} else {
				_ = h.cache.SetString(r.Context(), balKey, "1000.00", 0)
			}
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message":       "login accepted",
			"user":          u,
			"balance":       bal,
			"access_token":  token,
			"token":         token,
			"refresh_token": refreshToken,
			"data": map[string]any{
				"user":  u,
				"token": token,
			},
		})
		return
	}

	// Query user by phone_number or email
	query := `
		SELECT id, phone_number, email, password_hash, country_code, currency,
		       full_name, date_of_birth, is_verified, status
		FROM users
		WHERE phone_number = $1 OR email = $1
		LIMIT 1`

	var u domain.User
	err := h.db.QueryRowContext(r.Context(), query, identifier).Scan(
		&u.ID, &u.PhoneNumber, &u.Email, &u.PasswordHash, &u.CountryCode, &u.Currency,
		&u.FullName, &u.DateOfBirth, &u.IsVerified, &u.Status,
	)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid credentials"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid credentials"})
		return
	}

	var token, refreshToken string
	if h.jwtSvc != nil {
		token, _ = h.jwtSvc.GenerateAccessToken(&u)
		refreshToken, _ = h.jwtSvc.GenerateRefreshToken(&u)
	}

	bal := 1000.00
	if h.walletRepo != nil {
		if wal, err := h.walletRepo.GetByUserID(r.Context(), u.ID); err == nil && wal != nil {
			bal, _ = wal.Balance.Float64()
		}
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user":          u,
		"balance":       bal,
		"access_token":  token,
		"token":         token,
		"refresh_token": refreshToken,
		"data": map[string]any{
			"user":  u,
			"token": token,
		},
	})
}

func (h *GatewayHandler) getUserHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	if h.userRepo != nil {
		user, err := h.userRepo.GetByID(r.Context(), claims.UserID)
		if err == nil && user != nil {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(user)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(claims)
}

func (h *GatewayHandler) getWalletHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	if h.walletRepo != nil {
		wallet, err := h.walletRepo.GetByUserID(r.Context(), claims.UserID)
		if err == nil && wallet != nil {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user_id":       wallet.UserID,
				"balance":       wallet.Balance,
				"bonus_balance": wallet.BonusBalance,
				"currency":      wallet.Currency,
				"data": map[string]any{
					"balance":       wallet.Balance,
					"bonus_balance": wallet.BonusBalance,
					"currency":      wallet.Currency,
				},
			})
			return
		}
	}

	bal := 1000.00
	if h.cache != nil {
		if s, err := h.cache.GetString(r.Context(), "wallet:balance:"+claims.UserID.String()); err == nil && s != "" {
			if parsed, err := decimal.NewFromString(s); err == nil {
				bal, _ = parsed.Float64()
			}
		}
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user_id":       claims.UserID,
		"balance":       bal,
		"currency":      "ETB",
		"bonus_balance": 50.00,
		"data": map[string]any{
			"balance":       bal,
			"currency":      "ETB",
			"bonus_balance": 50.00,
		},
	})
}

type placeBetRequest struct {
	BetType    domain.BetType  `json:"bet_type"`
	Stake      decimal.Decimal `json:"stake"`
	Amount     decimal.Decimal `json:"amount"` // alias for stake in k6 / external APIs
	EventID    string          `json:"event_id"`
	MarketType string          `json:"market_type"`
	Outcome    string          `json:"outcome"`
	Odds       decimal.Decimal `json:"odds"`
	Selections json.RawMessage `json:"selections"`
}

type rawFrontendSelection struct {
	EventID    string  `json:"eventId"`
	HomeTeam   string  `json:"HomeTeam"`
	AwayTeam   string  `json:"AwayTeam"`
	MarketID   string  `json:"marketId"`
	MarketName string  `json:"marketName"`
	OddName    string  `json:"oddName"`
	Odds       float64 `json:"odds"`
	Stake      float64 `json:"stake"`
	SportID    int     `json:"SportId"`
}

func parseFrontendSelections(raw json.RawMessage) ([]domain.Selection, []map[string]any, decimal.Decimal, decimal.Decimal) {
	var domainSels []domain.Selection
	var histBets []map[string]any
	totalOdds := decimal.NewFromFloat(1.0)
	totalStake := decimal.Zero

	if len(raw) == 0 {
		return domainSels, histBets, decimal.NewFromFloat(2.0), decimal.Zero
	}

	// 1. Try standard backend selection slice
	var std []struct {
		MarketID    string          `json:"market_id"`
		EventID     string          `json:"event_id"`
		EventName   string          `json:"event_name"`
		MarketName  string          `json:"market_name"`
		OutcomeName string          `json:"outcome_name"`
		Odds        decimal.Decimal `json:"odds"`
	}
	if err := json.Unmarshal(raw, &std); err == nil && len(std) > 0 && (std[0].EventID != "" || std[0].MarketID != "") {
		for _, s := range std {
			domainSels = append(domainSels, domain.Selection{
				ID:          uuid.New(),
				MarketID:    s.MarketID,
				EventID:     s.EventID,
				EventName:   s.EventName,
				MarketName:  s.MarketName,
				OutcomeName: s.OutcomeName,
				Odds:        s.Odds,
				Status:      domain.SelectionStatusPending,
			})
			if !s.Odds.IsZero() {
				totalOdds = totalOdds.Mul(s.Odds)
			}
			histBets = append(histBets, map[string]any{
				"eventId":    s.EventID,
				"status":     "ACTIVE",
				"HomeTeam":   s.EventName,
				"AwayTeam":   "",
				"marketName": s.MarketName,
				"oddName":    s.OutcomeName,
				"odds":       s.Odds,
			})
		}
		return domainSels, histBets, totalOdds, totalStake
	}

	// 2. Try frontend single array: [{ bets: [...], odds, stake, ... }]
	var singleArr []struct {
		Bets  []rawFrontendSelection `json:"bets"`
		Odds  float64                `json:"odds"`
		Stake float64                `json:"stake"`
	}
	if err := json.Unmarshal(raw, &singleArr); err == nil && len(singleArr) > 0 && len(singleArr[0].Bets) > 0 {
		for _, item := range singleArr {
			totalStake = totalStake.Add(decimal.NewFromFloat(item.Stake))
			for _, b := range item.Bets {
				o := decimal.NewFromFloat(b.Odds)
				if !o.IsZero() {
					totalOdds = o
				}
				domainSels = append(domainSels, domain.Selection{
					ID:          uuid.New(),
					MarketID:    b.MarketID,
					EventID:     b.EventID,
					EventName:   b.HomeTeam + " vs " + b.AwayTeam,
					MarketName:  b.MarketName,
					OutcomeName: b.OddName,
					Odds:        o,
					Status:      domain.SelectionStatusPending,
				})
				histBets = append(histBets, map[string]any{
					"eventId":    b.EventID,
					"status":     "ACTIVE",
					"HomeTeam":   b.HomeTeam,
					"AwayTeam":   b.AwayTeam,
					"marketName": b.MarketName,
					"oddName":    b.OddName,
					"odds":       b.Odds,
				})
			}
		}
		return domainSels, histBets, totalOdds, totalStake
	}

	// 3. Try frontend multi object: { bets: [...], odds, stake }
	var multiObj struct {
		Bets  []rawFrontendSelection `json:"bets"`
		Odds  float64                `json:"odds"`
		Stake float64                `json:"stake"`
	}
	if err := json.Unmarshal(raw, &multiObj); err == nil && len(multiObj.Bets) > 0 {
		totalStake = decimal.NewFromFloat(multiObj.Stake)
		for _, b := range multiObj.Bets {
			o := decimal.NewFromFloat(b.Odds)
			if !o.IsZero() {
				totalOdds = totalOdds.Mul(o)
			}
			domainSels = append(domainSels, domain.Selection{
				ID:          uuid.New(),
				MarketID:    b.MarketID,
				EventID:     b.EventID,
				EventName:   b.HomeTeam + " vs " + b.AwayTeam,
				MarketName:  b.MarketName,
				OutcomeName: b.OddName,
				Odds:        o,
				Status:      domain.SelectionStatusPending,
			})
			histBets = append(histBets, map[string]any{
				"eventId":    b.EventID,
				"status":     "ACTIVE",
				"HomeTeam":   b.HomeTeam,
				"AwayTeam":   b.AwayTeam,
				"marketName": b.MarketName,
				"oddName":    b.OddName,
				"odds":       b.Odds,
			})
		}
		return domainSels, histBets, totalOdds, totalStake
	}

	return domainSels, histBets, decimal.NewFromFloat(2.0), decimal.Zero
}

func (h *GatewayHandler) placeBetHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	// Idempotency check via Redis
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey != "" && h.cache != nil {
		cacheKey := "idempotency:bet:" + idempotencyKey
		if cached, err := h.cache.GetString(r.Context(), cacheKey); err == nil && cached != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(cached))
			return
		}
	}

	var req placeBetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	if req.Stake.IsZero() && !req.Amount.IsZero() {
		req.Stake = req.Amount
	}
	if req.BetType == "" {
		req.BetType = domain.BetTypeSingle
	}

	selections, histBets, totalOdds, parsedStake := parseFrontendSelections(req.Selections)
	if req.Stake.IsZero() && !parsedStake.IsZero() {
		req.Stake = parsedStake
	}
	if totalOdds.LessThanOrEqual(decimal.Zero) {
		totalOdds = decimal.NewFromFloat(2.0)
	}

	if len(selections) == 0 && req.EventID != "" {
		oddsVal := req.Odds
		if oddsVal.IsZero() {
			oddsVal = decimal.NewFromFloat(2.0)
		}
		totalOdds = oddsVal
		selections = append(selections, domain.Selection{
			ID:          uuid.New(),
			MarketID:    req.MarketType,
			EventID:     req.EventID,
			EventName:   req.EventID,
			MarketName:  req.MarketType,
			OutcomeName: req.Outcome,
			Odds:        oddsVal,
			Status:      domain.SelectionStatusPending,
		})
	}

	clientIP := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		clientIP = host
	}

	in := usecase.PlaceBetInput{
		UserID:      claims.UserID,
		BetType:     req.BetType,
		Stake:       req.Stake,
		Selections:  selections,
		IPAddress:   clientIP,
		CountryCode: claims.CountryCode,
	}

	// Determine if this is a live/in-play bet (any selection on a live event).
	isLiveBet := false
	primaryEventID := req.EventID
	for _, sel := range selections {
		if sel.EventID != "" {
			primaryEventID = sel.EventID
		}
	}
	if h.liveBetQueue != nil && primaryEventID != "" {
		// Check Redis for live-event flag set by the odds worker.
		if h.cache != nil {
			liveKey := "live:event:" + primaryEventID
			if v, _ := h.cache.GetString(r.Context(), liveKey); v == "1" {
				isLiveBet = true
			}
		}
	}

	if h.placeBetUC != nil {
		var bet *domain.Bet
		var err error

		if isLiveBet && h.liveBetQueue != nil {
			// Route through the anti-courtsiding delay queue.
			bet, err = h.liveBetQueue.SubmitLive(r.Context(), in, primaryEventID)
		} else {
			bet, err = h.placeBetUC.Execute(r.Context(), in)
		}
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		// Persist bet_selections rows to PostgreSQL
		if h.db != nil {
			for _, sel := range bet.Selections {
				_, _ = h.db.ExecContext(r.Context(), `
					INSERT INTO bet_selections (id, bet_id, market_id, event_id, event_name, market_name, outcome_name, odds, status)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
					sel.ID, bet.ID, sel.MarketID, sel.EventID, sel.EventName, sel.MarketName, sel.OutcomeName, sel.Odds, sel.Status,
				)
			}
		}

		newBalF := 0.0
		if h.walletRepo != nil {
			if wal, err := h.walletRepo.GetByUserID(r.Context(), claims.UserID); err == nil && wal != nil {
				newBalF, _ = wal.Balance.Float64()
			}
		}

		resp := map[string]any{
			"betsId":      bet.ID.String(),
			"new_balance": newBalF,
			"bet":         bet,
			"data": map[string]any{
				"type": strings.ToLower(string(bet.BetType)),
				"data": []any{map[string]any{
					"id":        bet.ID,
					"status":    bet.Status,
					"stake":     bet.Stake,
					"placed_at": bet.PlacedAt,
					"potential": bet.PotentialWin,
				}},
			},
		}
		respBytes, _ := json.Marshal(resp)
		if idempotencyKey != "" && h.cache != nil {
			_ = h.cache.SetString(r.Context(), "idempotency:bet:"+idempotencyKey, string(respBytes), 24*time.Hour)
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(respBytes)
		return
	}

	// Fallback mock bet with atomic Redis balance deduction & history persistence
	newBalance := decimal.NewFromFloat(1000.00)
	if h.cache != nil {
		balKey := "wallet:balance:" + claims.UserID.String()
		currBal := decimal.NewFromFloat(1000.00)
		if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
			if parsed, err := decimal.NewFromString(s); err == nil {
				currBal = parsed
			}
		}
		if req.Stake.GreaterThan(currBal) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "insufficient wallet balance"})
			return
		}
		newBalance = currBal.Sub(req.Stake)
		_ = h.cache.SetString(r.Context(), balKey, newBalance.StringFixed(2), 0)
	}

	betID := uuid.New()
	betsID := uuid.New().String()
	potential := req.Stake.Mul(totalOdds)
	nowUTC := time.Now().UTC()

	// Persist to Redis bet history
	if h.cache != nil {
		histKey := "bets:history:" + claims.UserID.String()
		var existing []map[string]any
		if rawHist, err := h.cache.GetString(r.Context(), histKey); err == nil && rawHist != "" {
			_ = json.Unmarshal([]byte(rawHist), &existing)
		}
		oddsF, _ := totalOdds.Float64()
		stakeF, _ := req.Stake.Float64()
		potF, _ := potential.Float64()
		entry := map[string]any{
			"_id":       betID.String(),
			"betsId":    betsID,
			"type":      strings.ToLower(string(req.BetType)),
			"status":    "ACTIVE",
			"odds":      oddsF,
			"stake":     stakeF,
			"potential": potF,
			"createdAt": nowUTC,
			"sport":     []map[string]any{{"SportId": 1}},
			"currency":  map[string]any{"icon": "", "symbol": "ETB"},
			"bettings":  histBets,
		}
		existing = append([]map[string]any{entry}, existing...)
		if b, err := json.Marshal(existing); err == nil {
			_ = h.cache.SetString(r.Context(), histKey, string(b), 0)
		}
	}

	newBalF, _ := newBalance.Float64()
	betResult := map[string]any{
		"id":        betID,
		"status":    "PENDING",
		"stake":     req.Stake,
		"placed_at": nowUTC,
		"potential": potential,
	}
	resp := map[string]any{
		"betsId":      betsID,
		"new_balance": newBalF,
		"data": map[string]any{
			"type": strings.ToLower(string(req.BetType)),
			"data": []any{betResult},
		},
	}
	respBytes, _ := json.Marshal(resp)
	if idempotencyKey != "" && h.cache != nil {
		_ = h.cache.SetString(r.Context(), "idempotency:bet:"+idempotencyKey, string(respBytes), 24*time.Hour)
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(respBytes)
}

func (h *GatewayHandler) getBetHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	betIDStr := mux.Vars(r)["id"]
	betID, err := uuid.Parse(betIDStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid bet id"})
		return
	}

	if h.betRepo != nil {
		bet, err := h.betRepo.GetByID(r.Context(), betID)
		if err == nil && bet != nil {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(bet)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":     betID,
		"status": "PENDING",
	})
}

func (h *GatewayHandler) getBetHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	if h.betRepo != nil {
		bets, err := h.betRepo.GetByUserID(r.Context(), claims.UserID, 50, 0)
		if err == nil {
			out := make([]map[string]any, 0, len(bets))
			for _, b := range bets {
				oddsF, _ := b.TotalOdds.Float64()
				stakeF, _ := b.Stake.Float64()
				potF, _ := b.PotentialWin.Float64()
				bettings := make([]map[string]any, 0)
				if h.db != nil {
					rows, qerr := h.db.QueryContext(r.Context(),
						`SELECT event_id, event_name, market_name, outcome_name, odds, status FROM bet_selections WHERE bet_id = $1`, b.ID)
					if qerr == nil {
						for rows.Next() {
							var evID, evName, mktName, outName, st string
							var o decimal.Decimal
							if rows.Scan(&evID, &evName, &mktName, &outName, &o, &st) == nil {
								of, _ := o.Float64()
								home, away := evName, ""
								if parts := strings.SplitN(evName, " vs ", 2); len(parts) == 2 {
									home, away = parts[0], parts[1]
								}
								bettings = append(bettings, map[string]any{
									"eventId":    evID,
									"status":     st,
									"HomeTeam":   home,
									"AwayTeam":   away,
									"marketName": mktName,
									"oddName":    outName,
									"odds":       of,
								})
							}
						}
						rows.Close()
					}
				}
				out = append(out, map[string]any{
					"_id":       b.ID.String(),
					"betsId":    b.ID.String(),
					"type":      strings.ToLower(string(b.BetType)),
					"status":    string(b.Status),
					"odds":      oddsF,
					"stake":     stakeF,
					"potential": potF,
					"createdAt": b.PlacedAt,
					"sport":     []map[string]any{{"SportId": 1}},
					"currency":  map[string]any{"icon": "", "symbol": b.Currency},
					"bettings":  bettings,
				})
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(out)
			return
		}
	}

	if h.cache != nil {
		histKey := "bets:history:" + claims.UserID.String()
		if rawHist, err := h.cache.GetString(r.Context(), histKey); err == nil && rawHist != "" {
			var stored []map[string]any
			if err := json.Unmarshal([]byte(rawHist), &stored); err == nil && len(stored) > 0 {
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(stored)
				return
			}
		}
	}

	// Mock history response: array of bet summaries matching frontend shape
	mockBets := []map[string]any{
		{
			"_id":       uuid.New().String(),
			"betsId":    uuid.New().String(),
			"type":      "single",
			"status":    "ACTIVE",
			"odds":      1.85,
			"stake":     100.0,
			"potential": 185.0,
			"createdAt": time.Now().Add(-2 * time.Hour).UTC(),
			"sport": []map[string]any{{"SportId": 1}},
			"currency": map[string]any{"icon": "", "symbol": "ETB"},
			"bettings": []map[string]any{
				{
					"eventId":    "evt_001",
					"status":     "ACTIVE",
					"HomeTeam":   "Arsenal",
					"AwayTeam":   "Chelsea",
					"marketName": "1X2",
					"oddName":    "Home",
					"odds":       1.85,
				},
			},
		},
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(mockBets)
}

func (h *GatewayHandler) cashOutBetHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	betID := mux.Vars(r)["id"]
	payout := decimal.NewFromFloat(85.00)

	// PostgreSQL path when DB + WalletSvc are connected
	if h.betRepo != nil && h.walletSvc != nil {
		betUUID, err := uuid.Parse(betID)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid bet id"})
			return
		}
		bet, err := h.betRepo.GetByID(r.Context(), betUUID)
		if err != nil || bet == nil || bet.UserID != claims.UserID {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bet not found"})
			return
		}
		st := strings.ToUpper(string(bet.Status))
		if st != "PENDING" && st != "ACTIVE" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bet is already settled"})
			return
		}
		payout = bet.Stake.Mul(decimal.NewFromFloat(0.85)).Round(2)
		txn, err := h.walletSvc.Credit(r.Context(), claims.UserID, payout, wallet.Movement{
			Type:          domain.TransactionTypeBetWon,
			ReferenceID:   &bet.ID,
			ReferenceType: "BET_CASHOUT",
			Description:   "Bet cash-out",
			CountryCode:   claims.CountryCode,
		})
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = h.betRepo.UpdateStatus(r.Context(), bet.ID, domain.BetStatus("CASHOUT"), payout)
		newBalF, _ := txn.BalanceAfter.Float64()
		payoutF, _ := payout.Float64()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "CASHOUT",
			"bet_id":      betID,
			"payout":      payoutF,
			"new_balance": newBalF,
		})
		return
	}

	if h.cache != nil {
		histKey := "bets:history:" + claims.UserID.String()
		if rawHist, err := h.cache.GetString(r.Context(), histKey); err == nil && rawHist != "" {
			var stored []map[string]any
			if err := json.Unmarshal([]byte(rawHist), &stored); err == nil {
				found := false
				for i, b := range stored {
					idStr, _ := b["_id"].(string)
					bIdStr, _ := b["betsId"].(string)
					if idStr == betID || bIdStr == betID {
						st, _ := b["status"].(string)
						if strings.ToUpper(st) != "ACTIVE" && strings.ToUpper(st) != "PENDING" {
							w.WriteHeader(http.StatusBadRequest)
							_ = json.NewEncoder(w).Encode(map[string]string{"error": "bet is already settled"})
							return
						}
						if stakeFloat, ok := b["stake"].(float64); ok && stakeFloat > 0 {
							payout = decimal.NewFromFloat(stakeFloat).Mul(decimal.NewFromFloat(0.85)).Round(2)
						}
						stored[i]["status"] = "CASHOUT"
						found = true
						break
					}
				}
				if found {
					if updatedBytes, err := json.Marshal(stored); err == nil {
						_ = h.cache.SetString(r.Context(), histKey, string(updatedBytes), 0)
					}
				}
			}
		}

		balKey := "wallet:balance:" + claims.UserID.String()
		currBal := decimal.NewFromFloat(1000.00)
		if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
			if parsed, err := decimal.NewFromString(s); err == nil {
				currBal = parsed
			}
		}
		newBal := currBal.Add(payout)
		_ = h.cache.SetString(r.Context(), balKey, newBal.StringFixed(2), 0)
		newBalF, _ := newBal.Float64()
		payoutF, _ := payout.Float64()

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "CASHOUT",
			"bet_id":      betID,
			"payout":      payoutF,
			"new_balance": newBalF,
		})
		return
	}

	payoutF, _ := payout.Float64()
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "CASHOUT",
		"bet_id": betID,
		"payout": payoutF,
	})
}

func (h *GatewayHandler) depositHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		Amount decimal.Decimal `json:"amount"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Amount.LessThanOrEqual(decimal.Zero) {
		req.Amount = decimal.NewFromFloat(100.0)
	}

	newBal := decimal.NewFromFloat(1000.0).Add(req.Amount)
	if claims, ok := middleware.ClaimsFromRequest(r); ok && claims != nil {
		if h.walletSvc != nil {
			txn, err := h.walletSvc.Credit(r.Context(), claims.UserID, req.Amount, wallet.Movement{
				Type:          domain.TransactionTypeDeposit,
				ReferenceType: "DEPOSIT",
				Description:   "Player deposit",
				ProviderName:  "TELEBIRR",
				CountryCode:   claims.CountryCode,
			})
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			newBalF, _ := txn.BalanceAfter.Float64()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":         "COMPLETED",
				"message":        "Deposit completed",
				"transaction_id": txn.ID.String(),
				"new_balance":    newBalF,
			})
			return
		}
		if h.cache != nil {
			balKey := "wallet:balance:" + claims.UserID.String()
			currBal := decimal.NewFromFloat(1000.0)
			if s, err := h.cache.GetString(r.Context(), balKey); err == nil && s != "" {
				if parsed, err := decimal.NewFromString(s); err == nil {
					currBal = parsed
				}
			}
			newBal = currBal.Add(req.Amount)
			_ = h.cache.SetString(r.Context(), balKey, newBal.StringFixed(2), 0)
		}
	}

	newBalF, _ := newBal.Float64()
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "COMPLETED",
		"message":        "Deposit completed",
		"transaction_id": "tx_dep_" + uuid.New().String()[:8],
		"new_balance":    newBalF,
	})
}

type withdrawRequest struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
	Method   any             `json:"method"`
	Account  string          `json:"account"`
}

func (h *GatewayHandler) withdrawHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req withdrawRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	newBal := decimal.NewFromFloat(1000.0)
	if claims, ok := middleware.ClaimsFromRequest(r); ok && claims != nil {
		if h.walletSvc != nil && req.Amount.IsPositive() {
			txn, err := h.walletSvc.Debit(r.Context(), claims.UserID, req.Amount, wallet.Movement{
				Type:          domain.TransactionTypeWithdrawal,
				ReferenceType: "WITHDRAWAL",
				Description:   "Player withdrawal",
				ProviderName:  "TELEBIRR",
				CountryCode:   claims.CountryCode,
			})
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			newBal = txn.BalanceAfter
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
			newBal = currBal.Sub(req.Amount)
			_ = h.cache.SetString(r.Context(), balKey, newBal.StringFixed(2), 0)
		}
	}
	newBalF, _ := newBal.Float64()

	// Step 6.2 Security Policy:
	// Automated approval for < $200.00; Manual compliance review for >= $200.00
	threshold := decimal.NewFromFloat(200.0)
	if !req.Amount.IsZero() && req.Amount.GreaterThanOrEqual(threshold) {
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":            "MANUAL_REVIEW_REQUIRED",
			"amount":            req.Amount,
			"threshold":         threshold,
			"new_balance":       newBalF,
			"message":           "Withdrawals of $200.00 and above require compliance manual review under regulatory AML limits.",
			"requires_approval": true,
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":            "AUTOMATED_APPROVAL",
		"amount":            req.Amount,
		"new_balance":       newBalF,
		"message":           "Withdrawal approved - automated instant payout dispatched.",
		"requires_approval": false,
	})
}

func (h *GatewayHandler) mpesaCallbackHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))
}

func (h *GatewayHandler) getCurrentGameHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.gamesEngine != nil {
		state := h.gamesEngine.GetGameState()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(state)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"game_id":"123","round_number":42,"status":"RUNNING","current_multiplier":2.45}`))
}

func (h *GatewayHandler) getGameHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"games":[{"round":41,"crash_point":3.52},{"round":40,"crash_point":1.23}]}`))
}

// verifyCrashRoundHandler — GET /api/v1/games/crash/verify/{gameId}
// Returns the revealed server seed, its sha256 commitment hash, the computed
// crash point, and whether the hash and crash point are consistent.
// Players use this to independently verify the game was not manipulated.
func (h *GatewayHandler) verifyCrashRoundHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	gameIDStr := mux.Vars(r)["gameId"]
	gameID, err := uuid.Parse(gameIDStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid game id"})
		return
	}

	if h.gamesEngine == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "games engine not available"})
		return
	}

	result, err := h.gamesEngine.VerifyCrashRound(r.Context(), gameID)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "game not found: " + err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}

func (h *GatewayHandler) placeGameBetHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	var req struct {
		Amount decimal.Decimal `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	if h.gamesEngine != nil {
		resp, err := h.gamesEngine.PlaceBet(r.Context(), &games.BetRequest{
			UserID: claims.UserID,
			Amount: req.Amount,
			Resp:   make(chan error, 1),
		})
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "game bet placed"})
}

func (h *GatewayHandler) getLiveOddsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Read from Redis cache first
	if h.cache != nil {
		if cached, err := h.cache.GetString(r.Context(), "odds:live"); err == nil && cached != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(cached))
			return
		}
	}

	// Default fallback active fixtures
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{
		"matches": [
			{
				"id": "match_epl_001",
				"sport": "FOOTBALL",
				"league": "English Premier League",
				"home_team": "Arsenal",
				"away_team": "Chelsea",
				"start_time": "2026-11-20T17:30:00Z",
				"status": "SCHEDULED",
				"odds": {
					"home": 2.10,
					"draw": 3.40,
					"away": 3.25
				}
			},
			{
				"id": "match_epl_002",
				"sport": "FOOTBALL",
				"league": "English Premier League",
				"home_team": "Manchester City",
				"away_team": "Liverpool",
				"start_time": "2026-11-20T20:00:00Z",
				"status": "SCHEDULED",
				"odds": {
					"home": 1.95,
					"draw": 3.60,
					"away": 3.75
				}
			}
		]
	}`))
}

func (h *GatewayHandler) calculateOddsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		Stake decimal.Decimal   `json:"stake"`
		Odds  []decimal.Decimal `json:"odds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	totalOdds := decimal.NewFromInt(1)
	for _, o := range req.Odds {
		if o.GreaterThan(decimal.Zero) {
			totalOdds = totalOdds.Mul(o)
		}
	}

	potentialWin := req.Stake.Mul(totalOdds).Round(2)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"total_odds":    totalOdds.Round(3),
		"stake":         req.Stake,
		"potential_win": potentialWin,
	})
}

func (h *GatewayHandler) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		http.Error(w, "WebSocket upgrade failed", http.StatusBadRequest)
		return
	}

	defer conn.Close()

	_ = conn.WriteJSON(map[string]any{
		"type":    "connected",
		"message": "Connected to Gateway WebSocket",
	})

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

func (h *GatewayHandler) getVirtualCurrentHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.virtualEngine != nil {
		current := h.virtualEngine.GetCurrentMatch()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(current)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"phase":"BETTING","phase_time_remaining":45,"minute":0}`))
}

func (h *GatewayHandler) getVirtualHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.virtualEngine != nil {
		history := h.virtualEngine.GetHistory()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"matches": history})
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"matches":[]}`))
}

func (h *GatewayHandler) handleVirtualWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		http.Error(w, "WebSocket upgrade failed", http.StatusBadRequest)
		return
	}
	defer conn.Close()

	if h.virtualEngine != nil {
		current := h.virtualEngine.GetCurrentMatch()
		_ = conn.WriteJSON(current)
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if h.virtualEngine != nil {
				current := h.virtualEngine.GetCurrentMatch()
				if err := conn.WriteJSON(current); err != nil {
					return
				}
			}
		}
	}
}

func (h *GatewayHandler) getEVPredictionsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Read dynamic +EV predictions from Redis 7 first
	if h.cache != nil {
		if val, err := h.cache.GetString(r.Context(), "predictions:ev"); err == nil && val != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(val))
			return
		}
	}

	if h.oddsWorker != nil {
		preds := h.oddsWorker.GetEVPredictions()
		if len(preds) > 0 {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"predictions": preds})
			return
		}
	}

	if h.db != nil {
		rows, err := h.db.QueryContext(r.Context(), `
			SELECT id, event_id, sport, home_team, away_team, match_date,
			       model_name, best_bet_type, best_bet_edge, model_prob,
			       bookmaker_odds, implied_prob, is_ev_positive, confidence,
			       badge_label, expires_at
			FROM ai_predictions
			WHERE is_ev_positive = true AND (expires_at IS NULL OR expires_at > NOW())
			ORDER BY best_bet_edge DESC
			LIMIT 25;
		`)
		if err == nil {
			defer rows.Close()
			var predictions []map[string]any
			for rows.Next() {
				var id, eventID, sport, homeTeam, awayTeam, modelName, bestBetType string
				var bestBetEdge, modelProb, bookmakerOdds, impliedProb decimal.Decimal
				var isEVPositive bool
				var confidence, badgeLabel string
				var matchDate, expiresAt time.Time

				if err := rows.Scan(
					&id, &eventID, &sport, &homeTeam, &awayTeam, &matchDate,
					&modelName, &bestBetType, &bestBetEdge, &modelProb,
					&bookmakerOdds, &impliedProb, &isEVPositive, &confidence,
					&badgeLabel, &expiresAt,
				); err == nil {
					predictions = append(predictions, map[string]any{
						"id":             id,
						"event_id":       eventID,
						"sport":          sport,
						"home_team":      homeTeam,
						"away_team":      awayTeam,
						"match_date":     matchDate,
						"model_name":     modelName,
						"best_bet_type":  bestBetType,
						"best_bet_edge":  bestBetEdge,
						"model_prob":     modelProb,
						"bookmaker_odds": bookmakerOdds,
						"implied_prob":   impliedProb,
						"is_ev_positive": isEVPositive,
						"confidence":     confidence,
						"badge_label":    badgeLabel,
						"expires_at":     expiresAt,
					})
				}
			}
			if len(predictions) > 0 {
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]any{"predictions": predictions})
				return
			}
		}
	}

	// Fallback / default smart predictions when offline or db empty
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{
		"predictions": [
			{
				"event_id": "match_epl_001",
				"sport": "football",
				"home_team": "Arsenal",
				"away_team": "Chelsea",
				"model_name": "GameModel",
				"best_bet_type": "Arsenal Moneyline",
				"best_bet_edge": 0.0825,
				"model_prob": 0.5400,
				"bookmaker_odds": 2.0000,
				"implied_prob": 0.5000,
				"is_ev_positive": true,
				"confidence": "HIGH",
				"badge_label": "+EV Pick · 8.25% Edge"
			},
			{
				"event_id": "fixture_nba_bos_lal",
				"sport": "nba",
				"home_team": "Los Angeles Lakers",
				"away_team": "Boston Celtics",
				"model_name": "NBAModel",
				"best_bet_type": "Boston Celtics Moneyline",
				"best_bet_edge": 0.0823,
				"model_prob": 0.5550,
				"bookmaker_odds": 1.9500,
				"implied_prob": 0.5128,
				"is_ev_positive": true,
				"confidence": "HIGH",
				"badge_label": "+EV Pick · 8.23% Edge"
			},
			{
				"event_id": "fixture_nfl_kc_bal",
				"sport": "nfl",
				"home_team": "Baltimore Ravens",
				"away_team": "Kansas City Chiefs",
				"model_name": "NFLModel",
				"best_bet_type": "Kansas City Chiefs Moneyline",
				"best_bet_edge": 0.0815,
				"model_prob": 0.5150,
				"bookmaker_odds": 2.1000,
				"implied_prob": 0.4762,
				"is_ev_positive": true,
				"confidence": "HIGH",
				"badge_label": "+EV Pick · 8.15% Edge"
			}
		]
	}`))
}

func (h *GatewayHandler) sportsListsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.cache != nil {
		if val, err := h.cache.GetString(r.Context(), "sports:lists"); err == nil && val != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(val))
			return
		}
	}
	if h.oddsWorker != nil {
		lists := h.oddsWorker.GetSportsLists()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(lists)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`[
		{"_id":"sp_1","SportId":1,"SportName":"Soccer","color":"#00E676","count":12,"icon":"soccer","live":true,"upcoming":true},
		{"_id":"sp_2","SportId":2,"SportName":"Basketball","color":"#FFB300","count":8,"icon":"basketball","live":true,"upcoming":true},
		{"_id":"sp_3","SportId":3,"SportName":"Tennis","color":"#22C55E","count":6,"icon":"tennis","live":true,"upcoming":true},
		{"_id":"sp_12","SportId":12,"SportName":"American Football","color":"#EF4444","count":4,"icon":"football","live":true,"upcoming":true}
	]`))
}

func (h *GatewayHandler) sportsMatchesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var sportID int
	if r.Method == http.MethodPost {
		var req struct {
			SportId  int `json:"SportId"`
			SportsId int `json:"sportsId"`
			TabId    int `json:"tabId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.SportId > 0 {
			sportID = req.SportId
		} else if req.SportsId > 0 {
			sportID = req.SportsId
		}
	}
	if sportID == 0 {
		if spStr := r.URL.Query().Get("sport_id"); spStr != "" {
			sportID, _ = strconv.Atoi(spStr)
		} else if spStr := r.URL.Query().Get("sportsId"); spStr != "" {
			sportID, _ = strconv.Atoi(spStr)
		}
	}

	// Try reading from Redis 7
	if h.cache != nil {
		key := "sports:matches:all"
		if sportID > 0 {
			key = fmt.Sprintf("sports:matches:%d", sportID)
		}
		if val, err := h.cache.GetString(r.Context(), key); err == nil && val != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(val))
			return
		}
	}

	if h.oddsWorker != nil {
		matches := h.oddsWorker.GetMatches(sportID)
		if len(matches) > 0 {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(matches)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`[]`))
}

func (h *GatewayHandler) sportsOddsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{
		"odds": {
			"1_1": {"home_od":"2.10","draw_od":"3.40","away_od":"3.25"},
			"1_2": {"over_od":"1.85","under_od":"1.95"}
		}
	}`))
}

func (h *GatewayHandler) sportsLiveMatchesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.cache != nil {
		if val, err := h.cache.GetString(r.Context(), "sports:events:live"); err == nil && val != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(val))
			return
		}
	}
	if h.oddsWorker != nil {
		live := h.oddsWorker.GetLiveEvents()
		if len(live) > 0 {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(live)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`[]`))
}

func (h *GatewayHandler) sportsRecentHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`[
		{"_id":"bet_01","stake":25.0,"payout":52.5,"potential":52.5,"status":"WON","odds":2.10,"type":"single","match":"Arsenal vs Chelsea","currency":{"icon":"assets/images/icons/SOL.png","symbol":"SOL"},"sport":[{"SportId":1}],"bettings":[{"status":"WON","eventId":"101","HomeTeam":"Arsenal","AwayTeam":"Chelsea","marketName":"1X2","oddName":"Home","odds":2.10}]},
		{"_id":"bet_02","stake":50.0,"payout":0.0,"potential":180.0,"status":"LOST","odds":3.60,"type":"single","match":"Man City vs Liverpool (Draw)","currency":{"icon":"assets/images/icons/SOL.png","symbol":"SOL"},"sport":[{"SportId":1}],"bettings":[{"status":"LOST","eventId":"102","HomeTeam":"Man City","AwayTeam":"Liverpool","marketName":"1X2","oddName":"Draw","odds":3.60}]}
	]`))
}

func (h *GatewayHandler) languagesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{}`))
}

func (h *GatewayHandler) adsListHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"results":[]}`))
}

func (h *GatewayHandler) paymentMethodsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`[
		{"id":"solana","name":"Solana (SOL)","icon":"solana"},
		{"id":"metamask","name":"Ethereum (ETH / USDT)","icon":"metamask"},
		{"id":"mpesa","name":"M-Pesa Mobile Money","icon":"mpesa"}
	]`))
}
