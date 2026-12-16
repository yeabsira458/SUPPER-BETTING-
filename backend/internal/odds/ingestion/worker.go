package ingestion

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/betting-platform/internal/infrastructure/storage"
	"github.com/nats-io/nats.go"
)

// IngestionConfig configures the live odds worker
type IngestionConfig struct {
	OddsAPIKey   string
	PollInterval time.Duration
	HouseMargin  float64 // 0.05 = 5% vig
	NatsURL      string
}

// OddsUpdateEvent is published to NATS JetStream
type OddsUpdateEvent struct {
	EventType string          `json:"event_type"`
	Timestamp int64           `json:"timestamp"`
	SportID   int             `json:"sport_id"`
	EventID   int             `json:"event_id"`
	HomeTeam  string          `json:"home_team"`
	AwayTeam  string          `json:"away_team"`
	Odds      json.RawMessage `json:"odds"`
	SS        string          `json:"ss"`
}

// SportCategory defines the sports list item
type SportCategory struct {
	ID        string `json:"_id"`
	SportID   int    `json:"SportId"`
	SportName string `json:"SportName"`
	Color     string `json:"color"`
	Count     int    `json:"count"`
	Icon      string `json:"icon"`
	Live      bool   `json:"live"`
	Upcoming  bool   `json:"upcoming"`
}

// LeagueGroup models the frontend sports matches list response
type LeagueGroup struct {
	LeagueID   int          `json:"LeagueId"`
	LeagueName string       `json:"LeagueName"`
	League     LeagueInfo   `json:"league"`
	Events     []MatchEvent `json:"events"`
}

type LeagueInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	CC   string `json:"cc"`
}

type TeamInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	CC   string `json:"cc,omitempty"`
}

type MarketOdds struct {
	HomeOD   string `json:"home_od,omitempty"`
	DrawOD   string `json:"draw_od,omitempty"`
	AwayOD   string `json:"away_od,omitempty"`
	OverOD   string `json:"over_od,omitempty"`
	UnderOD  string `json:"under_od,omitempty"`
	Handicap string `json:"handicap,omitempty"`
	Update1  string `json:"update1,omitempty"` // "1"=up, "2"=down
	Update2  string `json:"update2,omitempty"`
	Update3  string `json:"update3,omitempty"`
}

type MatchEvent struct {
	ID           int                   `json:"id"`
	Home         TeamInfo              `json:"home"`
	Away         TeamInfo              `json:"away"`
	League       LeagueInfo            `json:"league"`
	SportID      int                   `json:"sport_id"`
	SS           string                `json:"ss"`
	Time         int64                 `json:"time"`
	TimeStatus   int                   `json:"time_status"` // 1 = Live, 0 = Upcoming
	Minute       int                   `json:"minute,omitempty"`
	Odds         map[string]MarketOdds `json:"odds"`
	IsEVPositive bool                  `json:"is_ev_positive,omitempty"`
	EVPick       map[string]any        `json:"ev_pick,omitempty"`
}

// LiveOddsWorker orchestrates continuous odds ingestion, vig calculation, Redis persistence, and NATS JetStream publishing
type LiveOddsWorker struct {
	config     IngestionConfig
	cache      *storage.RedisCache
	db         *sql.DB // optional — used by realFetchFromTheOddsAPI for match persistence
	natsConn   *nats.Conn
	jetStream  nats.JetStreamContext
	httpClient *http.Client
	onUpdate   func(OddsUpdateEvent)
	mu         sync.RWMutex
	activeData map[int][]LeagueGroup // keyed by sportID
	running    bool
	stopChan   chan struct{}
}

// SetOnUpdate registers an in-process callback invoked whenever odds update (used when NATS is offline).
func (w *LiveOddsWorker) SetOnUpdate(fn func(OddsUpdateEvent)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onUpdate = fn
}

// SetDB injects a *sql.DB so the worker can persist real matches to PostgreSQL.
// Call this after construction but before Start.
func (w *LiveOddsWorker) SetDB(db *sql.DB) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.db = db
}

