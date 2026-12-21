package http

// casino_handlers.go — HTTP handlers for the casino game suite.
//
// Routes (all mounted by GatewayHandler.RegisterRoutes):
//
//   GET  /api/v1/games/list                   — lobby catalogue
//   GET  /api/v1/games/history                — all-bets table (public)
//   GET  /api/v1/games/history/me             — my-bets table (JWT required)
//   POST /api/v1/games/{gameId}/play          — run a round (JWT required)
//   GET  /api/v1/games/{roundId}/verify       — provably-fair verify
//
// Legacy compatibility shim (keeps old v2 callers working):
//   POST /api/v2/games/list    → same as GET /api/v1/games/list
//   POST /api/v2/games/history → same as GET /api/v1/games/history
//   POST /api/v2/games/turn    → maps to POST /api/v1/games/{gameId}/play

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/betting-platform/internal/casino"
	"github.com/betting-platform/internal/infrastructure/http/middleware"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/shopspring/decimal"
)

// verifyCasinoSeedHash recomputes sha256(serverSeed) and compares to the
// committed hash. Returns false if the seed is blank (not yet revealed).
func verifyCasinoSeedHash(serverSeed, serverSeedHash string) bool {
	if serverSeed == "" {
		return false
	}
	h := sha256.Sum256([]byte(serverSeed))
	computed := hex.EncodeToString(h[:])
	return computed == serverSeedHash
}

// ── Route registration ────────────────────────────────────────────────────────

func (h *GatewayHandler) RegisterCasinoRoutes(r *mux.Router) {
	api := r.PathPrefix("/api/v1").Subrouter()

	// Public endpoints
	api.HandleFunc("/games/list", h.casinoListHandler).Methods("GET", "POST", "OPTIONS")
	api.HandleFunc("/games/history", h.casinoAllHistoryHandler).Methods("GET", "POST", "OPTIONS")

	// Protected endpoints
	protected := api.PathPrefix("").Subrouter()
	if h.jwtSvc != nil {
		protected.Use(middleware.JWTAuth(h.jwtSvc))
	}
	protected.HandleFunc("/games/history/me", h.casinoMyHistoryHandler).Methods("GET")
	protected.HandleFunc("/games/{gameId}/play", h.casinoPlayHandler).Methods("POST")
	protected.HandleFunc("/games/{roundId}/verify", h.casinoVerifyHandler).Methods("GET")

	// ── Legacy v2 shims ──────────────────────────────────────────────────────
	// The existing casino views call api/v2/games/* — keep them working while
	// we migrate them to v1 (the views are updated in the same PR).
	r.HandleFunc("/api/v2/games/list", h.casinoListHandler).Methods("GET", "POST", "OPTIONS")
	r.HandleFunc("/api/v2/games/history", h.casinoAllHistoryHandler).Methods("GET", "POST", "OPTIONS")

	v2Protected := r.PathPrefix("/api/v2/games").Subrouter()
	if h.jwtSvc != nil {
		v2Protected.Use(middleware.JWTAuth(h.jwtSvc))
	}
	v2Protected.HandleFunc("/turn", h.casinoV2TurnHandler).Methods("POST")
}

// ── Handler: GET /api/v1/games/list ──────────────────────────────────────────

func (h *GatewayHandler) casinoListHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(casino.AllGames)
}

// ── Handler: GET /api/v1/games/history ───────────────────────────────────────

func (h *GatewayHandler) casinoAllHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.casinoEngine == nil {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode([]any{})
		return
	}
	rows := h.casinoEngine.GetHistory(r.Context(), nil, 50)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(rows)
}

// ── Handler: GET /api/v1/games/history/me ────────────────────────────────────

func (h *GatewayHandler) casinoMyHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}
	if h.casinoEngine == nil {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode([]any{})
		return
	}
	uid := claims.UserID
	rows := h.casinoEngine.GetHistory(r.Context(), &uid, 50)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(rows)
}

// ── Handler: POST /api/v1/games/{gameId}/play ─────────────────────────────────

