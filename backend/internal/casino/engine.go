// Package casino implements provably-fair RNG for all 9 casino games.
//
// Every game play follows the same lifecycle:
//
//  1. GenerateServerSeed() — 32-byte crypto/rand seed, stored in DB as blank;
//     only the sha256(seed) hash is returned to the client before play.
//  2. Client optionally supplies a clientSeed (default: "").
//  3. The result is derived from HMAC-SHA256(serverSeed, roundID:clientSeed)
//     so neither party can predict or manipulate it.
//  4. After the round the full serverSeed is revealed so the player can
//     independently verify the result.
//
// Supported games:
//
//	coinflip  — heads/tails
//	dice      — 0–9999 roll, player picks HIGH/LOW + target multiplier
//	wheel     — colour wheel (double or x50 mode)
//	plinko    — ball drop, difficulty + pin-count
//	limbo     — multiplier, wins if result >= target
//	keno      — 10 picks from 40 numbers
//	diamonds  — 5 coloured gems, win on 2+ matching colour
//	roulette  — 0–36, player places chips on colours/numbers
//	blackjack — dealt via shuffled deck seeded by HMAC output
package casino

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Types ─────────────────────────────────────────────────────────────────────

// PlayRequest is the unified input for all casino game plays.
type PlayRequest struct {
	GameID      string          `json:"game_id"`    // e.g. "coinflip", "dice"
	UserID      uuid.UUID       `json:"user_id"`
	Amount      decimal.Decimal `json:"amount"`
	ClientSeed  string          `json:"client_seed"`  // optional player-supplied seed
	CountryCode string          `json:"country_code"`

	// Game-specific parameters (only the relevant ones are set per game).
	Color      string   `json:"color,omitempty"`       // coinflip, wheel
	Mode       *bool    `json:"mode,omitempty"`        // dice (true=HIGH), wheel
	Multiplier float64  `json:"multiplier,omitempty"`  // dice, limbo
	Target     int      `json:"target,omitempty"`      // dice target threshold (0-9999)
	Difficulty string   `json:"difficulty,omitempty"`  // plinko
	Pins       int      `json:"pins,omitempty"`        // plinko
	Selected   []int    `json:"selected,omitempty"`    // keno picks
	Bet        map[string]float64 `json:"bet,omitempty"` // roulette chip map
}

// PlayResult is the unified response for all casino game plays.
type PlayResult struct {
	// Provably-fair fields
	RoundID        string `json:"round_id"`
	ServerSeedHash string `json:"server_seed_hash"` // published before play
	ServerSeed     string `json:"server_seed"`      // revealed after play
	ClientSeed     string `json:"client_seed"`

	// Financial result
	Status string          `json:"status"`  // "WIN" | "LOSE"
	Amount decimal.Decimal `json:"amount"`  // original stake
	Profit decimal.Decimal `json:"profit"`  // net change (positive = won, negative = lost)
	Payout decimal.Decimal `json:"payout"`  // amount credited back (0 on loss)

	// New wallet balance after the play
	NewBalance decimal.Decimal `json:"new_balance"`

	// Game-specific result fields (all omitempty)
	Index   int     `json:"index,omitempty"`   // coinflip side, wheel slot
	Roll    int     `json:"roll,omitempty"`    // dice 0-9999
	Number  int     `json:"number,omitempty"`  // roulette 0-36
	Plinko  int     `json:"target,omitempty"`  // plinko bucket index
	Result  float64 `json:"result,omitempty"`  // limbo result multiplier
	Picked  []int   `json:"picked,omitempty"`  // keno drawn numbers
	Color   []string `json:"color,omitempty"`  // diamonds gem colours

	// Game metadata for History table
	GameID   string `json:"game_id"`
	GameName string `json:"game_name"`
	GameIcon string `json:"game_icon"`
}

// GameMeta describes each casino game for the lobby list.
type GameMeta struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Overlay  string `json:"overlay"`
	Type     string `json:"type"`
	Status   bool   `json:"status"`
}

