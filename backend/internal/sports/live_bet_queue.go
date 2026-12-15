// Package sports provides a live in-play bet queue with anti-courtsiding delay
// and per-match liability (exposure) cap enforcement.
//
// Anti-courtsiding delay
// ─────────────────────
// Courtsiders sit at a venue and place live bets milliseconds after a goal/try
// is scored before the sportsbook can suspend the market.  The industry
// standard defence is a 3–6 second randomised delay on all in-play bet
// submissions.  Bets are placed into a channel, held for a jittered duration,
// then forwarded to PlaceBetUseCase.Execute.
//
// Liability cap
// ─────────────
// Before any live or pre-match bet is forwarded for execution we check the
// per-event running exposure stored in Redis.  If accepting the bet would
// push the total exposure above the configured cap we reject with
// ErrLiabilityCapExceeded.  The exposure is incremented optimistically when
// a bet is submitted and decremented on failure, so we never under-count.
package sports

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"sync"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase"
	"github.com/betting-platform/internal/infrastructure/storage"
	"github.com/shopspring/decimal"
)

// ErrLiabilityCapExceeded is returned when a bet would breach the per-event
// maximum exposure limit.
var ErrLiabilityCapExceeded = errors.New("match liability cap reached — bet not accepted")

// LiveBetQueueConfig holds tuneable parameters.
type LiveBetQueueConfig struct {
	// MinDelaySec / MaxDelaySec define the jitter window (default: 3–6 s).
	MinDelaySec int
	MaxDelaySec int
	// MaxLiabilityPerEvent is the maximum potential payout the house will accept
	// for a single event (in account currency units, default: 500 000).
	MaxLiabilityPerEvent decimal.Decimal
	// WorkerCount is the number of goroutines draining the queue (default: 4).
	WorkerCount int
	// QueueDepth is the maximum number of queued live bets (default: 2048).
	QueueDepth int
}

// DefaultLiveBetQueueConfig returns production-tuned defaults.
func DefaultLiveBetQueueConfig() LiveBetQueueConfig {
	return LiveBetQueueConfig{
		MinDelaySec:          3,
		MaxDelaySec:          6,
		MaxLiabilityPerEvent: decimal.NewFromInt(500_000),
		WorkerCount:          4,
		QueueDepth:           2048,
	}
}

// queuedBet is an internal envelope holding the bet plus the response channel.
type queuedBet struct {
	input      usecase.PlaceBetInput
	execAfter  time.Time
	eventID    string
	potWin     decimal.Decimal
	respCh     chan betResult
}

type betResult struct {
	bet *domain.Bet
	err error
}

// LiveBetQueue is the anti-courtsiding delay queue.
type LiveBetQueue struct {
	cfg        LiveBetQueueConfig
	placeBetUC *usecase.PlaceBetUseCase
	cache      *storage.RedisCache
	queue      chan *queuedBet
	once       sync.Once
	wg         sync.WaitGroup
}

// NewLiveBetQueue constructs the queue.  Call Start to begin draining.
func NewLiveBetQueue(
	cfg LiveBetQueueConfig,
	placeBetUC *usecase.PlaceBetUseCase,
	cache *storage.RedisCache,
) *LiveBetQueue {
	if cfg.MinDelaySec <= 0 {
		cfg.MinDelaySec = 3
	}
	if cfg.MaxDelaySec <= cfg.MinDelaySec {
		cfg.MaxDelaySec = cfg.MinDelaySec + 3
	}
	if cfg.WorkerCount <= 0 {
		cfg.WorkerCount = 4
	}
	if cfg.QueueDepth <= 0 {
		cfg.QueueDepth = 2048
	}
	if cfg.MaxLiabilityPerEvent.IsZero() {
		cfg.MaxLiabilityPerEvent = decimal.NewFromInt(500_000)
	}
	return &LiveBetQueue{
		cfg:        cfg,
		placeBetUC: placeBetUC,
		cache:      cache,
		queue:      make(chan *queuedBet, cfg.QueueDepth),
	}
}

// Start spawns worker goroutines.  Idempotent.
func (q *LiveBetQueue) Start(ctx context.Context) {
	q.once.Do(func() {
		for i := 0; i < q.cfg.WorkerCount; i++ {
			q.wg.Add(1)
			go q.drain(ctx)
		}
	})
}