func (h *GatewayHandler) casinoPlayHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	gameID := mux.Vars(r)["gameId"]

	var req casino.PlayRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	req.GameID = gameID
	req.UserID = claims.UserID
	req.CountryCode = claims.CountryCode

	if h.casinoEngine == nil {
		// No engine wired — return a mock result so the UI renders.
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":           "WIN",
			"round_id":         uuid.New().String(),
			"server_seed_hash": "demo_hash",
			"server_seed":      "demo_seed",
			"client_seed":      "demo",
			"index":            0,
			"roll":             5000,
			"number":           7,
			"result":           2.5,
			"profit":           req.Amount,
			"payout":           req.Amount.Mul(decimal.NewFromFloat(2)),
			"new_balance":      1000,
			"game_id":          gameID,
		})
		return
	}

	result, err := h.casinoEngine.Play(r.Context(), req)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}

// ── Handler: GET /api/v1/games/{roundId}/verify ───────────────────────────────

func (h *GatewayHandler) casinoVerifyHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	roundIDStr := mux.Vars(r)["roundId"]
	roundID, err := uuid.Parse(roundIDStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid round id"})
		return
	}

	if h.db == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "database not available"})
		return
	}

	var serverSeed, serverSeedHash, clientSeed string
	err = h.db.QueryRowContext(r.Context(), `
		SELECT server_seed, server_seed_hash, client_seed
		FROM games WHERE id = $1`, roundID,
	).Scan(&serverSeed, &serverSeedHash, &clientSeed)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "round not found"})
		return
	}

	// Verify: sha256(serverSeed) must equal serverSeedHash.
	hashVerified := verifyCasinoSeedHash(serverSeed, serverSeedHash)

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"round_id":         roundID,
		"server_seed":      serverSeed,
		"server_seed_hash": serverSeedHash,
		"client_seed":      clientSeed,
		"hash_verified":    hashVerified,
	})
}

// ── Handler: POST /api/v2/games/turn (legacy shim) ────────────────────────────

func (h *GatewayHandler) casinoV2TurnHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	claims, ok := middleware.ClaimsFromRequest(r)
	if !ok || claims == nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return
	}

	// v2 turn body: { gameId, userId, currency, amount, ...game params }
	var body map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload"})
		return
	}

	var gameID string
	if raw, ok := body["gameId"]; ok {
		_ = json.Unmarshal(raw, &gameID)
	}

	var amount decimal.Decimal
	if raw, ok := body["amount"]; ok {
		_ = json.Unmarshal(raw, &amount)
	}

	req := casino.PlayRequest{
		GameID:      gameID,
		UserID:      claims.UserID,
		Amount:      amount,
		CountryCode: claims.CountryCode,
	}

	// Map legacy fields.
	if raw, ok := body["color"]; ok {
		_ = json.Unmarshal(raw, &req.Color)
	}
	if raw, ok := body["multiplier"]; ok {
		_ = json.Unmarshal(raw, &req.Multiplier)
	}
	if raw, ok := body["difficulty"]; ok {
		_ = json.Unmarshal(raw, &req.Difficulty)
	}
	if raw, ok := body["pins"]; ok {
		_ = json.Unmarshal(raw, &req.Pins)
	}
	if raw, ok := body["selected"]; ok {
		_ = json.Unmarshal(raw, &req.Selected)
	}
	if raw, ok := body["bet"]; ok {
		_ = json.Unmarshal(raw, &req.Bet)
	}
	if raw, ok := body["mode"]; ok {
		var m bool
		if json.Unmarshal(raw, &m) == nil {
			req.Mode = &m
		}
	}
	if raw, ok := body["target"]; ok {
		_ = json.Unmarshal(raw, &req.Target)
	}

	if h.casinoEngine == nil || gameID == "" || amount.IsZero() {
		// Demo fallback.
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "WIN",
			"index":   0,
			"roll":    5000,
			"number":  7,
			"result":  2.5,
			"payout":  amount.Mul(decimal.NewFromFloat(2)),
			"profit":  amount,
			"picked":  []int{1, 5, 10, 15, 20, 25, 30, 35, 7, 40},
			"color":   []string{"red", "blue", "green", "red", "blue"},
			"game_id": gameID,
		})
		return
	}

	result, err := h.casinoEngine.Play(r.Context(), req)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}
