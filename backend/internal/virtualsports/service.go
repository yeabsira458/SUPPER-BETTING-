package virtualsports

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// MatchPhase defines the lifecycle phase of a 90-second virtual sports match
type MatchPhase string

const (
	PhaseBetting    MatchPhase = "BETTING"    // 45 seconds: Odds visible, bets accepted
	PhaseSimulating MatchPhase = "SIMULATING" // 45 seconds: Live 2D pitch animation & ticks (0'-90')
	PhaseSettled    MatchPhase = "SETTLED"    // 5 seconds: Winnings credited, round archived
)

// PitchAction defines the current live 2D radar match action
type PitchAction string

const (
	ActionPass      PitchAction = "PASS"
	ActionAttack    PitchAction = "ATTACK"
	ActionCorner    PitchAction = "CORNER"
	ActionShot      PitchAction = "SHOT"
	ActionSave      PitchAction = "SAVE"
	ActionGoal      PitchAction = "GOAL"
	ActionCard      PitchAction = "YELLOW_CARD"
	ActionKickoff   PitchAction = "KICKOFF"
	ActionFullTime  PitchAction = "FULL_TIME"
)

// VirtualMatchState represents the live state streamed to frontend 2D trackers
type VirtualMatchState struct {
	ID                 string          `json:"id"`
	HomeTeam           TeamProfile     `json:"home_team"`
	AwayTeam           TeamProfile     `json:"away_team"`
	Phase              MatchPhase      `json:"phase"`
	PhaseTimeRemaining int             `json:"phase_time_remaining"` // In seconds
	Minute             int             `json:"minute"`               // 0 to 90
	HomeScore          int             `json:"home_score"`
	AwayScore          int             `json:"away_score"`
	BallX              float64         `json:"ball_x"`               // Pitch coordinates: 0.0 - 100.0
	BallY              float64         `json:"ball_y"`               // Pitch coordinates: 0.0 - 60.0
	Possession         string          `json:"possession"`           // "home" or "away"
	LastAction         PitchAction     `json:"last_action"`
	Commentary         string          `json:"commentary"`
	Odds               VirtualMatchOdds `json:"odds"`
	RecentEvents       []MatchTimeline `json:"recent_events"`
}

type TeamProfile struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	ShortName string  `json:"short_name"`
	Attack    float64 `json:"attack"`
	Defense   float64 `json:"defense"`
}

type VirtualMatchOdds struct {
	HomeWin   decimal.Decimal `json:"home_win"`   // 1
	Draw      decimal.Decimal `json:"draw"`       // X
	AwayWin   decimal.Decimal `json:"away_win"`   // 2
	Over25    decimal.Decimal `json:"over_25"`    // Total goals > 2.5
	Under25   decimal.Decimal `json:"under_25"`   // Total goals < 2.5
	BothScore decimal.Decimal `json:"both_score"` // GG
	NoGoal    decimal.Decimal `json:"no_goal"`    // NG
}

type MatchTimeline struct {
	Minute     int         `json:"minute"`
	Team       string      `json:"team"`
	Action     PitchAction `json:"action"`
	Commentary string      `json:"commentary"`
}

// VirtualEngine manages the 90-second perpetual Poisson loop
type VirtualEngine struct {
	mu           sync.RWMutex
	currentMatch *VirtualMatchState
	history      []*VirtualMatchState
	scheduled    []MatchTimeline
	broadcastFn  func(state *VirtualMatchState)
	settleFn     func(match *VirtualMatchState)
	rng          *rand.Rand
	teams        []TeamProfile
}