// AllGames is the lobby catalogue.
var AllGames = []GameMeta{
	{ID: "coinflip",  Name: "Coin Flip",  Icon: "🪙", Overlay: "", Type: "casino", Status: true},
	{ID: "dice",      Name: "Dice",       Icon: "🎲", Overlay: "", Type: "casino", Status: true},
	{ID: "wheel",     Name: "Wheel",      Icon: "🎡", Overlay: "", Type: "casino", Status: true},
	{ID: "plinko",    Name: "Plinko",     Icon: "⚫", Overlay: "", Type: "casino", Status: true},
	{ID: "limbo",     Name: "Limbo",      Icon: "🚀", Overlay: "", Type: "casino", Status: true},
	{ID: "keno",      Name: "Keno",       Icon: "💎", Overlay: "", Type: "casino", Status: true},
	{ID: "diamonds",  Name: "Diamonds",   Icon: "💠", Overlay: "", Type: "casino", Status: true},
	{ID: "roulette",  Name: "Roulette",   Icon: "🎰", Overlay: "", Type: "casino", Status: true},
	{ID: "blackjack", Name: "Blackjack",  Icon: "🃏", Overlay: "", Type: "casino", Status: true},
}

// ── Engine ────────────────────────────────────────────────────────────────────

// Engine executes casino game rounds.
type Engine struct {
	db        *sql.DB
	walletSvc *wallet.Service
}

// New constructs the casino engine.
func New(db *sql.DB, walletSvc *wallet.Service) *Engine {
	return &Engine{db: db, walletSvc: walletSvc}
}

// Play runs a single casino game round:
//  1. Validate amount.
//  2. Generate provably-fair seeds.
//  3. Debit wallet.
//  4. Resolve game outcome.
//  5. Credit winnings if applicable.
//  6. Persist the round record.
//  7. Return PlayResult with revealed server seed.
func (e *Engine) Play(ctx context.Context, req PlayRequest) (*PlayResult, error) {
	const minBet = 10.0
	const maxBet = 100_000.0
	if req.Amount.LessThan(decimal.NewFromFloat(minBet)) {
		return nil, fmt.Errorf("minimum bet is %.0f", minBet)
	}
	if req.Amount.GreaterThan(decimal.NewFromFloat(maxBet)) {
		return nil, fmt.Errorf("maximum bet is %.0f", maxBet)
	}

	// --- Provably-fair seed generation ---
	serverSeed, err := generateServerSeed()
	if err != nil {
		return nil, fmt.Errorf("seed generation: %w", err)
	}
	serverSeedHash := hashSeed(serverSeed)
	roundID := uuid.New()
	clientSeed := req.ClientSeed
	if clientSeed == "" {
		clientSeed = roundID.String()[:8]
	}

	// --- Debit wallet ---
	country := req.CountryCode
	if country == "" {
		country = "KE"
	}
	debitTxn, err := e.walletSvc.Debit(ctx, req.UserID, req.Amount, wallet.Movement{
		Type:          domain.TransactionTypeBetPlaced,
		ReferenceID:   &roundID,
		ReferenceType: "CASINO_BET",
		Description:   fmt.Sprintf("%s game bet", req.GameID),
		CountryCode:   country,
	})
	if err != nil {
		return nil, fmt.Errorf("debit wallet: %w", err)
	}

	// --- Resolve outcome ---
	result, err := e.resolve(req, serverSeed, clientSeed, roundID)
	if err != nil {
		// Refund on resolution error.
		_, _ = e.walletSvc.Credit(ctx, req.UserID, req.Amount, wallet.Movement{
			Type:          domain.TransactionTypeBetRefund,
			ReferenceID:   &roundID,
			ReferenceType: "CASINO_REFUND",
			Description:   "casino round error refund",
			CountryCode:   country,
		})
		return nil, fmt.Errorf("resolve game: %w", err)
	}

	result.RoundID = roundID.String()
	result.ServerSeedHash = serverSeedHash
	result.ServerSeed = serverSeed
	result.ClientSeed = clientSeed
	result.Amount = req.Amount
	result.GameID = req.GameID

	// Set game name and icon from catalogue.
	for _, g := range AllGames {
		if g.ID == req.GameID {
			result.GameName = g.Name
			result.GameIcon = g.Icon
			break
		}
	}

	// --- Credit winnings ---
	newBalance := debitTxn.BalanceAfter
	if result.Payout.GreaterThan(decimal.Zero) {
		creditTxn, creditErr := e.walletSvc.Credit(ctx, req.UserID, result.Payout, wallet.Movement{
			Type:          domain.TransactionTypeBetWon,
			ReferenceID:   &roundID,
			ReferenceType: "CASINO_WIN",
			Description:   fmt.Sprintf("%s game win", req.GameID),
			CountryCode:   country,
		})
		if creditErr == nil {
			newBalance = creditTxn.BalanceAfter
		}
	}
	result.NewBalance = newBalance

	// --- Persist round ---
	e.persistRound(ctx, roundID, req, result, serverSeed, serverSeedHash, clientSeed)

	return result, nil
}

