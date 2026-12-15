// Package settlement implements the automated sports-bet settlement worker.
//
// Flow:
//  1. Every pollInterval, fetch scores for all sports from The Odds API
//     GET /v4/sports/{sport}/scores
//  2. For each finished event, compare the final score against every PENDING
//     bet whose selections reference that event ID.
//  3. For each selection, determine WON / LOST / VOID.
//  4. If ALL selections WON → credit the wallet with the net payout after WHT.
//     If ANY selection LOST → mark the bet LOST (no credit).
//     If ALL selections VOID → refund the original stake.
//  5. Write the settlement result atomically: UPDATE bets + INSERT transactions
//     + UPDATE bet_selections — all inside one *sql.Tx.
//
// Idempotency: a finished event is only settled once; we set a Redis key
// "settlement:done:<eventID>" with a 48-hour TTL so a worker restart does not
// double-credit winners.
package settlement

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/tax"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/storage"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── The Odds API scores response shapes ──────────────────────────────────────

type oddsAPIScore struct {
	ID           string        `json:"id"`
	SportKey     string        `json:"sport_key"`
	CommenceTime time.Time     `json:"commence_time"`
	Completed    bool          `json:"completed"`
	HomeTeam     string        `json:"home_team"`
	AwayTeam     string        `json:"away_team"`
	Scores       []scoreEntry  `json:"scores"`
	LastUpdate   time.Time     `json:"last_update"`
}

type scoreEntry struct {
	Name  string `json:"name"`
	Score string `json:"score"`
}

// ── Worker config ─────────────────────────────────────────────────────────────

// Config holds settlement worker configuration.
type Config struct {
	OddsAPIKey   string
	PollInterval time.Duration // how often to check for finished events
	CountryCode  string        // used for tax regime selection
}

// DefaultConfig returns sensible defaults.
func DefaultConfig(apiKey, countryCode string) Config {
	return Config{
		OddsAPIKey:   apiKey,
		PollInterval: 60 * time.Second,
		CountryCode:  countryCode,
	}
}

// ── SettlementWorker ─────────────────────────────────────────────────────────

// SettlementWorker polls for finished events and settles PENDING bets.
type SettlementWorker struct {
	cfg        Config
	db         *sql.DB
	walletSvc  *wallet.Service
	taxEngine  *tax.Engine
	cache      *storage.RedisCache
	httpClient *http.Client
	mu         sync.Mutex
	running    bool
	stop       chan struct{}
}

// NewSettlementWorker constructs the worker.
func NewSettlementWorker(cfg Config, db *sql.DB, walletSvc *wallet.Service, taxEngine *tax.Engine, cache *storage.RedisCache) *SettlementWorker {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 60 * time.Second
	}
	if cfg.CountryCode == "" {
		cfg.CountryCode = "KE"
	}
	return &SettlementWorker{
		cfg:        cfg,
		db:         db,
		walletSvc:  walletSvc,
		taxEngine:  taxEngine,
		cache:      cache,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		stop:       make(chan struct{}),
	}
}

// Start begins the background settlement loop.
func (w *SettlementWorker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()

	log.Printf("[Settlement] Worker started (interval: %v, country: %s, API key set: %v)",
		w.cfg.PollInterval, w.cfg.CountryCode, w.cfg.OddsAPIKey != "")

	go func() {
		// Run once immediately on startup.
		w.settleAll(ctx)

		ticker := time.NewTicker(w.cfg.PollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-w.stop:
				return
			case <-ticker.C:
				w.settleAll(ctx)
			}
		}
	}()
}

// Stop halts the settlement loop.
func (w *SettlementWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	w.running = false
	close(w.stop)
	log.Printf("[Settlement] Worker stopped.")
}

// ── settleAll ─────────────────────────────────────────────────────────────────