func NewVirtualEngine(
	broadcastFn func(state *VirtualMatchState),
	settleFn func(match *VirtualMatchState),
) *VirtualEngine {
	e := &VirtualEngine{
		broadcastFn: broadcastFn,
		settleFn:    settleFn,
		rng:         rand.New(rand.NewSource(time.Now().UnixNano())),
		history:     make([]*VirtualMatchState, 0),
		teams: []TeamProfile{
			{ID: "arsenal", Name: "Arsenal", ShortName: "ARS", Attack: 1.85, Defense: 1.05},
			{ID: "chelsea", Name: "Chelsea", ShortName: "CHE", Attack: 1.55, Defense: 1.20},
			{ID: "man_city", Name: "Manchester City", ShortName: "MCI", Attack: 2.20, Defense: 0.90},
			{ID: "liverpool", Name: "Liverpool", ShortName: "LIV", Attack: 2.05, Defense: 1.00},
			{ID: "real_madrid", Name: "Real Madrid", ShortName: "RMA", Attack: 2.15, Defense: 0.95},
			{ID: "barcelona", Name: "Barcelona", ShortName: "BAR", Attack: 1.95, Defense: 1.15},
			{ID: "bayern", Name: "Bayern Munich", ShortName: "BAY", Attack: 2.10, Defense: 1.05},
			{ID: "psg", Name: "Paris Saint-Germain", ShortName: "PSG", Attack: 1.90, Defense: 1.25},
		},
	}

	e.currentMatch = e.generateNewMatch()
	return e
}

// StartLoop begins the 90-second perpetual cycle:
// 45s (Betting) -> 45s (Simulating 90 match mins) -> 5s (Settled)
func (e *VirtualEngine) StartLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	log.Printf("[VirtualSportsEngine] perpetual 90-second match cycle loop started")

	for {
		select {
		case <-ctx.Done():
			log.Printf("[VirtualSportsEngine] perpetual cycle stopped")
			return
		case <-ticker.C:
			e.tick()
		}
	}
}

func (e *VirtualEngine) tick() {
	e.mu.Lock()
	defer e.mu.Unlock()

	match := e.currentMatch
	if match == nil {
		match = e.generateNewMatch()
		e.currentMatch = match
	}

	match.PhaseTimeRemaining--

	switch match.Phase {
	case PhaseBetting:
		// Ball slowly idling around center circle during pre-match warmup
		match.BallX = 50.0 + (e.rng.Float64()-0.5)*8.0
		match.BallY = 30.0 + (e.rng.Float64()-0.5)*6.0
		match.LastAction = ActionKickoff
		match.Commentary = fmt.Sprintf("Pre-match betting open: %s vs %s. Kickoff in %ds.",
			match.HomeTeam.Name, match.AwayTeam.Name, match.PhaseTimeRemaining)

		if match.PhaseTimeRemaining <= 0 {
			// Transition to SIMULATING (45 real seconds = 90 match minutes)
			match.Phase = PhaseSimulating
			match.PhaseTimeRemaining = 45
			match.Minute = 0
			match.HomeScore = 0
			match.AwayScore = 0
			match.Commentary = "Referee blows whistle. Kickoff!"
			e.scheduleMatchTimeline(match)
		}

	case PhaseSimulating:
		// Advance 2 match minutes per real second (45 seconds = 90 minutes)
		match.Minute += 2
		if match.Minute > 90 {
			match.Minute = 90
		}

		// Update 2D pitch coordinates & evaluate scheduled timeline events
		e.advanceSimulationTick(match)

		if match.PhaseTimeRemaining <= 0 || match.Minute >= 90 {
			// Transition to SETTLED
			match.Phase = PhaseSettled
			match.PhaseTimeRemaining = 5
			match.LastAction = ActionFullTime
			match.Commentary = fmt.Sprintf("Full Time! Final Score: %s %d - %d %s",
				match.HomeTeam.Name, match.HomeScore, match.AwayScore, match.AwayTeam.Name)

			// Archive in history
			archived := *match
			e.history = append([]*VirtualMatchState{&archived}, e.history...)
			if len(e.history) > 20 {
				e.history = e.history[:20]
			}

			// Trigger automated bet settlement
			if e.settleFn != nil {
				go e.settleFn(&archived)
			}
		}

	case PhaseSettled:
		match.Commentary = fmt.Sprintf("Match resolved (%d - %d). Loading next fixture in %ds...",
			match.HomeScore, match.AwayScore, match.PhaseTimeRemaining)

		if match.PhaseTimeRemaining <= 0 {
			// Begin fresh match cycle
			e.currentMatch = e.generateNewMatch()
		}
	}

	if e.broadcastFn != nil {
		e.broadcastFn(match)
	}
}