// NewLiveOddsWorker initializes the ingestion worker
func NewLiveOddsWorker(cfg IngestionConfig, cache *storage.RedisCache) *LiveOddsWorker {
	if cfg.OddsAPIKey == "" {
		cfg.OddsAPIKey = os.Getenv("ODDS_API_KEY")
		if cfg.OddsAPIKey == "" {
			cfg.OddsAPIKey = os.Getenv("THE_ODDS_API_KEY")
		}
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 5 * time.Second
	}
	if cfg.HouseMargin <= 0 {
		cfg.HouseMargin = 0.05 // 5% default vig
	}
	if cfg.NatsURL == "" {
		cfg.NatsURL = os.Getenv("NATS_URL")
		if cfg.NatsURL == "" {
			cfg.NatsURL = "nats://localhost:4222"
		}
	}

	w := &LiveOddsWorker{
		config:     cfg,
		cache:      cache,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		activeData: make(map[int][]LeagueGroup),
		stopChan:   make(chan struct{}),
	}

	w.initNATS()
	return w
}

func (w *LiveOddsWorker) initNATS() {
	nc, err := nats.Connect(w.config.NatsURL, nats.Timeout(2*time.Second))
	if err != nil {
		log.Printf("[OddsWorker] NATS not available at %s (running in resilient decoupled mode): %v", w.config.NatsURL, err)
		return
	}
	w.natsConn = nc

	js, err := nc.JetStream()
	if err != nil {
		log.Printf("[OddsWorker] JetStream context init failed: %v", err)
		return
	}
	w.jetStream = js

	// Create or ensure ODDS stream
	_, _ = js.AddStream(&nats.StreamConfig{
		Name:     "ODDS",
		Subjects: []string{"sports.odds.updated", "odds.updates"},
		MaxAge:   10 * time.Minute,
	})
	log.Printf("[OddsWorker] NATS JetStream connected successfully to %s", w.config.NatsURL)
}

// Start begins background ingestion and simulation every 5 seconds
func (w *LiveOddsWorker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()

	log.Printf("[OddsWorker] Starting Live Odds Ingestion Worker (interval: %v, vig: %.1f%%, API Key configured: %t)...",
		w.config.PollInterval, w.config.HouseMargin*100, w.config.OddsAPIKey != "")

	// Run first ingestion tick immediately
	w.tick(ctx)

	go func() {
		ticker := time.NewTicker(w.config.PollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				w.Stop()
				return
			case <-w.stopChan:
				return
			case <-ticker.C:
				w.tick(ctx)
			}
		}
	}()
}

// Stop stops the background ingestion loop
func (w *LiveOddsWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	w.running = false
	close(w.stopChan)
	if w.natsConn != nil {
		_ = w.natsConn.Drain()
	}
	log.Printf("[OddsWorker] Live Odds Ingestion Worker stopped.")
}

func (w *LiveOddsWorker) tick(ctx context.Context) {
	// 1. Fetch from The Odds API if key is present, otherwise generate realistic multi-league fixtures.
	//    realFetchFromTheOddsAPI parses the full JSON response (replaces the former stub that discarded it).
	var data map[int][]LeagueGroup
	if w.config.OddsAPIKey != "" {
		var err error
		data, err = w.realFetchFromTheOddsAPI(ctx)
		if err != nil {
			log.Printf("[OddsWorker] The Odds API error: %v — falling back to multi-league generator", err)
			data = w.generateOrDriftMultiLeagueData()
		}
	} else {
		data = w.generateOrDriftMultiLeagueData()
	}

	w.mu.Lock()
	w.activeData = data
	w.mu.Unlock()

	// 2. Persist normalized data to Redis 7 (or in-memory cache)
	w.persistToRedis(ctx, data)

	// 3. Publish updates to NATS JetStream
	w.publishToNATS(data)
}

// ApplyHouseMargin applies configurable vig (e.g. 5%) to 3-way markets (1X2)
func (w *LiveOddsWorker) applyHouseMargin3Way(pHome, pDraw, pAway float64) (float64, float64, float64) {
	total := pHome + pDraw + pAway
	if total <= 0 {
		return 2.10, 3.40, 3.25
	}
	// Fair normalized probabilities
	fHome := pHome / total
	fDraw := pDraw / total
	fAway := pAway / total

	// Apply margin evenly: sum of (1 / odd) = 1 + margin
	vigFactor := 1.0 + w.config.HouseMargin
	oddHome := math.Round((1.0/(fHome*vigFactor))*100) / 100
	oddDraw := math.Round((1.0/(fDraw*vigFactor))*100) / 100
	oddAway := math.Round((1.0/(fAway*vigFactor))*100) / 100

	return math.Max(1.05, oddHome), math.Max(1.05, oddDraw), math.Max(1.05, oddAway)
}