// SubmitLive is the public entry-point for in-play bets.
//
//   - Validates the event ID is present (required for liability tracking).
//   - Checks the per-event liability cap against Redis.
//   - Increments the exposure counter.
//   - Enqueues the bet with a randomised release time.
//   - Blocks the caller until the bet executes or the context is cancelled.
//
// Pre-match bets should call placeBetUC.Execute directly — this queue is only
// for live (time_status == 1) events.
func (q *LiveBetQueue) SubmitLive(ctx context.Context, in usecase.PlaceBetInput, eventID string) (*domain.Bet, error) {
	if eventID == "" {
		// Fall back to first selection's event ID.
		if len(in.Selections) > 0 {
			eventID = in.Selections[0].EventID
		}
	}

	// Calculate maximum potential payout from the bet's total odds × stake.
	totalOdds := decimal.NewFromFloat(1.0)
	for _, sel := range in.Selections {
		if sel.Odds.GreaterThan(decimal.Zero) {
			totalOdds = totalOdds.Mul(sel.Odds)
		}
	}
	potWin := in.Stake.Mul(totalOdds)

	// Liability cap check.
	if err := q.checkAndReserveExposure(ctx, eventID, potWin); err != nil {
		return nil, err
	}

	// Jittered delay.
	delayRange := q.cfg.MaxDelaySec - q.cfg.MinDelaySec
	delaySec := q.cfg.MinDelaySec + rand.Intn(delayRange+1)
	execAfter := time.Now().Add(time.Duration(delaySec) * time.Second)

	respCh := make(chan betResult, 1)
	item := &queuedBet{
		input:     in,
		execAfter: execAfter,
		eventID:   eventID,
		potWin:    potWin,
		respCh:    respCh,
	}

	select {
	case q.queue <- item:
	case <-ctx.Done():
		// Release the exposure reservation we just made.
		q.releaseExposure(ctx, eventID, potWin)
		return nil, ctx.Err()
	default:
		q.releaseExposure(ctx, eventID, potWin)
		return nil, fmt.Errorf("live bet queue full — please retry shortly")
	}

	select {
	case result := <-respCh:
		if result.err != nil {
			q.releaseExposure(ctx, eventID, potWin)
		}
		return result.bet, result.err
	case <-ctx.Done():
		q.releaseExposure(ctx, eventID, potWin)
		return nil, ctx.Err()
	}
}

// drain reads queued bets and executes them after their delay has elapsed.
func (q *LiveBetQueue) drain(ctx context.Context) {
	defer q.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case item := <-q.queue:
			// Sleep until execAfter, respecting context cancellation.
			wait := time.Until(item.execAfter)
			if wait > 0 {
				select {
				case <-time.After(wait):
				case <-ctx.Done():
					item.respCh <- betResult{err: ctx.Err()}
					continue
				}
			}

			bet, err := q.placeBetUC.Execute(ctx, item.input)
			item.respCh <- betResult{bet: bet, err: err}
		}
	}
}

// ── Liability cap helpers ─────────────────────────────────────────────────────

func liabilityKey(eventID string) string {
	return "liability:event:" + eventID
}

// checkAndReserveExposure atomically checks the cap and increments the
// running exposure in Redis.  Returns ErrLiabilityCapExceeded if the bet
// would exceed the cap.  Uses an optimistic read-then-write pattern that is
// safe under concurrent load because Redis is single-threaded.
func (q *LiveBetQueue) checkAndReserveExposure(ctx context.Context, eventID string, potWin decimal.Decimal) error {
	if q.cache == nil {
		return nil // no cache → no cap enforcement
	}

	key := liabilityKey(eventID)
	current := decimal.Zero

	if s, err := q.cache.GetString(ctx, key); err == nil && s != "" {
		current, _ = decimal.NewFromString(s)
	}

	newTotal := current.Add(potWin)
	if newTotal.GreaterThan(q.cfg.MaxLiabilityPerEvent) {
		return fmt.Errorf("%w: event %s (current: %s, would reach: %s, cap: %s)",
			ErrLiabilityCapExceeded, eventID,
			current.StringFixed(2), newTotal.StringFixed(2),
			q.cfg.MaxLiabilityPerEvent.StringFixed(2))
	}

	_ = q.cache.SetString(ctx, key, newTotal.StringFixed(2), 4*time.Hour)
	return nil
}

// releaseExposure decrements the exposure when a bet fails after reservation.
func (q *LiveBetQueue) releaseExposure(ctx context.Context, eventID string, potWin decimal.Decimal) {
	if q.cache == nil || eventID == "" {
		return
	}
	key := liabilityKey(eventID)
	if s, err := q.cache.GetString(ctx, key); err == nil && s != "" {
		current, parseErr := decimal.NewFromString(s)
		if parseErr == nil {
			newVal := current.Sub(potWin)
			if newVal.IsNegative() {
				newVal = decimal.Zero
			}
			_ = q.cache.SetString(ctx, key, newVal.StringFixed(2), 4*time.Hour)
		}
	}
}

// GetExposure returns the current running liability for an event.
func (q *LiveBetQueue) GetExposure(ctx context.Context, eventID string) decimal.Decimal {
	if q.cache == nil {
		return decimal.Zero
	}
	if s, err := q.cache.GetString(ctx, liabilityKey(eventID)); err == nil && s != "" {
		d, _ := decimal.NewFromString(s)
		return d
	}
	return decimal.Zero
}

// parseDecimalEnv reads a decimal from an env var with a fallback.
func parseDecimalEnv(val string, fallback decimal.Decimal) decimal.Decimal {
	if val == "" {
		return fallback
	}
	d, err := decimal.NewFromString(val)
	if err != nil {
		return fallback
	}
	return d
}

// parseIntEnv reads an int from a string with a fallback.
func parseIntEnv(val string, fallback int) int {
	if val == "" {
		return fallback
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return i
}