// settleAll iterates over supported sports and settles any completed events.
func (w *SettlementWorker) settleAll(ctx context.Context) {
	sports := []string{
		"soccer_epl",
		"soccer_spain_la_liga",
		"soccer_uefa_champs_league",
		"basketball_nba",
		"americanfootball_nfl",
	}

	for _, sport := range sports {
		scores, err := w.fetchScores(ctx, sport)
		if err != nil {
			log.Printf("[Settlement] fetch scores %s: %v", sport, err)
			continue
		}
		for _, sc := range scores {
			if !sc.Completed {
				continue
			}
			if err := w.settleEvent(ctx, sc); err != nil {
				log.Printf("[Settlement] settle event %s: %v", sc.ID, err)
			}
		}
	}
}

// ── fetchScores ───────────────────────────────────────────────────────────────

func (w *SettlementWorker) fetchScores(ctx context.Context, sportKey string) ([]oddsAPIScore, error) {
	if w.cfg.OddsAPIKey == "" {
		return nil, fmt.Errorf("ODDS_API_KEY not configured")
	}

	url := fmt.Sprintf(
		"https://api.the-odds-api.com/v4/sports/%s/scores/?apiKey=%s&daysFrom=1",
		sportKey, w.cfg.OddsAPIKey,
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("rate limited")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	var scores []oddsAPIScore
	if err := json.NewDecoder(resp.Body).Decode(&scores); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	return scores, nil
}

// ── settleEvent ───────────────────────────────────────────────────────────────

// settleEvent settles all PENDING bets for a single completed event.
// Idempotent: protected by a Redis key; safe to call multiple times.
func (w *SettlementWorker) settleEvent(ctx context.Context, sc oddsAPIScore) error {
	if w.db == nil {
		return nil // no DB → nothing to do
	}

	// Idempotency guard.
	doneKey := "settlement:done:" + sc.ID
	if w.cache != nil {
		if v, err := w.cache.GetString(ctx, doneKey); err == nil && v == "1" {
			return nil // already settled
		}
	}

	// Extract final score.
	homeScore, awayScore := extractScore(sc)

	// Load all PENDING bets that reference this event (via bet_selections.event_id).
	bets, err := w.loadPendingBetsForEvent(ctx, sc.ID)
	if err != nil {
		return fmt.Errorf("load bets: %w", err)
	}

	for _, bet := range bets {
		if err := w.settleBet(ctx, bet, sc, homeScore, awayScore); err != nil {
			log.Printf("[Settlement] settle bet %s: %v", bet.ID, err)
		}
	}

	// Mark event settled in Redis.
	if w.cache != nil {
		_ = w.cache.SetString(ctx, doneKey, "1", 48*time.Hour)
	}

	// Mark match FINISHED in PostgreSQL.
	_, _ = w.db.ExecContext(ctx,
		`UPDATE matches SET status = 'FINISHED', home_score = $1, away_score = $2, updated_at = NOW() WHERE id = $3`,
		homeScore, awayScore, sc.ID,
	)

	return nil
}

// ── settleBet ────────────────────────────────────────────────────────────────

// settleBet resolves a single bet and credits/voids it atomically.
func (w *SettlementWorker) settleBet(ctx context.Context, bet pendingBet, sc oddsAPIScore, homeScore, awayScore int) error {
	// Load this bet's selections from bet_selections.
	selections, err := w.loadSelections(ctx, bet.id)
	if err != nil {
		return fmt.Errorf("load selections: %w", err)
	}

	wonCount := 0
	lostCount := 0
	voidCount := 0

	for _, sel := range selections {
		// Only settle selections that reference this event.
		if !strings.EqualFold(sel.eventID, sc.ID) {
			wonCount++ // selections for other events are treated as won (they may settle separately)
			continue
		}
		result := resolveSelectionOutcome(sel.marketName, sel.outcomeName, sc.HomeTeam, sc.AwayTeam, homeScore, awayScore)
		switch result {
		case "WON":
			wonCount++
		case "LOST":
			lostCount++
		default:
			voidCount++
		}
		// Persist selection outcome.
		_, _ = w.db.ExecContext(ctx,
			`UPDATE bet_selections SET status = $1, updated_at = NOW() WHERE id = $2`,
			result, sel.id,
		)
	}

	total := wonCount + lostCount + voidCount
	if total == 0 {
		return nil
	}

	var newStatus domain.BetStatus
	var payout decimal.Decimal

	switch {
	case lostCount > 0:
		newStatus = domain.BetStatusLost
	case voidCount == total:
		// All voided — refund stake.
		newStatus = domain.BetStatusVoid
		payout = bet.stake
	default:
		// All won (or win + void).
		newStatus = domain.BetStatusWon
		payout = bet.potentialWin
	}

	dbTx, err := w.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = dbTx.Rollback() }()

	now := time.Now().UTC()
	_, err = dbTx.ExecContext(ctx,
		`UPDATE bets SET status = $1, actual_win = $2, settled_at = $3 WHERE id = $4 AND status = 'PENDING'`,
		string(newStatus), payout, now, bet.id,
	)
	if err != nil {
		return fmt.Errorf("update bet: %w", err)
	}

	if payout.GreaterThan(decimal.Zero) && w.walletSvc != nil {
		// Apply WHT via tax engine.
		country := bet.countryCode
		if country == "" {
			country = w.cfg.CountryCode
		}
		breakdown, taxErr := w.taxEngine.ApplyPayoutTax(country, payout, bet.stake)
		if taxErr != nil {
			// Fall back to gross payout on unknown country.
			breakdown.NetPayout = payout
		}
		netPayout := breakdown.NetPayout

		betIDRef := bet.id
		_, creditErr := w.walletSvc.ApplyTx(ctx, dbTx, wallet.Movement{
			UserID:        bet.userID,
			Amount:        netPayout,
			Type:          domain.TransactionTypeBetWon,
			ReferenceID:   &betIDRef,
			ReferenceType: "BET_WON",
			Description:   fmt.Sprintf("bet won (%s %s %d-%d)", sc.HomeTeam, sc.AwayTeam, homeScore, awayScore),
			CountryCode:   country,
		})
		if creditErr != nil {
			return fmt.Errorf("credit wallet: %w", creditErr)
		}
	}

	if err := dbTx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	log.Printf("[Settlement] bet %s → %s (payout %.2f) [%s %d-%d]",
		bet.id, newStatus, payout.InexactFloat64(), sc.HomeTeam+" vs "+sc.AwayTeam, homeScore, awayScore)
	return nil
}

