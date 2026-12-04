package http

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nats-io/nats.go"
)

type wsClient struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *wsClient) writeBytes(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return c.conn.WriteMessage(websocket.TextMessage, b)
}

// CrashPlayer represents a player in the current Crash round
type CrashPlayer struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Stake      float64 `json:"stake"`
	AutoTarget float64 `json:"auto_target,omitempty"`
	CashedOut  bool    `json:"cashed_out"`
	CashoutAt  float64 `json:"cashout_at,omitempty"`
	Profit     float64 `json:"profit,omitempty"`
}

// CrashHistoryItem represents a past crash round
type CrashHistoryItem struct {
	Round      int     `json:"round"`
	CrashPoint float64 `json:"crash_point"`
}

// WSHub manages WebSocket clients, NATS JetStream subscription, and the 100ms Crash game loop.
type WSHub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}

	crashMu      sync.RWMutex
	round        int
	status       string // "WAITING", "RUNNING", "CRASHED"
	multiplier   float64
	crashPoint   float64
	countdown    float64
	startTime    time.Time
	history      []CrashHistoryItem
	players      []CrashPlayer
	natsConn     *nats.Conn
}

// NewWSHub creates a new WebSocket Hub
func NewWSHub() *WSHub {
	return &WSHub{
		clients: make(map[*wsClient]struct{}),
		round:   43,
		status:  "WAITING",
		multiplier: 1.00,
		countdown:  3.0,
		history: []CrashHistoryItem{
			{Round: 42, CrashPoint: 2.45},
			{Round: 41, CrashPoint: 3.52},
			{Round: 40, CrashPoint: 1.23},
			{Round: 39, CrashPoint: 8.45},
			{Round: 38, CrashPoint: 2.10},
			{Round: 37, CrashPoint: 1.05},
			{Round: 36, CrashPoint: 4.18},
		},
	}
}

// Start launches the NATS subscriber (if available) and the 100ms Crash ticker.
func (h *WSHub) Start(ctx context.Context, natsURL string) {
	if natsURL != "" {
		go h.subscribeNATS(natsURL)
	}
	go h.runCrashTicker(ctx)
}

func (h *WSHub) subscribeNATS(natsURL string) {
	nc, err := nats.Connect(natsURL, nats.Timeout(2*time.Second))
	if err != nil {
		log.Printf("[WSHub] NATS not available at %s (using direct in-process broadcast): %v", natsURL, err)
		return
	}
	h.natsConn = nc

	_, err = nc.Subscribe("sports.odds.updated", func(msg *nats.Msg) {
		var payload json.RawMessage = msg.Data
		h.Broadcast(map[string]any{
			"type": "odds_update",
			"data": payload,
		})
	})
	if err != nil {
		log.Printf("[WSHub] NATS subscribe error: %v", err)
		return
	}
	log.Printf("[WSHub] Subscribed to NATS sports.odds.updated")
}

// Broadcast sends a JSON-serializable payload to all connected WebSocket clients.
func (h *WSHub) Broadcast(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.RLock()
	clients := make([]*wsClient, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	for _, c := range clients {
		if err := c.writeBytes(b); err != nil {
			h.removeClient(c)
		}
	}
}

func (h *WSHub) addClient(c *wsClient) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *WSHub) removeClient(c *wsClient) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		_ = c.conn.Close()
	}
	h.mu.Unlock()
}

// HandleWS upgrades HTTP connections at /ws and streams live odds + Crash ticks.
func (h *WSHub) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		http.Error(w, "WebSocket upgrade failed", http.StatusBadRequest)
		return
	}

	client := &wsClient{conn: conn}
	h.addClient(client)
	defer h.removeClient(client)

	// Send initial snapshot
	h.crashMu.RLock()
	initMsg := map[string]any{
		"type":        "crash_tick",
		"round":       h.round,
		"status":      h.status,
		"multiplier":  h.multiplier,
		"countdown":   h.countdown,
		"crash_point": h.crashPoint,
		"history":     h.history,
		"players":     h.players,
	}
	h.crashMu.RUnlock()
	if b, err := json.Marshal(initMsg); err == nil {
		_ = client.writeBytes(b)
	}

	for {
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var incoming struct {
			Type       string  `json:"type"`
			Name       string  `json:"name"`
			Stake      float64 `json:"stake"`
			Multiplier float64 `json:"multiplier"`
		}
		if err := json.Unmarshal(msgBytes, &incoming); err == nil {
			switch incoming.Type {
			case "crash_bet":
				h.crashMu.Lock()
				name := incoming.Name
				if name == "" {
					name = "You"
				}
				h.players = append([]CrashPlayer{{
					ID:    "you",
					Name:  name,
					Stake: incoming.Stake,
				}}, h.players...)
				h.crashMu.Unlock()
			case "crash_cashout":
				h.crashMu.Lock()
				for i := range h.players {
					if h.players[i].ID == "you" && !h.players[i].CashedOut {
						h.players[i].CashedOut = true
						h.players[i].CashoutAt = incoming.Multiplier
						h.players[i].Profit = math.Round(h.players[i].Stake*incoming.Multiplier*100) / 100
					}
				}
				h.crashMu.Unlock()
			}
		}
	}
}