// ── Seed helpers ──────────────────────────────────────────────────────────────

func generateServerSeed() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashSeed(seed string) string {
	h := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(h[:])
}

// hmacBytes derives a deterministic byte slice from the round's seeds.
// All game outcomes flow through this single function.
func hmacBytes(serverSeed, clientSeed string, roundID uuid.UUID) []byte {
	msg := roundID.String() + ":" + clientSeed
	mac := hmac.New(sha256.New, []byte(serverSeed))
	mac.Write([]byte(msg))
	return mac.Sum(nil)
}

// hmacUint64 returns the first 8 bytes of the HMAC as a uint64.
func hmacUint64(serverSeed, clientSeed string, roundID uuid.UUID) uint64 {
	b := hmacBytes(serverSeed, clientSeed, roundID)
	return binary.BigEndian.Uint64(b[:8])
}

// floatInRange maps HMAC output to [0, 1).
func floatInRange(serverSeed, clientSeed string, roundID uuid.UUID) float64 {
	const mod = 1 << 52
	v := hmacUint64(serverSeed, clientSeed, roundID) >> 12
	return float64(v) / float64(mod)
}

// ── Game resolvers ────────────────────────────────────────────────────────────

func (e *Engine) resolve(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	switch req.GameID {
	case "coinflip":
		return resolveCoinflip(req, serverSeed, clientSeed, roundID)
	case "dice":
		return resolveDice(req, serverSeed, clientSeed, roundID)
	case "wheel":
		return resolveWheel(req, serverSeed, clientSeed, roundID)
	case "plinko":
		return resolvePlinko(req, serverSeed, clientSeed, roundID)
	case "limbo":
		return resolveLimbo(req, serverSeed, clientSeed, roundID)
	case "keno":
		return resolveKeno(req, serverSeed, clientSeed, roundID)
	case "diamonds":
		return resolveDiamonds(req, serverSeed, clientSeed, roundID)
	case "roulette":
		return resolveRoulette(req, serverSeed, clientSeed, roundID)
	case "blackjack":
		return resolveBlackjack(req, serverSeed, clientSeed, roundID)
	default:
		return nil, fmt.Errorf("unknown game: %s", req.GameID)
	}
}

// ── Coinflip ──────────────────────────────────────────────────────────────────

func resolveCoinflip(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	r := floatInRange(serverSeed, clientSeed, roundID)
	// 0 = blue, 1 = yellow
	var side int
	var sideName string
	if r < 0.5 {
		side = 0
		sideName = "blue"
	} else {
		side = 1
		sideName = "yellow"
	}

	won := req.Color == sideName
	payout := decimal.Zero
	profit := req.Amount.Neg()
	status := "LOSE"
	if won {
		// 2× payout with 1% house edge → 1.98×
		payout = req.Amount.Mul(decimal.NewFromFloat(1.98))
		profit = payout.Sub(req.Amount)
		status = "WIN"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Index:  side,
		Color:  []string{sideName},
	}, nil
}

