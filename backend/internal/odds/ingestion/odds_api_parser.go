package ingestion

// odds_api_parser.go — real The Odds API v4 JSON parser.
//
// The Odds API returns events as a flat array of objects.  Each event has a
// bookmakers array; we pick the first bookmaker that has the market we want
// (h2h = Match Winner, totals = Over/Under).  We then map them into the
// LeagueGroup / MatchEvent shape the rest of the worker already uses, plus
// write canonical domain.Match + domain.Market rows to PostgreSQL so the
// settlement worker can find them by event ID.
//
// Supported sports keys → SportID:
//
//	soccer_epl, soccer_spain_la_liga, soccer_uefa_champs_league → 1
//	basketball_nba → 2
//	tennis_atp_french_open (and all tennis) → 3
//	americanfootball_nfl → 12

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// ── The Odds API v4 response shapes ──────────────────────────────────────────

type oddsAPIEvent struct {
	ID           string            `json:"id"`
	SportKey     string            `json:"sport_key"`
	SportTitle   string            `json:"sport_title"`
	CommenceTime time.Time         `json:"commence_time"`
	HomeTeam     string            `json:"home_team"`
	AwayTeam     string            `json:"away_team"`
	Bookmakers   []oddsAPIBookmaker `json:"bookmakers"`
}

type oddsAPIBookmaker struct {
	Key        string         `json:"key"`
	Title      string         `json:"title"`
	LastUpdate time.Time      `json:"last_update"`
	Markets    []oddsAPIMarket `json:"markets"`
}

type oddsAPIMarket struct {
	Key        string          `json:"key"`     // "h2h", "totals", "spreads"
	LastUpdate time.Time       `json:"last_update"`
	Outcomes   []oddsAPIOutcome `json:"outcomes"`
}

type oddsAPIOutcome struct {
	Name  string  `json:"name"`
	Price float64 `json:"price"` // decimal odds
	Point float64 `json:"point"` // for totals / spreads
}

// ── Sport key mapping ─────────────────────────────────────────────────────────

var sportKeyToID = map[string]int{
	"soccer_epl":                     1,
	"soccer_spain_la_liga":           1,
	"soccer_italy_serie_a":           1,
	"soccer_germany_bundesliga":      1,
	"soccer_france_ligue_one":        1,
	"soccer_uefa_champs_league":      1,
	"soccer_africa_cup_of_nations":   1,
	"basketball_nba":                 2,
	"tennis_atp_french_open":         3,
	"tennis_wta_french_open":         3,
	"americanfootball_nfl":           12,
}

var sportKeyToLeague = map[string]string{
	"soccer_epl":                   "English Premier League",
	"soccer_spain_la_liga":         "Spanish La Liga",
	"soccer_italy_serie_a":         "Italian Serie A",
	"soccer_germany_bundesliga":    "German Bundesliga",
	"soccer_france_ligue_one":      "French Ligue 1",
	"soccer_uefa_champs_league":    "UEFA Champions League",
	"soccer_africa_cup_of_nations": "Africa Cup of Nations",
	"basketball_nba":               "NBA",
	"americanfootball_nfl":         "NFL",
}

func sportKeyToLeagueName(key string) string {
	if name, ok := sportKeyToLeague[key]; ok {
		return name
	}
	if strings.HasPrefix(key, "tennis_") {
		return "ATP Tour"
	}
	return key
}

// ── Supported sports keys we poll (order matters — most quota-efficient first) ─

var sportsToFetch = []string{
	"soccer_epl",
	"soccer_uefa_champs_league",
	"soccer_spain_la_liga",
	"basketball_nba",
	"americanfootball_nfl",
}

// ── realFetchFromTheOddsAPI ───────────────────────────────────────────────────

// realFetchFromTheOddsAPI calls The Odds API v4 for each sport in
// sportsToFetch, parses the JSON, applies house margin vig, and returns the
// same map[sportID][]LeagueGroup shape the worker already uses.  It also
// writes canonical rows to PostgreSQL when db is non-nil.
func (w *LiveOddsWorker) realFetchFromTheOddsAPI(ctx context.Context) (map[int][]LeagueGroup, error) {
	if w.config.OddsAPIKey == "" {
		return nil, fmt.Errorf("ODDS_API_KEY not set")
	}

	result := make(map[int][]LeagueGroup)

	for _, sportKey := range sportsToFetch {
		events, err := w.fetchSportEvents(ctx, sportKey)
		if err != nil {
			// Log and continue — one failed sport should not block others.
			continue
		}
		if len(events) == 0 {
			continue
		}

		sportID := sportKeyToID[sportKey]
		if sportID == 0 {
			sportID = 1
		}
		leagueName := sportKeyToLeagueName(sportKey)

		group := LeagueGroup{
			LeagueID:   hashLeagueName(leagueName),
			LeagueName: leagueName,
			League:     LeagueInfo{ID: hashLeagueName(leagueName), Name: leagueName},
		}

		for _, ev := range events {
			matchEvent := w.convertEvent(ev, sportID)
			group.Events = append(group.Events, matchEvent)

			// Persist to DB when available.
			if w.db != nil {
				persistMatchToDB(ctx, w.db, ev, matchEvent)
			}
		}

		if len(group.Events) > 0 {
			result[sportID] = append(result[sportID], group)
		}
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("no events returned from The Odds API")
	}
	return result, nil
}