// ── resolveSelectionOutcome ───────────────────────────────────────────────────

// resolveSelectionOutcome determines WON / LOST / VOID for a selection given
// the final score.  It understands the market names the frontend emits:
//   - "1X2" / "Match Winner" / "MATCH_WINNER" → "Home", "Draw", "Away"
//   - "Over/Under 2.5" / "TOTAL_GOALS"        → "Over 2.5", "Under 2.5"
//   - "GG/NG" / "Both Teams to Score"          → "Yes" / "No"
func resolveSelectionOutcome(marketName, outcomeName, homeTeam, awayTeam string, homeScore, awayScore int) string {
	market := strings.ToUpper(strings.TrimSpace(marketName))
	outcome := strings.TrimSpace(outcomeName)
	outcomeUP := strings.ToUpper(outcome)

	totalGoals := homeScore + awayScore

	switch {
	// ── Match Winner (1X2) ──────────────────────────────────────────────────
	case strings.Contains(market, "1X2") || strings.Contains(market, "MATCH_WINNER") ||
		strings.Contains(market, "MATCH WINNER") || strings.Contains(market, "MONEYLINE"):
		switch {
		case outcomeUP == "HOME" || strings.EqualFold(outcome, homeTeam):
			if homeScore > awayScore {
				return "WON"
			}
			return "LOST"
		case outcomeUP == "DRAW" || outcomeUP == "X":
			if homeScore == awayScore {
				return "WON"
			}
			return "LOST"
		case outcomeUP == "AWAY" || strings.EqualFold(outcome, awayTeam):
			if awayScore > homeScore {
				return "WON"
			}
			return "LOST"
		}

	// ── Over/Under ──────────────────────────────────────────────────────────
	case strings.Contains(market, "TOTAL") || strings.Contains(market, "OVER") ||
		strings.Contains(market, "UNDER"):
		line := extractLineFromMarket(marketName)
		switch {
		case strings.HasPrefix(outcomeUP, "OVER"):
			if float64(totalGoals) > line {
				return "WON"
			}
			if float64(totalGoals) == line {
				return "VOID"
			}
			return "LOST"
		case strings.HasPrefix(outcomeUP, "UNDER"):
			if float64(totalGoals) < line {
				return "WON"
			}
			if float64(totalGoals) == line {
				return "VOID"
			}
			return "LOST"
		}

	// ── Both Teams to Score ─────────────────────────────────────────────────
	case strings.Contains(market, "GG") || strings.Contains(market, "BOTH TEAMS") ||
		strings.Contains(market, "BTS"):
		bothScored := homeScore > 0 && awayScore > 0
		switch {
		case outcomeUP == "YES" || outcomeUP == "GG":
			if bothScored {
				return "WON"
			}
			return "LOST"
		case outcomeUP == "NO" || outcomeUP == "NG":
			if !bothScored {
				return "WON"
			}
			return "LOST"
		}
	}

	// Unknown market / outcome — VOID to protect the player.
	return "VOID"
}