// ApplyHouseMargin2Way applies configurable vig to 2-way markets (Over/Under or Moneyline)
func (w *LiveOddsWorker) applyHouseMargin2Way(p1, p2 float64) (float64, float64) {
	total := p1 + p2
	if total <= 0 {
		return 1.85, 1.95
	}
	f1 := p1 / total
	f2 := p2 / total

	vigFactor := 1.0 + w.config.HouseMargin
	odd1 := math.Round((1.0/(f1*vigFactor))*100) / 100
	odd2 := math.Round((1.0/(f2*vigFactor))*100) / 100

	return math.Max(1.05, odd1), math.Max(1.05, odd2)
}

// generateOrDriftMultiLeagueData provides realistic multi-league live sports data
// covering EPL, UEFA Champions League, La Liga, NBA, and ATP Tennis with real-time micro-drifts
func (w *LiveOddsWorker) generateOrDriftMultiLeagueData() map[int][]LeagueGroup {
	w.mu.RLock()
	existing := w.activeData
	w.mu.RUnlock()

	now := time.Now()
	nowUnix := now.Unix()

	// If we already have fixtures, apply realistic micro-volatility drift and minute advance
	if len(existing) > 0 {
		updated := make(map[int][]LeagueGroup)
		for sportID, leagues := range existing {
			var newLeagues []LeagueGroup
			for _, lg := range leagues {
				var newEvents []MatchEvent
				for _, ev := range lg.Events {
					// Advance live clock
					if ev.TimeStatus == 1 && ev.Minute < 90 {
						ev.Minute++
					}

					// Slightly drift odds randomly (e.g. 40% probability of ±0.01 to ±0.03 shift)
					newOdds := make(map[string]MarketOdds)
					for mKey, mVal := range ev.Odds {
						driftVal := 0.0
						upTag := ""
						if rand.Float64() < 0.40 {
							driftSteps := (rand.Float64() - 0.5) * 0.06 // -0.03 to +0.03
							driftVal = math.Round(driftSteps*100) / 100
							if driftVal > 0 {
								upTag = "1" // Drift UP (green ▲)
							} else if driftVal < 0 {
								upTag = "2" // Drift DOWN (red ▼)
							}
						}

						if mVal.HomeOD != "" {
							val, _ := strconv.ParseFloat(mVal.HomeOD, 64)
							if val > 0 && driftVal != 0 {
								val = math.Max(1.10, math.Round((val+driftVal)*100)/100)
								mVal.HomeOD = fmt.Sprintf("%.2f", val)
								mVal.Update1 = upTag
							}
						}
						if mVal.AwayOD != "" {
							val, _ := strconv.ParseFloat(mVal.AwayOD, 64)
							if val > 0 && driftVal != 0 {
								val = math.Max(1.10, math.Round((val-driftVal)*100)/100)
								mVal.AwayOD = fmt.Sprintf("%.2f", val)
								mVal.Update2 = upTag
							}
						}
						newOdds[mKey] = mVal
					}
					ev.Odds = newOdds
					newEvents = append(newEvents, ev)
				}
				lg.Events = newEvents
				newLeagues = append(newLeagues, lg)
			}
			updated[sportID] = newLeagues
		}
		return updated
	}

	// Initial realistic state across EPL, Champions League, La Liga, NBA, and ATP Tennis
	result := make(map[int][]LeagueGroup)

	// =========================================================================
	// 1. SOCCER (SportId: 1)
	// =========================================================================
	// EPL (LeagueId: 1)
	h1, d1, a1 := w.applyHouseMargin3Way(0.45, 0.28, 0.27)
	o1, u1 := w.applyHouseMargin2Way(0.52, 0.48)
	b1, b2 := w.applyHouseMargin2Way(0.55, 0.45)

	h2, d2, a2 := w.applyHouseMargin3Way(0.50, 0.26, 0.24)
	o2, u2 := w.applyHouseMargin2Way(0.56, 0.44)

	eplLeagues := LeagueGroup{
		LeagueID:   1,
		LeagueName: "English Premier League",
		League:     LeagueInfo{ID: 1, Name: "English Premier League", CC: "gb"},
		Events: []MatchEvent{
			{
				ID:         101,
				Home:       TeamInfo{ID: 11, Name: "Arsenal", CC: "gb"},
				Away:       TeamInfo{ID: 12, Name: "Chelsea", CC: "gb"},
				League:     LeagueInfo{ID: 1, Name: "English Premier League", CC: "gb"},
				SportID:    1,
				SS:         "2-1",
				Time:       nowUnix - 3600,
				TimeStatus: 1,
				Minute:     68,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: fmt.Sprintf("%.2f", h1), DrawOD: fmt.Sprintf("%.2f", d1), AwayOD: fmt.Sprintf("%.2f", a1)},
					"1_2": {HomeOD: fmt.Sprintf("%.2f", o1), AwayOD: fmt.Sprintf("%.2f", u1), OverOD: fmt.Sprintf("%.2f", o1), UnderOD: fmt.Sprintf("%.2f", u1), Handicap: "2.5"},
					"1_3": {HomeOD: fmt.Sprintf("%.2f", b1), AwayOD: fmt.Sprintf("%.2f", b2), OverOD: fmt.Sprintf("%.2f", b1), UnderOD: fmt.Sprintf("%.2f", b2), Handicap: "GG/NG"},
					"1_4": {HomeOD: "1.30", DrawOD: "1.25", AwayOD: "1.65"},
				},
				IsEVPositive: true,
				EVPick: map[string]any{
					"event_id":       "101",
					"badge_label":    "+EV Pick - 8.2% Edge",
					"best_bet_type":  "Arsenal Moneyline",
					"best_bet_edge":  0.0825,
					"model_prob":     0.54,
					"bookmaker_odds": h1,
				},
			},
			{
				ID:         102,
				Home:       TeamInfo{ID: 13, Name: "Manchester City", CC: "gb"},
				Away:       TeamInfo{ID: 14, Name: "Liverpool", CC: "gb"},
				League:     LeagueInfo{ID: 1, Name: "English Premier League", CC: "gb"},
				SportID:    1,
				SS:         "1-1",
				Time:       nowUnix - 1800,
				TimeStatus: 1,
				Minute:     42,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: fmt.Sprintf("%.2f", h2), DrawOD: fmt.Sprintf("%.2f", d2), AwayOD: fmt.Sprintf("%.2f", a2)},
					"1_2": {HomeOD: fmt.Sprintf("%.2f", o2), AwayOD: fmt.Sprintf("%.2f", u2), OverOD: fmt.Sprintf("%.2f", o2), UnderOD: fmt.Sprintf("%.2f", u2), Handicap: "2.5"},
					"1_3": {HomeOD: "1.65", AwayOD: "2.20", OverOD: "1.65", UnderOD: "2.20", Handicap: "GG/NG"},
				},
			},
			{
				ID:         103,
				Home:       TeamInfo{ID: 17, Name: "Tottenham Hotspur", CC: "gb"},
				Away:       TeamInfo{ID: 18, Name: "Manchester United", CC: "gb"},
				League:     LeagueInfo{ID: 1, Name: "English Premier League", CC: "gb"},
				SportID:    1,
				SS:         "0-0",
				Time:       nowUnix + 7200,
				TimeStatus: 0,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "2.25", DrawOD: "3.50", AwayOD: "3.00"},
					"1_2": {HomeOD: "1.75", AwayOD: "2.05", OverOD: "1.75", UnderOD: "2.05", Handicap: "2.5"},
					"1_3": {HomeOD: "1.60", AwayOD: "2.30", OverOD: "1.60", UnderOD: "2.30", Handicap: "GG/NG"},
				},
			},
		},
	}

	// UEFA Champions League (LeagueId: 2)
	uclHome, uclDraw, uclAway := w.applyHouseMargin3Way(0.42, 0.27, 0.31)
	uclLeagues := LeagueGroup{
		LeagueID:   2,
		LeagueName: "UEFA Champions League",
		League:     LeagueInfo{ID: 2, Name: "UEFA Champions League", CC: "eu"},
		Events: []MatchEvent{
			{
				ID:         201,
				Home:       TeamInfo{ID: 21, Name: "Real Madrid", CC: "es"},
				Away:       TeamInfo{ID: 22, Name: "Bayern Munich", CC: "de"},
				League:     LeagueInfo{ID: 2, Name: "UEFA Champions League", CC: "eu"},
				SportID:    1,
				SS:         "2-2",
				Time:       nowUnix - 4500,
				TimeStatus: 1,
				Minute:     75,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: fmt.Sprintf("%.2f", uclHome), DrawOD: fmt.Sprintf("%.2f", uclDraw), AwayOD: fmt.Sprintf("%.2f", uclAway)},
					"1_2": {HomeOD: "1.80", AwayOD: "2.00", OverOD: "1.80", UnderOD: "2.00", Handicap: "2.5"},
					"1_3": {HomeOD: "1.55", AwayOD: "2.40", OverOD: "1.55", UnderOD: "2.40", Handicap: "GG/NG"},
				},
				IsEVPositive: true,
				EVPick: map[string]any{
					"event_id":       "201",
					"badge_label":    "+EV Pick - 6.5% Edge",
					"best_bet_type":  "Over 2.5 Goals",
					"best_bet_edge":  0.065,
					"model_prob":     0.58,
					"bookmaker_odds": 1.80,
				},
			},
			{
				ID:         202,
				Home:       TeamInfo{ID: 23, Name: "Paris Saint-Germain", CC: "fr"},
				Away:       TeamInfo{ID: 24, Name: "Inter Milan", CC: "it"},
				League:     LeagueInfo{ID: 2, Name: "UEFA Champions League", CC: "eu"},
				SportID:    1,
				SS:         "0-0",
				Time:       nowUnix + 10800,
				TimeStatus: 0,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "2.05", DrawOD: "3.60", AwayOD: "3.40"},
					"1_2": {HomeOD: "1.70", AwayOD: "2.10", OverOD: "1.70", UnderOD: "2.10", Handicap: "2.5"},
				},
			},
		},
	}

	// La Liga (LeagueId: 3)
	laLigaLeagues := LeagueGroup{
		LeagueID:   3,
		LeagueName: "Spanish La Liga",
		League:     LeagueInfo{ID: 3, Name: "Spanish La Liga", CC: "es"},
		Events: []MatchEvent{
			{
				ID:         301,
				Home:       TeamInfo{ID: 31, Name: "Atletico Madrid", CC: "es"},
				Away:       TeamInfo{ID: 32, Name: "Sevilla", CC: "es"},
				League:     LeagueInfo{ID: 3, Name: "Spanish La Liga", CC: "es"},
				SportID:    1,
				SS:         "1-0",
				Time:       nowUnix - 2000,
				TimeStatus: 1,
				Minute:     33,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "1.75", DrawOD: "3.50", AwayOD: "4.80"},
					"1_2": {HomeOD: "2.05", AwayOD: "1.75", OverOD: "2.05", UnderOD: "1.75", Handicap: "2.5"},
					"1_3": {HomeOD: "1.90", AwayOD: "1.90", OverOD: "1.90", UnderOD: "1.90", Handicap: "GG/NG"},
				},
			},
			{
				ID:         302,
				Home:       TeamInfo{ID: 33, Name: "Athletic Bilbao", CC: "es"},
				Away:       TeamInfo{ID: 34, Name: "Real Sociedad", CC: "es"},
				League:     LeagueInfo{ID: 3, Name: "Spanish La Liga", CC: "es"},
				SportID:    1,
				SS:         "0-0",
				Time:       nowUnix + 14400,
				TimeStatus: 0,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "2.20", DrawOD: "3.20", AwayOD: "3.40"},
					"1_2": {HomeOD: "2.20", AwayOD: "1.65", OverOD: "2.20", UnderOD: "1.65", Handicap: "2.5"},
				},
			},
		},
	}
	result[1] = []LeagueGroup{eplLeagues, uclLeagues, laLigaLeagues}

	// =========================================================================
	// 2. BASKETBALL (SportId: 2) — NBA
	// =========================================================================
	nba1, nba2 := w.applyHouseMargin2Way(0.45, 0.55)
	nbaLeagues := LeagueGroup{
		LeagueID:   4,
		LeagueName: "NBA",
		League:     LeagueInfo{ID: 4, Name: "NBA", CC: "us"},
		Events: []MatchEvent{
			{
				ID:         401,
				Home:       TeamInfo{ID: 41, Name: "Los Angeles Lakers", CC: "us"},
				Away:       TeamInfo{ID: 42, Name: "Boston Celtics", CC: "us"},
				League:     LeagueInfo{ID: 4, Name: "NBA", CC: "us"},
				SportID:    2,
				SS:         "88-92",
				Time:       nowUnix - 3200,
				TimeStatus: 1,
				Minute:     38,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: fmt.Sprintf("%.2f", nba1), AwayOD: fmt.Sprintf("%.2f", nba2)},
					"1_2": {HomeOD: "1.90", AwayOD: "1.90", OverOD: "1.90", UnderOD: "1.90", Handicap: "224.5"},
				},
				IsEVPositive: true,
				EVPick: map[string]any{
					"event_id":       "401",
					"badge_label":    "+EV Pick - 8.2% Edge",
					"best_bet_type":  "Boston Celtics Moneyline",
					"best_bet_edge":  0.0823,
					"model_prob":     0.555,
					"bookmaker_odds": nba2,
				},
			},
			{
				ID:         402,
				Home:       TeamInfo{ID: 43, Name: "Denver Nuggets", CC: "us"},
				Away:       TeamInfo{ID: 44, Name: "Golden State Warriors", CC: "us"},
				League:     LeagueInfo{ID: 4, Name: "NBA", CC: "us"},
				SportID:    2,
				SS:         "56-54",
				Time:       nowUnix - 1500,
				TimeStatus: 1,
				Minute:     22,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "1.76", AwayOD: "2.30"},
					"1_2": {HomeOD: "1.85", AwayOD: "1.95", OverOD: "1.85", UnderOD: "1.95", Handicap: "228.5"},
				},
				IsEVPositive: true,
				EVPick: map[string]any{
					"event_id":       "402",
					"badge_label":    "+EV Pick - 9.1% Edge",
					"best_bet_type":  "Denver Nuggets Moneyline",
					"best_bet_edge":  0.0912,
					"model_prob":     0.620,
					"bookmaker_odds": 1.76,
				},
			},
			{
				ID:         403,
				Home:       TeamInfo{ID: 45, Name: "Milwaukee Bucks", CC: "us"},
				Away:       TeamInfo{ID: 46, Name: "Phoenix Suns", CC: "us"},
				League:     LeagueInfo{ID: 4, Name: "NBA", CC: "us"},
				SportID:    2,
				SS:         "0-0",
				Time:       nowUnix + 18000,
				TimeStatus: 0,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "1.82", AwayOD: "2.05"},
					"1_2": {HomeOD: "1.90", AwayOD: "1.90", OverOD: "1.90", UnderOD: "1.90", Handicap: "221.5"},
				},
			},
		},
	}
	result[2] = []LeagueGroup{nbaLeagues}

	// =========================================================================
	// 3. TENNIS (SportId: 3) — ATP Tour
	// =========================================================================
	atp1, atp2 := w.applyHouseMargin2Way(0.53, 0.47)
	tennisLeagues := LeagueGroup{
		LeagueID:   5,
		LeagueName: "ATP Tour",
		League:     LeagueInfo{ID: 5, Name: "ATP Tour", CC: "atp"},
		Events: []MatchEvent{
			{
				ID:         501,
				Home:       TeamInfo{ID: 51, Name: "Carlos Alcaraz", CC: "es"},
				Away:       TeamInfo{ID: 52, Name: "Jannik Sinner", CC: "it"},
				League:     LeagueInfo{ID: 5, Name: "ATP Tour", CC: "atp"},
				SportID:    3,
				SS:         "6-4, 3-6, 4-3",
				Time:       nowUnix - 5000,
				TimeStatus: 1,
				Minute:     115,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: fmt.Sprintf("%.2f", atp1), AwayOD: fmt.Sprintf("%.2f", atp2)},
					"1_2": {HomeOD: "1.85", AwayOD: "1.95", OverOD: "1.85", UnderOD: "1.95", Handicap: "23.5"},
				},
			},
			{
				ID:         502,
				Home:       TeamInfo{ID: 53, Name: "Novak Djokovic", CC: "rs"},
				Away:       TeamInfo{ID: 54, Name: "Daniil Medvedev", CC: "ru"},
				League:     LeagueInfo{ID: 5, Name: "ATP Tour", CC: "atp"},
				SportID:    3,
				SS:         "0-0",
				Time:       nowUnix + 21600,
				TimeStatus: 0,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: "1.65", AwayOD: "2.25"},
					"1_2": {HomeOD: "1.90", AwayOD: "1.90", OverOD: "1.90", UnderOD: "1.90", Handicap: "22.5"},
				},
			},
		},
	}
	result[3] = []LeagueGroup{tennisLeagues}

	// =========================================================================
	// 4. AMERICAN FOOTBALL (SportId: 12) — NFL
	// =========================================================================
	nfl1, nfl2 := w.applyHouseMargin2Way(0.48, 0.52)
	nflLeagues := LeagueGroup{
		LeagueID:   6,
		LeagueName: "NFL",
		League:     LeagueInfo{ID: 6, Name: "NFL", CC: "us"},
		Events: []MatchEvent{
			{
				ID:         601,
				Home:       TeamInfo{ID: 61, Name: "Baltimore Ravens", CC: "us"},
				Away:       TeamInfo{ID: 62, Name: "Kansas City Chiefs", CC: "us"},
				League:     LeagueInfo{ID: 6, Name: "NFL", CC: "us"},
				SportID:    12,
				SS:         "17-21",
				Time:       nowUnix - 4000,
				TimeStatus: 1,
				Minute:     45,
				Odds: map[string]MarketOdds{
					"1_1": {HomeOD: fmt.Sprintf("%.2f", nfl1), AwayOD: fmt.Sprintf("%.2f", nfl2)},
					"1_2": {HomeOD: "1.90", AwayOD: "1.90", OverOD: "1.90", UnderOD: "1.90", Handicap: "47.5"},
				},
				IsEVPositive: true,
				EVPick: map[string]any{
					"event_id":       "601",
					"badge_label":    "+EV Pick - 8.1% Edge",
					"best_bet_type":  "Kansas City Chiefs Moneyline",
					"best_bet_edge":  0.0815,
					"model_prob":     0.515,
					"bookmaker_odds": nfl2,
				},
			},
		},
	}
	result[12] = []LeagueGroup{nflLeagues}

	return result
}