// fetchSportEvents fetches events for a single sport key.
func (w *LiveOddsWorker) fetchSportEvents(ctx context.Context, sportKey string) ([]oddsAPIEvent, error) {
	url := fmt.Sprintf(
		"https://api.the-odds-api.com/v4/sports/%s/odds/?apiKey=%s&regions=eu,us&markets=h2h,totals&oddsFormat=decimal&dateFormat=iso",
		sportKey, w.config.OddsAPIKey,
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

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("invalid API key")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("rate limited — quota exhausted")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	var events []oddsAPIEvent
	if err := json.NewDecoder(resp.Body).Decode(&events); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	return events, nil
}

// convertEvent turns an oddsAPIEvent into the MatchEvent shape the worker uses,
// applying house margin vig to all odds.
func (w *LiveOddsWorker) convertEvent(ev oddsAPIEvent, sportID int) MatchEvent {
	now := time.Now()
	timeStatus := 0 // upcoming
	if ev.CommenceTime.Before(now) {
		timeStatus = 1 // treat as live once start time has passed
	}

	// Pick the first bookmaker that has what we need.
	odds := w.extractOdds(ev.Bookmakers)

	return MatchEvent{
		ID:         hashEventID(ev.ID),
		Home:       TeamInfo{ID: hashTeamName(ev.HomeTeam), Name: ev.HomeTeam},
		Away:       TeamInfo{ID: hashTeamName(ev.AwayTeam), Name: ev.AwayTeam},
		League:     LeagueInfo{Name: sportKeyToLeagueName(ev.SportKey)},
		SportID:    sportID,
		SS:         "0-0",
		Time:       ev.CommenceTime.Unix(),
		TimeStatus: timeStatus,
		Odds:       odds,

		// Store raw API event ID in the struct so the settlement worker can
		// reconcile.  We embed it in the MatchEvent via EVPick metadata.
		EVPick: map[string]any{"odds_api_event_id": ev.ID},
	}
}

// extractOdds pulls h2h (1X2 / money line) and totals (over/under) from the
// bookmakers list, applies house margin, and returns the MarketOdds map.
func (w *LiveOddsWorker) extractOdds(bookmakers []oddsAPIBookmaker) map[string]MarketOdds {
	out := make(map[string]MarketOdds)

	var h2hOdds []float64
	var totalOdds []float64
	var totalLine float64

	for _, bk := range bookmakers {
		for _, mkt := range bk.Markets {
			switch mkt.Key {
			case "h2h":
				if len(h2hOdds) == 0 && len(mkt.Outcomes) >= 2 {
					for _, oc := range mkt.Outcomes {
						h2hOdds = append(h2hOdds, oc.Price)
					}
				}
			case "totals":
				if len(totalOdds) == 0 && len(mkt.Outcomes) >= 2 {
					for _, oc := range mkt.Outcomes {
						totalOdds = append(totalOdds, oc.Price)
						if oc.Point > 0 {
							totalLine = oc.Point
						}
					}
				}
			}
		}
		if len(h2hOdds) > 0 && len(totalOdds) > 0 {
			break
		}
	}

	// Convert raw decimal odds to implied probs, apply vig, back to odds.
	if len(h2hOdds) >= 3 {
		// 3-way (soccer)
		p := impliedProb(h2hOdds[0])
		d := impliedProb(h2hOdds[1])
		a := impliedProb(h2hOdds[2])
		oh, od, oa := w.applyHouseMargin3Way(p, d, a)
		out["1_1"] = MarketOdds{
			HomeOD: fmt.Sprintf("%.2f", oh),
			DrawOD: fmt.Sprintf("%.2f", od),
			AwayOD: fmt.Sprintf("%.2f", oa),
		}
	} else if len(h2hOdds) == 2 {
		// 2-way (NBA, tennis)
		p1 := impliedProb(h2hOdds[0])
		p2 := impliedProb(h2hOdds[1])
		o1, o2 := w.applyHouseMargin2Way(p1, p2)
		out["1_1"] = MarketOdds{
			HomeOD: fmt.Sprintf("%.2f", o1),
			AwayOD: fmt.Sprintf("%.2f", o2),
		}
	}

	if len(totalOdds) >= 2 {
		p1 := impliedProb(totalOdds[0])
		p2 := impliedProb(totalOdds[1])
		o1, o2 := w.applyHouseMargin2Way(p1, p2)
		line := fmt.Sprintf("%.1f", totalLine)
		out["1_2"] = MarketOdds{
			HomeOD:   fmt.Sprintf("%.2f", o1),
			AwayOD:   fmt.Sprintf("%.2f", o2),
			OverOD:   fmt.Sprintf("%.2f", o1),
			UnderOD:  fmt.Sprintf("%.2f", o2),
			Handicap: line,
		}
	}

	return out
}

// impliedProb converts a decimal odd to its implied probability.
func impliedProb(odd float64) float64 {
	if odd <= 1.0 {
		return 1.0
	}
	return 1.0 / odd
}

// ── DB persistence ────────────────────────────────────────────────────────────

// persistMatchToDB upserts the match and its markets to PostgreSQL.
// Uses INSERT … ON CONFLICT DO UPDATE so re-polls are idempotent.
func persistMatchToDB(ctx context.Context, db *sql.DB, ev oddsAPIEvent, me MatchEvent) {
	sport := "FOOTBALL"
	sid := sportKeyToID[ev.SportKey]
	switch sid {
	case 2:
		sport = "BASKETBALL"
	case 3:
		sport = "TENNIS"
	case 12:
		sport = "AMERICAN_FOOTBALL"
	}

	status := "SCHEDULED"
	if ev.CommenceTime.Before(time.Now()) {
		status = "LIVE"
	}

	_, err := db.ExecContext(ctx, `
		INSERT INTO matches (id, sport, league, home_team, away_team, start_time, status, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
		ON CONFLICT (id) DO UPDATE
		  SET status = EXCLUDED.status,
		      updated_at = NOW()`,
		ev.ID, sport, sportKeyToLeagueName(ev.SportKey),
		ev.HomeTeam, ev.AwayTeam, ev.CommenceTime, status,
	)
	if err != nil {
		return // non-fatal — odds are still served from Redis
	}

	// Upsert markets.
	for mktKey, mktOdds := range me.Odds {
		mktType := "MATCH_WINNER"
		if mktKey == "1_2" {
			mktType = "TOTAL_GOALS"
		}
		mktID := ev.ID + "_" + mktKey

		_, _ = db.ExecContext(ctx, `
			INSERT INTO match_markets (id, match_id, market_type, home_odds, draw_odds, away_odds, handicap, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (id) DO UPDATE
			  SET home_odds = EXCLUDED.home_odds,
			      draw_odds = EXCLUDED.draw_odds,
			      away_odds = EXCLUDED.away_odds,
			      updated_at = NOW()`,
			mktID, ev.ID, mktType,
			nullableDecimal(mktOdds.HomeOD),
			nullableDecimal(mktOdds.DrawOD),
			nullableDecimal(mktOdds.AwayOD),
			mktOdds.Handicap,
		)
	}
}

// nullableDecimal returns nil when s is empty (for nullable DB columns).
func nullableDecimal(s string) interface{} {
	if s == "" {
		return nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil
	}
	return d
}

// ── small deterministic hash helpers ─────────────────────────────────────────

func hashLeagueName(name string) int {
	h := 0
	for _, c := range name {
		h = h*31 + int(c)
	}
	if h < 0 {
		h = -h
	}
	return (h % 9000) + 1000
}

func hashTeamName(name string) int {
	h := 0
	for _, c := range name {
		h = h*31 + int(c)
	}
	if h < 0 {
		h = -h
	}
	return (h % 90000) + 10000
}

func hashEventID(id string) int {
	// Extract numeric suffix or hash the full string.
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] < '0' || id[i] > '9' {
			n, err := strconv.Atoi(id[i+1:])
			if err == nil && n > 0 {
				return n
			}
			break
		}
	}
	h := 0
	for _, c := range id {
		h = h*31 + int(c)
	}
	if h < 0 {
		h = -h
	}
	return (h % 900000) + 100000
}

// scoreFromSS parses "2-1" → homeScore=2, awayScore=1.
func scoreFromSS(ss string) (int, int, bool) {
	parts := strings.SplitN(ss, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	home, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	away, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return home, away, true
}

// scoreFromFloat rounds safely.
func scoreFromFloat(f float64) int {
	return int(math.Round(f))
}