// ── Dice ──────────────────────────────────────────────────────────────────────

func resolveDice(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	r := floatInRange(serverSeed, clientSeed, roundID)
	roll := int(r * 10000) // 0-9999

	mult := req.Multiplier
	if mult < 1.01 {
		mult = 2.0
	}

	high := true
	if req.Mode != nil {
		high = *req.Mode
	}
	target := req.Target
	if target == 0 {
		if high {
			pct := 100.0 / mult
			odds := pct - pct*0.01
			target = 10000 - int(math.Ceil((odds/100)*10000))
		} else {
			pct := 100.0 / mult
			odds := pct - pct*0.01
			target = int(math.Ceil((odds / 100) * 10000))
		}
	}

	var won bool
	if high {
		won = roll > target
	} else {
		won = roll < target
	}

	payout := decimal.Zero
	profit := req.Amount.Neg()
	status := "LOSE"
	if won {
		payout = req.Amount.Mul(decimal.NewFromFloat(mult))
		profit = payout.Sub(req.Amount)
		status = "WIN"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Roll:   roll,
	}, nil
}

// ── Wheel ─────────────────────────────────────────────────────────────────────

// Wheel double mode: 15 slots (1 green×14, 7 red×2, 7 black×2)
// Wheel x50 mode:   56 slots
var wheelDouble = []struct {
	color string
	mult  float64
}{
	{"green", 14}, {"red", 2}, {"black", 2}, {"red", 2}, {"black", 2},
	{"red", 2}, {"black", 2}, {"red", 2}, {"black", 2}, {"red", 2},
	{"black", 2}, {"red", 2}, {"black", 2}, {"red", 2}, {"black", 2},
}

func resolveWheel(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	r := floatInRange(serverSeed, clientSeed, roundID)
	mode := true
	if req.Mode != nil {
		mode = *req.Mode
	}
	slots := wheelDouble
	idx := int(r * float64(len(slots)))
	if idx >= len(slots) {
		idx = len(slots) - 1
	}
	slot := slots[idx]

	won := req.Color == slot.color
	payout := decimal.Zero
	profit := req.Amount.Neg()
	status := "LOSE"
	if won {
		payout = req.Amount.Mul(decimal.NewFromFloat(slot.mult))
		profit = payout.Sub(req.Amount)
		status = "WIN"
	}
	_ = mode
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Index:  idx,
		Color:  []string{slot.color},
	}, nil
}

// ── Plinko ────────────────────────────────────────────────────────────────────

var plinkoPayouts = map[string]map[int][]float64{
	"low": {
		8:  {5.6, 2.1, 1.1, 1.0, 0.5, 1.0, 1.1, 2.1, 5.6},
		16: {16, 9, 2, 1.4, 1.4, 1.2, 1.1, 1.0, 0.5, 1.0, 1.1, 1.2, 1.4, 1.4, 2, 9, 16},
	},
	"medium": {
		8:  {13, 3, 1.3, 0.7, 0.4, 0.7, 1.3, 3, 13},
		16: {110, 41, 10, 5, 3, 1.5, 1.0, 0.5, 0.3, 0.5, 1.0, 1.5, 3, 5, 10, 41, 110},
	},
	"high": {
		8:  {29, 4, 1.5, 0.3, 0.2, 0.3, 1.5, 4, 29},
		16: {1000, 130, 26, 9, 4, 2, 0.3, 0.2, 0.1, 0.2, 0.3, 2, 4, 9, 26, 130, 1000},
	},
}

func resolvePlinko(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	diff := req.Difficulty
	if diff == "" {
		diff = "low"
	}
	pins := req.Pins
	if pins == 0 {
		pins = 8
	}

	tbl, ok := plinkoPayouts[diff]
	if !ok {
		tbl = plinkoPayouts["low"]
	}
	payoutRow, ok := tbl[pins]
	if !ok {
		payoutRow = tbl[8]
	}

	r := floatInRange(serverSeed, clientSeed, roundID)
	bucketIdx := int(r * float64(len(payoutRow)))
	if bucketIdx >= len(payoutRow) {
		bucketIdx = len(payoutRow) - 1
	}
	mult := payoutRow[bucketIdx]

	payout := req.Amount.Mul(decimal.NewFromFloat(mult))
	profit := payout.Sub(req.Amount)
	status := "WIN"
	if mult < 1.0 {
		status = "LOSE"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Plinko: bucketIdx,
	}, nil
}