// fetchFromTheOddsAPI is kept for backward-compatibility references only.
// The real implementation is in odds_api_parser.go → realFetchFromTheOddsAPI.
// This stub is no longer called by tick(); it is preserved so any external
// caller that imports the symbol does not break.
func (w *LiveOddsWorker) fetchFromTheOddsAPI(ctx context.Context) (map[int][]LeagueGroup, error) {
	return w.realFetchFromTheOddsAPI(ctx)
}

// persistToRedis saves sports lists, match arrays, and live events to Redis 7
func (w *LiveOddsWorker) persistToRedis(ctx context.Context, data map[int][]LeagueGroup) {
	if w.cache == nil {
		return
	}

	ttl := 15 * time.Minute

	// 1. Calculate and save sports categories with dynamic counts
	sportsList := []SportCategory{
		{ID: "sp_1", SportID: 1, SportName: "Soccer", Color: "#00E676", Count: countEvents(data[1]), Icon: "soccer", Live: true, Upcoming: true},
		{ID: "sp_2", SportID: 2, SportName: "Basketball", Color: "#FFB300", Count: countEvents(data[2]), Icon: "basketball", Live: true, Upcoming: true},
		{ID: "sp_3", SportID: 3, SportName: "Tennis", Color: "#22C55E", Count: countEvents(data[3]), Icon: "tennis", Live: true, Upcoming: true},
		{ID: "sp_12", SportID: 12, SportName: "American Football", Color: "#EF4444", Count: countEvents(data[12]), Icon: "football", Live: true, Upcoming: true},
	}
	_ = w.cache.Set(ctx, "sports:lists", sportsList, ttl)

	// 2. Save matches for each sport
	var allLeagues []LeagueGroup
	var liveMatches []map[string]any
	var evPredictions []map[string]any

	for sportID, leagues := range data {
		key := fmt.Sprintf("sports:matches:%d", sportID)
		_ = w.cache.Set(ctx, key, leagues, ttl)
		allLeagues = append(allLeagues, leagues...)

		for _, lg := range leagues {
			for _, ev := range lg.Events {
				// Build the event ID string we store everywhere.
				// Real events use the Odds API UUID string stored in EVPick;
				// generated fixtures use the integer ID.
				eventIDStr := ""
				if ev.EVPick != nil {
					if apiID, ok := ev.EVPick["odds_api_event_id"].(string); ok && apiID != "" {
						eventIDStr = apiID
					}
				}
				if eventIDStr == "" {
					eventIDStr = strconv.Itoa(ev.ID)
				}

				if ev.TimeStatus == 1 {
					liveMatches = append(liveMatches, map[string]any{
						"id":     ev.ID,
						"home":   map[string]any{"name": ev.Home.Name},
						"away":   map[string]any{"name": ev.Away.Name},
						"ss":     ev.SS,
						"time":   ev.Time,
						"minute": ev.Minute,
						"odds":   ev.Odds,
					})
					// Write live:event:<id> = "1" so placeBetHandler can detect
					// in-play bets and route them through the anti-courtsiding queue.
					_ = w.cache.SetString(ctx, "live:event:"+eventIDStr, "1", ttl)
				} else {
					// Remove stale live flag when an event is no longer in-play.
					_ = w.cache.SetString(ctx, "live:event:"+eventIDStr, "0", ttl)
				}

				if ev.IsEVPositive && ev.EVPick != nil {
					evPredictions = append(evPredictions, ev.EVPick)
				}
			}
		}
	}

	// 3. Save all matches together
	_ = w.cache.Set(ctx, "sports:matches:all", allLeagues, ttl)

	// 4. Save live matches for ticker / dashboard
	_ = w.cache.Set(ctx, "sports:events:live", liveMatches, ttl)

	// 5. Save +EV predictions if found
	if len(evPredictions) > 0 {
		_ = w.cache.Set(ctx, "predictions:ev", map[string]any{"predictions": evPredictions}, ttl)
	}
}

