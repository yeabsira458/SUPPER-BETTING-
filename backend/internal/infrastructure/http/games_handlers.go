package http

import (
	"encoding/json"
	"net/http"

	"github.com/betting-platform/internal/core/usecase/games"
	"github.com/betting-platform/internal/infrastructure/websocket"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	gorillaWS "github.com/gorilla/websocket"
	"github.com/shopspring/decimal"
)

// GamesHandler handles games service HTTP and WebSocket requests
type GamesHandler struct {
	gamesEngine *games.CrashGameEngine
	hub         *websocket.Hub
}

var gamesUpgrader = gorillaWS.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for dev/staging
	},
}

func NewGamesHandler(gamesEngine *games.CrashGameEngine, hub *websocket.Hub) *GamesHandler {
	return &GamesHandler{
		gamesEngine: gamesEngine,
		hub:         hub,
	}
}

func (h *GamesHandler) RegisterRoutes(r *mux.Router) {
	// Health check
	r.HandleFunc("/health", h.healthCheckHandler).Methods("GET")

	// Game REST API
	api := r.PathPrefix("/api/v1").Subrouter()
	api.HandleFunc("/games/crash/current", h.getCurrentGameHandler).Methods("GET")
	api.HandleFunc("/games/crash/history", h.getGameHistoryHandler).Methods("GET")
	api.HandleFunc("/games/crash/bet", h.placeGameBetHandler).Methods("POST")
	api.HandleFunc("/games/crash/cashout", h.cashoutGameBetHandler).Methods("POST")

	// WebSocket endpoint for live games
	r.HandleFunc("/ws/games/{gameId}", h.handleWebSocket)
	r.HandleFunc("/ws/games", h.handleWebSocket)
}

func (h *GamesHandler) healthCheckHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"healthy","service":"games"}`))
}

func (h *GamesHandler) getCurrentGameHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	state := h.gamesEngine.GetGameState()
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(state)
}

func (h *GamesHandler) getGameHistoryHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"games":[{"round":41,"crash_point":3.52},{"round":40,"crash_point":1.23}]}`))
}

func (h *GamesHandler) placeGameBetHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		UserID uuid.UUID       `json:"user_id"`
		Amount decimal.Decimal `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	betReq := &games.BetRequest{
		UserID: req.UserID,
		Amount: req.Amount,
		Resp:   make(chan error, 1),
	}

	resp, err := h.gamesEngine.PlaceBet(r.Context(), betReq)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *GamesHandler) cashoutGameBetHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		BetID uuid.UUID `json:"bet_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	resp, err := h.gamesEngine.Cashout(r.Context(), &games.CashoutRequest{
		BetID: req.BetID,
	})
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *GamesHandler) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := gamesUpgrader.Upgrade(w, r, nil)
	if err != nil {
		http.Error(w, "WebSocket upgrade failed", http.StatusBadRequest)
		return
	}

	gameID := mux.Vars(r)["gameId"]
	client := websocket.NewClient(h.hub, conn, gameID)
	h.hub.Register(client)

	// Send current game state upon connection
	state := h.gamesEngine.GetGameState()
	stateBytes, err := json.Marshal(map[string]any{
		"type":  "connected",
		"state": state,
	})
	if err == nil {
		_ = conn.WriteMessage(gorillaWS.TextMessage, stateBytes)
	}

	// Start pump loops
	go client.WritePump()
	client.ReadPump(func(msg []byte) {
		var payload struct {
			Action string `json:"action"`
			BetID  string `json:"bet_id"`
		}
		if err := json.Unmarshal(msg, &payload); err == nil && payload.Action == "cashout" {
			betUUID, err := uuid.Parse(payload.BetID)
			if err == nil {
				_, _ = h.gamesEngine.Cashout(r.Context(), &games.CashoutRequest{
					BetID: betUUID,
				})
			}
		}
	})
}