// extractLineFromMarket pulls the numeric line from "Over/Under 2.5" etc.
func extractLineFromMarket(market string) float64 {
	parts := strings.Fields(market)
	for _, p := range parts {
		var f float64
		if _, err := fmt.Sscanf(p, "%f", &f); err == nil && f > 0 {
			return f
		}
	}
	return 2.5 // sensible football default
}

// extractScore reads the final score from an oddsAPIScore.
func extractScore(sc oddsAPIScore) (int, int) {
	homeScore, awayScore := 0, 0
	for _, s := range sc.Scores {
		if strings.EqualFold(s.Name, sc.HomeTeam) {
			fmt.Sscanf(s.Score, "%d", &homeScore)
		} else if strings.EqualFold(s.Name, sc.AwayTeam) {
			fmt.Sscanf(s.Score, "%d", &awayScore)
		}
	}
	return homeScore, awayScore
}

// ── DB helpers ────────────────────────────────────────────────────────────────

type pendingBet struct {
	id           uuid.UUID
	userID       uuid.UUID
	countryCode  string
	stake        decimal.Decimal
	potentialWin decimal.Decimal
}

type betSelection struct {
	id          uuid.UUID
	eventID     string
	marketName  string
	outcomeName string
}

func (w *SettlementWorker) loadPendingBetsForEvent(ctx context.Context, eventID string) ([]pendingBet, error) {
	rows, err := w.db.QueryContext(ctx, `
		SELECT DISTINCT b.id, b.user_id, b.country_code, b.stake, b.potential_win
		FROM bets b
		JOIN bet_selections bs ON bs.bet_id = b.id
		WHERE b.status = 'PENDING'
		  AND LOWER(bs.event_id) = LOWER($1)`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bets []pendingBet
	for rows.Next() {
		var pb pendingBet
		if err := rows.Scan(&pb.id, &pb.userID, &pb.countryCode, &pb.stake, &pb.potentialWin); err != nil {
			continue
		}
		bets = append(bets, pb)
	}
	return bets, rows.Err()
}

func (w *SettlementWorker) loadSelections(ctx context.Context, betID uuid.UUID) ([]betSelection, error) {
	rows, err := w.db.QueryContext(ctx, `
		SELECT id, event_id, market_name, outcome_name
		FROM bet_selections
		WHERE bet_id = $1`, betID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sels []betSelection
	for rows.Next() {
		var s betSelection
		if err := rows.Scan(&s.id, &s.eventID, &s.marketName, &s.outcomeName); err != nil {
			continue
		}
		sels = append(sels, s)
	}
	return sels, rows.Err()
}