// publishToNATS publishes odds update payloads to JetStream (and invokes in-process callback when NATS is offline)
func (w *LiveOddsWorker) publishToNATS(data map[int][]LeagueGroup) {
	w.mu.RLock()
	cb := w.onUpdate
	w.mu.RUnlock()

	if w.natsConn == nil && cb == nil {
		return
	}

	for sportID, leagues := range data {
		for _, lg := range leagues {
			for _, ev := range lg.Events {
				oddsBytes, _ := json.Marshal(ev.Odds)
				eventPayload := OddsUpdateEvent{
					EventType: "ODDS_UPDATED",
					Timestamp: time.Now().Unix(),
					SportID:   sportID,
					EventID:   ev.ID,
					HomeTeam:  ev.Home.Name,
					AwayTeam:  ev.Away.Name,
					Odds:      oddsBytes,
					SS:        ev.SS,
				}
				if w.natsConn == nil {
					if cb != nil {
						cb(eventPayload)
					}
					continue
				}
				bytes, err := json.Marshal(eventPayload)
				if err != nil {
					continue
				}

				if w.jetStream != nil {
					_, _ = w.jetStream.Publish("sports.odds.updated", bytes)
				} else {
					_ = w.natsConn.Publish("sports.odds.updated", bytes)
				}
			}
		}
	}
}