func (h *WSHub) seedRoundPlayers() []CrashPlayer {
	names := []string{"Abebe_ET", "Dawit99", "Sara_Bet", "Kofi_GH", "Yonas_VIP", "Meron_Addis", "Tadesse7"}
	count := 4 + rand.Intn(4)
	players := make([]CrashPlayer, 0, count)
	for i := 0; i < count; i++ {
		stake := float64((1 + rand.Intn(20)) * 25)
		auto := math.Round((1.25+rand.Float64()*4.5)*100) / 100
		players = append(players, CrashPlayer{
			ID:         names[i%len(names)],
			Name:       names[i%len(names)],
			Stake:      stake,
			AutoTarget: auto,
		})
	}
	return players
}

func generateCrashPoint() float64 {
	// Realistic crash distribution with 3% instant crash at 1.00x
	u := rand.Float64()
	if u < 0.03 {
		return 1.00
	}
	cp := 0.97 / (1.0 - u)
	if cp > 35.0 {
		cp = 35.0
	}
	return math.Round(cp*100) / 100
}

func (h *WSHub) runCrashTicker(ctx context.Context) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	h.crashMu.Lock()
	h.status = "WAITING"
	h.countdown = 3.0
	h.multiplier = 1.00
	h.players = h.seedRoundPlayers()
	h.crashMu.Unlock()

	phaseEnd := time.Now().Add(3 * time.Second)

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			h.crashMu.Lock()
			var includeHistory bool
			switch h.status {
			case "WAITING":
				rem := phaseEnd.Sub(now).Seconds()
				if rem <= 0 {
					h.status = "RUNNING"
					h.multiplier = 1.00
					h.crashPoint = generateCrashPoint()
					h.startTime = now
					h.countdown = 0
				} else {
					h.countdown = math.Round(rem*10) / 10
				}
			case "RUNNING":
				elapsed := now.Sub(h.startTime).Seconds()
				mult := math.Round(math.Exp(0.085*elapsed)*100) / 100
				if mult < 1.00 {
					mult = 1.00
				}
				// Process simulated player auto-cashouts
				for i := range h.players {
					if !h.players[i].CashedOut && h.players[i].AutoTarget > 1.0 && mult >= h.players[i].AutoTarget {
						h.players[i].CashedOut = true
						h.players[i].CashoutAt = h.players[i].AutoTarget
						h.players[i].Profit = math.Round(h.players[i].Stake*h.players[i].AutoTarget*100) / 100
					}
				}
				if mult >= h.crashPoint {
					h.multiplier = h.crashPoint
					h.status = "CRASHED"
					h.history = append([]CrashHistoryItem{{
						Round:      h.round,
						CrashPoint: h.crashPoint,
					}}, h.history...)
					if len(h.history) > 15 {
						h.history = h.history[:15]
					}
					includeHistory = true
					phaseEnd = now.Add(2500 * time.Millisecond)
				} else {
					h.multiplier = mult
				}
			case "CRASHED":
				if now.After(phaseEnd) {
					h.round++
					h.status = "WAITING"
					h.multiplier = 1.00
					h.countdown = 3.0
					h.players = h.seedRoundPlayers()
					includeHistory = true
					phaseEnd = now.Add(3 * time.Second)
				}
			}

			msg := map[string]any{
				"type":       "crash_tick",
				"round":      h.round,
				"status":     h.status,
				"multiplier": h.multiplier,
				"countdown":  h.countdown,
				"players":    h.players,
			}
			if h.status == "CRASHED" {
				msg["crash_point"] = h.crashPoint
			}
			if includeHistory {
				msg["history"] = h.history
			}
			h.crashMu.Unlock()

			h.Broadcast(msg)
		}
	}
}