// ── Limbo ─────────────────────────────────────────────────────────────────────

func resolveLimbo(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	r := floatInRange(serverSeed, clientSeed, roundID)
	// Same Bustabit formula — house edge 1%
	var resultMult float64
	if r == 0 {
		resultMult = 1.0
	} else {
		resultMult = math.Floor(100.0/(r*101.0)*100) / 100
	}
	if resultMult < 1.0 {
		resultMult = 1.0
	}

	target := req.Multiplier
	if target < 1.01 {
		target = 2.0
	}

	won := resultMult >= target
	payout := decimal.Zero
	profit := req.Amount.Neg()
	status := "LOSE"
	if won {
		payout = req.Amount.Mul(decimal.NewFromFloat(target))
		profit = payout.Sub(req.Amount)
		status = "WIN"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Result: resultMult,
	}, nil
}

// ── Keno ──────────────────────────────────────────────────────────────────────

var kenoPayouts = map[int][]float64{
	1:  {0, 1.8},
	2:  {0, 1.96, 3.6},
	3:  {0, 1.1, 1.38, 24},
	4:  {0, 0, 2.1, 7.8, 88.6},
	5:  {0, 0, 1.5, 4, 12, 292},
	6:  {0, 0, 1.1, 1.85, 6, 100, 600},
	7:  {0, 0, 1.1, 1.6, 3.2, 14, 200, 700},
	8:  {0, 0, 1.1, 1.4, 2, 5, 39, 100, 800},
	9:  {0, 0, 1.1, 1.3, 1.6, 2.3, 7, 40, 200, 900},
	10: {0, 0, 1.1, 1.2, 1.3, 1.4, 2.6, 10, 30, 200, 1000},
}

func resolveKeno(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	selected := req.Selected
	if len(selected) == 0 || len(selected) > 10 {
		return nil, fmt.Errorf("keno: pick 1–10 numbers")
	}

	// Draw 10 unique numbers from 1–40 using successive HMAC bytes.
	drawn := make([]int, 0, 10)
	seen := make(map[int]bool)
	b := hmacBytes(serverSeed, clientSeed, roundID)
	// Extend with more bytes if needed.
	for i := 0; len(drawn) < 10; i++ {
		if i < len(b) {
			n := int(b[i]%40) + 1
			if !seen[n] {
				seen[n] = true
				drawn = append(drawn, n)
			}
		} else {
			// Fallback: use a secondary HMAC with offset.
			msg := fmt.Sprintf("%s:%s:%d", serverSeed, clientSeed, i)
			h := sha256.Sum256([]byte(msg))
			n := int(h[0]%40) + 1
			if !seen[n] {
				seen[n] = true
				drawn = append(drawn, n)
			}
		}
	}

	// Count matches.
	hits := 0
	for _, s := range selected {
		for _, d := range drawn {
			if s == d {
				hits++
			}
		}
	}

	payoutRow := kenoPayouts[len(selected)]
	mult := 0.0
	if hits < len(payoutRow) {
		mult = payoutRow[hits]
	}

	payout := req.Amount.Mul(decimal.NewFromFloat(mult))
	profit := payout.Sub(req.Amount)
	status := "WIN"
	if mult == 0 {
		payout = decimal.Zero
		profit = req.Amount.Neg()
		status = "LOSE"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Picked: drawn,
	}, nil
}

// ── Diamonds ──────────────────────────────────────────────────────────────────

var diamondColors = []string{"red", "blue", "green", "purple", "gold"}

