package virtualsports

// settlement.go — settles all PENDING bets for a virtual sports match.
//
// Virtual sports bets are placed through the same placeBetHandler /
// PlaceBetUseCase path as real sports bets.  Selections stored in
// bet_selections reference the virtual match's ID as event_id.
//
// When the VirtualEngine transitions a match to PhaseSettled it calls
// settleFn(match).  main.go wires that callback to SettleVirtualBets here,
// which reuses the same resolveSelectionOutcome logic from the settlement
// package (duplicated inline to avoid a circular import) and credits wallets
// via the same walletSvc.ApplyTx path used for real sports.

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/tax"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// virtualPendingBet holds the fields needed for settlement.
type virtualPendingBet struct {
	id           uuid.UUID
	userID       uuid.UUID
	countryCode  string
	stake        decimal.Decimal
	potentialWin decimal.Decimal
}

// SettleVirtualBets resolves every PENDING bet whose selections reference
// match.ID as the event_id, then credits winners via walletSvc.
//
// It is safe to call from a goroutine; it owns its own DB transaction per bet.
func SettleVirtualBets(
	ctx context.Context,
	db *sql.DB,
	walletSvc *wallet.Service,
	taxEng *tax.Engine,
	match *VirtualMatchState,
) {
	if db == nil || match == nil {
		return
	}

	homeScore := match.HomeScore
	awayScore := match.AwayScore
	homeTeam := match.HomeTeam.Name
	awayTeam := match.AwayTeam.Name
	eventID := match.ID

	// Load every PENDING bet that has a selection referencing this virtual match.
	rows, err := db.QueryContext(ctx, `
		SELECT DISTINCT b.id, b.user_id, b.country_code, b.stake, b.potential_win
		FROM bets b
		JOIN bet_selections bs ON bs.bet_id = b.id
		WHERE b.status = 'PENDING'
		  AND LOWER(bs.event_id) = LOWER($1)`, eventID)
	if err != nil {
		log.Printf("[VirtualSettlement] load bets for event %s: %v", eventID, err)
		return
	}
	defer rows.Close()

	var bets []virtualPendingBet
	for rows.Next() {
		var b virtualPendingBet
		if err := rows.Scan(&b.id, &b.userID, &b.countryCode, &b.stake, &b.potentialWin); err == nil {
			bets = append(bets, b)
		}
	}
	_ = rows.Close()

	for _, bet := range bets {
		if err := settleVirtualBet(ctx, db, walletSvc, taxEng, bet, eventID, homeTeam, awayTeam, homeScore, awayScore); err != nil {
			log.Printf("[VirtualSettlement] settle bet %s: %v", bet.id, err)
		}
	}

	log.Printf("[VirtualSettlement] event %s (%s %d-%d %s): settled %d bets",
		eventID, homeTeam, homeScore, awayScore, awayTeam, len(bets))
}