func countEvents(leagues []LeagueGroup) int {
	total := 0
	for _, lg := range leagues {
		total += len(lg.Events)
	}
	return total
}

// GetMatches returns live matches directly for a sportID from in-memory state or cache
func (w *LiveOddsWorker) GetMatches(sportID int) []LeagueGroup {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if sportID <= 0 {
		var all []LeagueGroup
		for _, lgs := range w.activeData {
			all = append(all, lgs...)
		}
		return all
	}

	return w.activeData[sportID]
}

// GetSportsLists returns current sport categories with dynamic counts
func (w *LiveOddsWorker) GetSportsLists() []SportCategory {
	w.mu.RLock()
	defer w.mu.RUnlock()

	return []SportCategory{
		{ID: "sp_1", SportID: 1, SportName: "Soccer", Color: "#00E676", Count: countEvents(w.activeData[1]), Icon: "soccer", Live: true, Upcoming: true},
		{ID: "sp_2", SportID: 2, SportName: "Basketball", Color: "#FFB300", Count: countEvents(w.activeData[2]), Icon: "basketball", Live: true, Upcoming: true},
		{ID: "sp_3", SportID: 3, SportName: "Tennis", Color: "#22C55E", Count: countEvents(w.activeData[3]), Icon: "tennis", Live: true, Upcoming: true},
		{ID: "sp_12", SportID: 12, SportName: "American Football", Color: "#EF4444", Count: countEvents(w.activeData[12]), Icon: "football", Live: true, Upcoming: true},
	}
}

// GetLiveEvents returns current in-play matches
func (w *LiveOddsWorker) GetLiveEvents() []map[string]any {
	w.mu.RLock()
	defer w.mu.RUnlock()

	var live []map[string]any
	for _, leagues := range w.activeData {
		for _, lg := range leagues {
			for _, ev := range lg.Events {
				if ev.TimeStatus == 1 {
					live = append(live, map[string]any{
						"id":     ev.ID,
						"home":   map[string]any{"name": ev.Home.Name},
						"away":   map[string]any{"name": ev.Away.Name},
						"ss":     ev.SS,
						"time":   ev.Time,
						"minute": ev.Minute,
						"odds":   ev.Odds,
					})
				}
			}
		}
	}
	return live
}

// GetEVPredictions returns active +EV value picks
func (w *LiveOddsWorker) GetEVPredictions() []map[string]any {
	w.mu.RLock()
	defer w.mu.RUnlock()

	var preds []map[string]any
	for _, leagues := range w.activeData {
		for _, lg := range leagues {
			for _, ev := range lg.Events {
				if ev.IsEVPositive && ev.EVPick != nil {
					preds = append(preds, ev.EVPick)
				}
			}
		}
	}
	return preds
}