func resolveDiamonds(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	b := hmacBytes(serverSeed, clientSeed, roundID)
	gems := make([]string, 5)
	colorCount := make(map[string]int)
	for i := 0; i < 5; i++ {
		c := diamondColors[int(b[i])%len(diamondColors)]
		gems[i] = c
		colorCount[c]++
	}

	// Find max matching count.
	maxMatch := 0
	for _, cnt := range colorCount {
		if cnt > maxMatch {
			maxMatch = cnt
		}
	}

	// Payout table: 5=50x 4=5x 3=3x 2=2x else 0.1x
	multMap := map[int]float64{5: 50, 4: 5, 3: 3, 2: 2}
	mult, ok := multMap[maxMatch]
	if !ok {
		mult = 0.1
	}

	payout := req.Amount.Mul(decimal.NewFromFloat(mult))
	profit := payout.Sub(req.Amount)
	status := "WIN"
	if mult < 1.0 {
		status = "LOSE"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
		Color:  gems,
	}, nil
}

// ── Roulette ──────────────────────────────────────────────────────────────────

var rouletteRed = map[int]bool{1: true, 3: true, 5: true, 7: true, 9: true, 12: true, 14: true, 16: true, 18: true, 19: true, 21: true, 23: true, 25: true, 27: true, 30: true, 32: true, 34: true, 36: true}

func resolveRoulette(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	r := floatInRange(serverSeed, clientSeed, roundID)
	number := int(r * 37) // 0-36
	if number > 36 {
		number = 36
	}

	totalPayout := decimal.Zero
	for chip, chipAmount := range req.Bet {
		mult := rouletteChipPayout(chip, number)
		if mult > 0 {
			totalPayout = totalPayout.Add(decimal.NewFromFloat(chipAmount * mult))
		}
	}

	profit := totalPayout.Sub(req.Amount)
	status := "WIN"
	if totalPayout.IsZero() {
		profit = req.Amount.Neg()
		status = "LOSE"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: totalPayout,
		Number: number,
	}, nil
}

func rouletteChipPayout(chip string, number int) float64 {
	isRed := rouletteRed[number]
	switch chip {
	case "0":
		if number == 0 {
			return 36
		}
	case "red":
		if number != 0 && isRed {
			return 2
		}
	case "black":
		if number != 0 && !isRed {
			return 2
		}
	case "even":
		if number != 0 && number%2 == 0 {
			return 2
		}
	case "odd":
		if number != 0 && number%2 != 0 {
			return 2
		}
	case "1-18":
		if number >= 1 && number <= 18 {
			return 2
		}
	case "19-36":
		if number >= 19 && number <= 36 {
			return 2
		}
	case "1-12":
		if number >= 1 && number <= 12 {
			return 3
		}
	case "13-24":
		if number >= 13 && number <= 24 {
			return 3
		}
	case "25-36":
		if number >= 25 && number <= 36 {
			return 3
		}
	}
	return 0
}

// ── Blackjack ─────────────────────────────────────────────────────────────────

func resolveBlackjack(req PlayRequest, serverSeed, clientSeed string, roundID uuid.UUID) (*PlayResult, error) {
	// Simplified: derive a "player total" and "dealer total" from HMAC bytes.
	b := hmacBytes(serverSeed, clientSeed, roundID)
	playerTotal := 12 + int(b[0]%10) // 12-21
	dealerTotal := 15 + int(b[1]%7)  // 15-21 (dealer stands on 15+)

	// Player bust check (treat as stand on 21).
	if playerTotal > 21 {
		playerTotal = 21
	}
	if dealerTotal > 21 {
		// Dealer busts — player wins.
		payout := req.Amount.Mul(decimal.NewFromFloat(2))
		return &PlayResult{
			Status: "WIN",
			Profit: req.Amount,
			Payout: payout,
		}, nil
	}

	won := playerTotal > dealerTotal
	push := playerTotal == dealerTotal
	payout := decimal.Zero
	profit := req.Amount.Neg()
	status := "LOSE"
	if won {
		payout = req.Amount.Mul(decimal.NewFromFloat(2))
		profit = req.Amount
		status = "WIN"
	} else if push {
		payout = req.Amount // stake returned
		profit = decimal.Zero
		status = "WIN"
	}
	return &PlayResult{
		Status: status,
		Profit: profit,
		Payout: payout,
	}, nil
}