func settleVirtualBet(
	ctx context.Context,
	db *sql.DB,
	walletSvc *wallet.Service,
	taxEng *tax.Engine,
	bet virtualPendingBet,
	eventID, homeTeam, awayTeam string,
	homeScore, awayScore int,
) error {
	// Load this bet's selections.
	selRows, err := db.QueryContext(ctx,
		`SELECT id, event_id, market_name, outcome_name FROM bet_selections WHERE bet_id = $1`, bet.id)
	if err != nil {
		return fmt.Errorf("load selections: %w", err)
	}

	type sel struct {
		id          uuid.UUID
		eventID     string
		marketName  string
		outcomeName string
	}
	var selections []sel
	for selRows.Next() {
		var s sel
		if err := selRows.Scan(&s.id, &s.eventID, &s.marketName, &s.outcomeName); err == nil {
			selections = append(selections, s)
		}
	}
	_ = selRows.Close()

	wonCount, lostCount, voidCount := 0, 0, 0
	for _, s := range selections {
		if !strings.EqualFold(s.eventID, eventID) {
			wonCount++ // selections for other events pass through
			continue
		}
		result := resolveVirtualOutcome(s.marketName, s.outcomeName, homeTeam, awayTeam, homeScore, awayScore)
		switch result {
		case "WON":
			wonCount++
		case "LOST":
			lostCount++
		default:
			voidCount++
		}
		_, _ = db.ExecContext(ctx,
			`UPDATE bet_selections SET status = $1, updated_at = NOW() WHERE id = $2`, result, s.id)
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
		newStatus = domain.BetStatusVoid
		payout = bet.stake
	default:
		newStatus = domain.BetStatusWon
		payout = bet.potentialWin
	}

	dbTx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = dbTx.Rollback() }()

	now := time.Now().UTC()
	_, err = dbTx.ExecContext(ctx,
		`UPDATE bets SET status = $1, actual_win = $2, settled_at = $3
		 WHERE id = $4 AND status = 'PENDING'`,
		string(newStatus), payout, now, bet.id)
	if err != nil {
		return fmt.Errorf("update bet: %w", err)
	}

	if payout.GreaterThan(decimal.Zero) {
		country := bet.countryCode
		if country == "" {
			country = "KE"
		}
		breakdown, taxErr := taxEng.ApplyPayoutTax(country, payout, bet.stake)
		if taxErr != nil {
			breakdown.NetPayout = payout
		}
		betIDRef := bet.id
		_, creditErr := walletSvc.ApplyTx(ctx, dbTx, wallet.Movement{
			UserID:        bet.userID,
			Amount:        breakdown.NetPayout,
			Type:          domain.TransactionTypeBetWon,
			ReferenceID:   &betIDRef,
			ReferenceType: "VIRTUAL_BET_WON",
			Description:   fmt.Sprintf("virtual sports win (%s %d-%d %s)", homeTeam, homeScore, awayScore, awayTeam),
			CountryCode:   country,
		})
		if creditErr != nil {
			return fmt.Errorf("credit wallet: %w", creditErr)
		}
	}

	if err := dbTx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// resolveVirtualOutcome determines WON / LOST / VOID for a virtual sports
// selection. Mirrors the logic in settlement/settlement.go without an import
// cycle, covering the three markets the VirtualEngine offers:
//
//	1X2 / Match Winner — "Home", "Draw", "Away" or team name
//	Over/Under 2.5     — "Over 2.5", "Under 2.5"
//	GG / NG            — "Yes"/"GG", "No"/"NG"
func resolveVirtualOutcome(marketName, outcomeName, homeTeam, awayTeam string, homeScore, awayScore int) string {
	market := strings.ToUpper(strings.TrimSpace(marketName))
	outcomeUP := strings.ToUpper(strings.TrimSpace(outcomeName))
	totalGoals := homeScore + awayScore

	switch {
	case strings.Contains(market, "1X2") || strings.Contains(market, "MATCH_WINNER") ||
		strings.Contains(market, "MATCH WINNER") || strings.Contains(market, "WINNER"):
		switch {
		case outcomeUP == "HOME" || strings.EqualFold(outcomeName, homeTeam):
			if homeScore > awayScore {
				return "WON"
			}
			return "LOST"
		case outcomeUP == "DRAW" || outcomeUP == "X":
			if homeScore == awayScore {
				return "WON"
			}
			return "LOST"
		case outcomeUP == "AWAY" || strings.EqualFold(outcomeName, awayTeam):
			if awayScore > homeScore {
				return "WON"
			}
			return "LOST"
		}

	case strings.Contains(market, "OVER") || strings.Contains(market, "UNDER") ||
		strings.Contains(market, "TOTAL"):
		switch {
		case strings.HasPrefix(outcomeUP, "OVER"):
			if float64(totalGoals) > 2.5 {
				return "WON"
			}
			return "LOST"
		case strings.HasPrefix(outcomeUP, "UNDER"):
			if float64(totalGoals) < 2.5 {
				return "WON"
			}
			return "LOST"
		}

	case strings.Contains(market, "GG") || strings.Contains(market, "BOTH") ||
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

	return "VOID"
}