// advanceSimulationTick models pitch positioning and timeline events
func (e *VirtualEngine) advanceSimulationTick(match *VirtualMatchState) {
	// Check for any scheduled events at this minute
	var currentEvent *MatchTimeline
	remainingScheduled := make([]MatchTimeline, 0)
	for _, ev := range e.scheduled {
		if ev.Minute <= match.Minute && currentEvent == nil {
			currentEvent = &ev
		} else {
			remainingScheduled = append(remainingScheduled, ev)
		}
	}
	e.scheduled = remainingScheduled

	if currentEvent != nil {
		match.LastAction = currentEvent.Action
		match.Commentary = currentEvent.Commentary
		match.RecentEvents = append([]MatchTimeline{*currentEvent}, match.RecentEvents...)

		if currentEvent.Action == ActionGoal {
			if currentEvent.Team == "home" {
				match.HomeScore++
				match.BallX = 95.0
				match.BallY = 30.0
				match.Possession = "home"
			} else {
				match.AwayScore++
				match.BallX = 5.0
				match.BallY = 30.0
				match.Possession = "away"
			}
			return
		}
	}

	// Normal dynamic ball movement across the 2D pitch (100x60)
	if e.rng.Float64() < 0.5 {
		match.Possession = "home"
		// Home attacking right towards 100
		match.BallX = 35.0 + e.rng.Float64()*55.0
		match.BallY = 10.0 + e.rng.Float64()*40.0
	} else {
		match.Possession = "away"
		// Away attacking left towards 0
		match.BallX = 10.0 + e.rng.Float64()*55.0
		match.BallY = 10.0 + e.rng.Float64()*40.0
	}

	actions := []PitchAction{ActionPass, ActionAttack, ActionShot, ActionCorner, ActionSave}
	match.LastAction = actions[e.rng.Intn(len(actions))]
	match.Commentary = fmt.Sprintf("%d' [%s] %s in possession on the attack",
		match.Minute, match.Possession, match.teamName(match.Possession))
}

func (e *VirtualEngine) teamName(possession string) string {
	if possession == "home" {
		return e.currentMatch.HomeTeam.Name
	}
	return e.currentMatch.AwayTeam.Name
}

// scheduleMatchTimeline computes Poisson goals and schedules event minutes
func (e *VirtualEngine) scheduleMatchTimeline(match *VirtualMatchState) {
	// Bivariate Poisson Expected Goals
	lambdaHome := 1.35 * (match.HomeTeam.Attack / match.AwayTeam.Defense)
	lambdaAway := 1.10 * (match.AwayTeam.Attack / match.HomeTeam.Defense)

	totalHomeGoals := poissonRandom(e.rng, lambdaHome)
	totalAwayGoals := poissonRandom(e.rng, lambdaAway)

	e.scheduled = make([]MatchTimeline, 0)

	// Distribute goals across 90 match minutes
	for i := 0; i < totalHomeGoals; i++ {
		min := 5 + e.rng.Intn(82)
		e.scheduled = append(e.scheduled, MatchTimeline{
			Minute: min,
			Team:   "home",
			Action: ActionGoal,
			Commentary: fmt.Sprintf("⚽ GOAL! %s score with a brilliant strike into the top corner! (%d')",
				match.HomeTeam.Name, min),
		})
	}

	for i := 0; i < totalAwayGoals; i++ {
		min := 5 + e.rng.Intn(82)
		e.scheduled = append(e.scheduled, MatchTimeline{
			Minute: min,
			Team:   "away",
			Action: ActionGoal,
			Commentary: fmt.Sprintf("⚽ GOAL! %s equalize on a fast-break counter-attack! (%d')",
				match.AwayTeam.Name, min),
		})
	}

	// Add random yellow cards and near-miss shots
	e.scheduled = append(e.scheduled, MatchTimeline{
		Minute:     20 + e.rng.Intn(20),
		Team:       "away",
		Action:     ActionCard,
		Commentary: fmt.Sprintf("🟨 Tactical foul by %s — Yellow card issued", match.AwayTeam.Name),
	})
	e.scheduled = append(e.scheduled, MatchTimeline{
		Minute:     55 + e.rng.Intn(25),
		Team:       "home",
		Action:     ActionShot,
		Commentary: fmt.Sprintf("🧤 Stunning fingertip save denies %s a certain goal!", match.HomeTeam.Name),
	})
}