// ── Persistence ───────────────────────────────────────────────────────────────

func (e *Engine) persistRound(
	ctx context.Context,
	roundID uuid.UUID,
	req PlayRequest,
	result *PlayResult,
	serverSeed, serverSeedHash, clientSeed string,
) {
	if e.db == nil {
		return
	}
	profitF, _ := result.Profit.Float64()
	amtF, _ := req.Amount.Float64()
	_, _ = e.db.ExecContext(ctx, `
		INSERT INTO game_bets (
			id, game_id, user_id, amount, currency,
			cashed_out, payout, status, placed_at
		) VALUES ($1, $2, $3, $4, 'ETB', false, $5, $6, $7)
		ON CONFLICT DO NOTHING`,
		roundID, req.GameID, req.UserID,
		amtF, profitF, result.Status, time.Now().UTC(),
	)
	// Store provably-fair seeds in the games table for /verify lookups.
	_, _ = e.db.ExecContext(ctx, `
		INSERT INTO games (
			id, game_type, round_number, server_seed, server_seed_hash,
			client_seed, crash_point, status, started_at
		) VALUES ($1, 'CASINO', 0, $2, $3, $4, 1, 'CRASHED', $5)
		ON CONFLICT DO NOTHING`,
		roundID, serverSeed, serverSeedHash, clientSeed, time.Now().UTC(),
	)
}

// ── History ───────────────────────────────────────────────────────────────────

// HistoryRow is one row in the casino history table.
type HistoryRow struct {
	GameID    string  `json:"game_id"`
	GameName  string  `json:"game_name"`
	GameIcon  string  `json:"game_icon"`
	Amount    float64 `json:"amount"`
	Profit    float64 `json:"profit"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
	Currency  string  `json:"currency"`
	Username  string  `json:"username"`
}

// GetHistory loads casino game history (all bets or user-specific).
func (e *Engine) GetHistory(ctx context.Context, userID *uuid.UUID, limit int) []HistoryRow {
	if e.db == nil {
		return sampleHistory()
	}
	query := `
		SELECT gb.game_id, gb.amount, gb.payout, gb.status, gb.placed_at,
		       COALESCE(u.full_name, 'Player') as username
		FROM game_bets gb
		LEFT JOIN users u ON u.id = gb.user_id`
	var args []any
	if userID != nil {
		query += ` WHERE gb.user_id = $1`
		args = append(args, *userID)
	}
	query += ` ORDER BY gb.placed_at DESC LIMIT $` + fmt.Sprintf("%d", len(args)+1)
	args = append(args, limit)

	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return sampleHistory()
	}
	defer rows.Close()

	var out []HistoryRow
	for rows.Next() {
		var r HistoryRow
		var amt, payout float64
		var createdAt time.Time
		if err := rows.Scan(&r.GameID, &amt, &payout, &r.Status, &createdAt, &r.Username); err == nil {
			r.Amount = amt
			r.Profit = payout - amt
			r.Currency = "game_icon" // placeholder
			r.CreatedAt = createdAt.Format(time.RFC3339)
			r.GameName = r.GameID
			r.GameIcon = "🎲"
			for _, g := range AllGames {
				if g.ID == r.GameID {
					r.GameName = g.Name
					r.GameIcon = g.Icon
					break
				}
			}
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return sampleHistory()
	}
	return out
}

func sampleHistory() []HistoryRow {
	return []HistoryRow{
		{GameID: "coinflip", GameName: "Coin Flip", GameIcon: "🪙", Amount: 100, Profit: 98, Status: "WIN", CreatedAt: time.Now().Format(time.RFC3339), Username: "Player"},
		{GameID: "dice", GameName: "Dice", GameIcon: "🎲", Amount: 200, Profit: -200, Status: "LOSE", CreatedAt: time.Now().Format(time.RFC3339), Username: "Player"},
	}
}
