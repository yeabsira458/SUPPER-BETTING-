package games

import (
	"context"
	"fmt"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/google/uuid"
)

// walletMovement builds a standard wallet.Movement for a crash bet debit/refund.
func walletMovement(betID uuid.UUID) wallet.Movement {
	return wallet.Movement{
		Type:          domain.TransactionTypeBetPlaced,
		ReferenceID:   &betID,
		ReferenceType: "CRASH_BET",
		Description:   "crash game bet",
	}
}

// handlePlaceBet processes bet requests in the manager goroutine
func (e *CrashGameEngine) handlePlaceBet(req BetRequest) {
	e.mu.RLock()
	game := e.currentGame
	e.mu.RUnlock()

	// Bets are only accepted during the WAITING phase (before the multiplier
	// starts rising). Once the round is RUNNING the market is closed.
	if game == nil || game.Status != domain.GameStatusWaiting {
		req.Resp <- fmt.Errorf("betting is closed — wait for the next round")
		return
	}

	bet := &domain.GameBet{
		ID:       uuid.New(),
		GameID:   game.ID,
		UserID:   req.UserID,
		Amount:   req.Amount,
		Status:   domain.GameBetStatusActive,
		PlacedAt: time.Now(),
	}

	// Route wallet debit through walletService when available (atomic, with
	// balance_before/after audit trail).  Fall back to the legacy
	// CreateBetWithWalletUpdate path when walletService is nil.
	if e.walletService != nil {
		betIDRef := bet.ID
		_, err := e.walletService.Debit(context.Background(), req.UserID, req.Amount, walletMovement(betIDRef))
		if err != nil {
			req.Resp <- fmt.Errorf("debit stake: %w", err)
			return
		}
		if err := e.betRepo.Create(context.Background(), bet); err != nil {
			// Best-effort refund on insert failure.
			_, _ = e.walletService.Credit(context.Background(), req.UserID, req.Amount, walletMovement(betIDRef))
			req.Resp <- fmt.Errorf("persist bet: %w", err)
			return
		}
	} else {
		_, err := e.betRepo.CreateBetWithWalletUpdate(context.Background(), bet, req.UserID, req.Amount)
		if err != nil {
			req.Resp <- fmt.Errorf("failed to place bet: %w", err)
			return
		}
	}

	// Set auto-cashout target if requested.
	if req.AutoCashoutAt != nil {
		bet.CashoutAt = req.AutoCashoutAt
		_ = e.betRepo.UpdateCashout(context.Background(), bet.ID, *req.AutoCashoutAt, req.Amount)
	}

	req.Resp <- nil
}

// handleCashout processes cashout requests in the manager goroutine
func (e *CrashGameEngine) handleCashout(req CashoutRequest) {
	e.mu.RLock()
	game := e.currentGame
	e.mu.RUnlock()

	if game == nil {
		req.Resp <- &CashoutResponse{
			Success: false,
			Message: "No active game",
		}
		return
	}

	currentOdds := e.getCurrentOdds()
	bet, err := e.betRepo.GetByID(context.Background(), req.BetID)
	if err != nil {
		req.Resp <- &CashoutResponse{
			Success: false,
			Message: "Bet not found",
		}
		return
	}

	payout := bet.Amount.Mul(currentOdds)

	success, err := e.betRepo.AtomicCashout(context.Background(), req.BetID, currentOdds, payout)
	if err != nil {
		req.Resp <- &CashoutResponse{
			Success: false,
			Message: "Database error during cashout",
		}
		return
	}

	if !success {
		req.Resp <- &CashoutResponse{
			Success: false,
			Message: "Bet already cashed out or not found",
		}
		return
	}

	req.Resp <- &CashoutResponse{
		Success:     true,
		Message:     "Cashout processed",
		CashoutOdds: currentOdds,
		Payout:      payout,
	}
}

// handleCommand processes command messages in the manager goroutine
func (e *CrashGameEngine) handleCommand(cmd string) {
	switch cmd {
	case "START":
		e.startGameInternal()
	case "CRASH":
		e.crashGameInternal()
	case "STOP":
		e.stopGameInternal()
	}
}