// generateNewMatch picks two random distinct teams and computes Poisson market odds
func (e *VirtualEngine) generateNewMatch() *VirtualMatchState {
	i := e.rng.Intn(len(e.teams))
	j := (i + 1 + e.rng.Intn(len(e.teams)-1)) % len(e.teams)

	home := e.teams[i]
	away := e.teams[j]

	odds := e.calculatePoissonOdds(home, away)

	return &VirtualMatchState{
		ID:                 fmt.Sprintf("vmatch_%d", time.Now().Unix()),
		HomeTeam:           home,
		AwayTeam:           away,
		Phase:              PhaseBetting,
		PhaseTimeRemaining: 45,
		Minute:             0,
		HomeScore:          0,
		AwayScore:          0,
		BallX:              50.0,
		BallY:              30.0,
		Possession:         "home",
		LastAction:         ActionKickoff,
		Commentary:         fmt.Sprintf("New fixture announced: %s vs %s. 45s betting window active.", home.Name, away.Name),
		Odds:               odds,
		RecentEvents:       make([]MatchTimeline, 0),
	}
}

// calculatePoissonOdds computes fair 1X2, Over/Under 2.5, and GG/NG lines
func (e *VirtualEngine) calculatePoissonOdds(home, away TeamProfile) VirtualMatchOdds {
	lambdaHome := 1.35 * (home.Attack / away.Defense)
	lambdaAway := 1.10 * (away.Attack / home.Defense)

	var pHome, pDraw, pAway, pOver25, pBothScore float64

	for h := 0; h <= 6; h++ {
		for a := 0; a <= 6; a++ {
			prob := poissonProb(lambdaHome, h) * poissonProb(lambdaAway, a)
			if h > a {
				pHome += prob
			} else if h == a {
				pDraw += prob
			} else {
				pAway += prob
			}
			if (h + a) > 2 {
				pOver25 += prob
			}
			if h > 0 && a > 0 {
				pBothScore += prob
			}
		}
	}

	margin := 1.06 // 6% bookmaker margin
	toOdds := func(p float64) decimal.Decimal {
		if p <= 0.05 {
			return decimal.NewFromFloat(15.00)
		}
		dec := margin / p
		if dec < 1.10 {
			dec = 1.10
		}
		return decimal.NewFromFloat(math.Round(dec*100) / 100.0)
	}

	return VirtualMatchOdds{
		HomeWin:   toOdds(pHome),
		Draw:      toOdds(pDraw),
		AwayWin:   toOdds(pAway),
		Over25:    toOdds(pOver25),
		Under25:   toOdds(1.0 - pOver25),
		BothScore: toOdds(pBothScore),
		NoGoal:    toOdds(1.0 - pBothScore),
	}
}

// GetCurrentMatch returns thread-safe copy of active match
func (e *VirtualEngine) GetCurrentMatch() *VirtualMatchState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.currentMatch == nil {
		return nil
	}
	cpy := *e.currentMatch
	return &cpy
}

// GetHistory returns thread-safe list of past settled matches
func (e *VirtualEngine) GetHistory() []*VirtualMatchState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	res := make([]*VirtualMatchState, len(e.history))
	copy(res, e.history)
	return res
}

// poissonRandom implements Knuth's algorithm for generating Poisson variables
func poissonRandom(r *rand.Rand, lambda float64) int {
	L := math.Exp(-lambda)
	k := 0
	p := 1.0
	for p > L {
		k++
		p *= r.Float64()
	}
	return k - 1
}

// poissonProb calculates P(X = k) under Poisson distribution
func poissonProb(lambda float64, k int) float64 {
	return (math.Pow(lambda, float64(k)) * math.Exp(-lambda)) / float64(factorial(k))
}

func factorial(n int) int {
	if n <= 1 {
		return 1
	}
	f := 1
	for i := 2; i <= n; i++ {
		f *= i
	}
	return f
}
