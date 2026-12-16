package games

// crash_fairness.go — provably-fair seed reveal and bet-phase gate.
//
// Two responsibilities:
//
//  1. RevealServerSeed: called by crashGameInternal after a round ends.
//     Writes the server_seed field to the games row (until then it is an
//     empty string in the DB; only server_seed_hash is public).  Players can
//     then hash the revealed seed and compare against the hash committed
//     before the round to verify the crash point was not manipulated.
//
//  2. BettingPhaseGuard: returns true only during the WAITING phase.
//     Used by handlePlaceBet to enforce the rule that bets must be placed
//     before the multiplier starts rising.

import (
	"context"
	"log"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/google/uuid"
)

// RevealServerSeed writes the server_seed to the game record after the round
// has crashed, making the provably-fair commitment verifiable by players.
func (e *CrashGameEngine) RevealServerSeed(ctx context.Context, gameID uuid.UUID, serverSeed string) {
	if e.gameRepo == nil {
		return
	}
	// Use the extended interface if the repository supports it.
	if repo, ok := e.gameRepo.(GameRepositoryWithReveal); ok {
		if err := repo.RevealServerSeed(ctx, gameID, serverSeed); err != nil {
			log.Printf("[CrashGame] RevealServerSeed %s: %v", gameID, err)
		}
	}
}

// BettingPhaseOpen returns true if the engine is in the WAITING phase and
// is therefore accepting new bets.  Bets placed after the multiplier starts
// rising (RUNNING) are rejected.
func (e *CrashGameEngine) BettingPhaseOpen() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	// No active game means we are between rounds (also open for pre-round bets).
	if e.currentGame == nil {
		return true
	}
	return e.currentGame.Status == domain.GameStatusWaiting
}

// NextRoundInfo returns the commitment (server_seed_hash) for the upcoming
// round so the frontend can display it before the multiplier starts.
// Returns empty strings when no game is queued.
func (e *CrashGameEngine) NextRoundInfo() (serverSeedHash string, roundNumber int64) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.currentGame == nil {
		return "", e.roundNumber + 1
	}
	return e.currentGame.ServerSeedHash, e.roundNumber
}

// VerifyCrashRound is the /verify endpoint handler helper.  It recomputes the
// crash point from the revealed server seed and returns whether it matches the
// value stored on the game record.
func (e *CrashGameEngine) VerifyCrashRound(ctx context.Context, gameID uuid.UUID) (*FairnessVerification, error) {
	game, err := e.gameRepo.GetByID(ctx, gameID)
	if err != nil {
		return nil, err
	}

	if game.ServerSeed == "" {
		return &FairnessVerification{
			GameID:     gameID,
			IsVerified: false,
			Hash:       game.ServerSeedHash,
		}, nil
	}

	computed := e.fairService.CalculateCrashPoint(game.ServerSeed, game.ClientSeed, game.RoundNumber)
	isVerified := computed.Equal(game.CrashPoint)

	var crashedAt time.Time
	if game.CrashedAt != nil {
		crashedAt = *game.CrashedAt
	}

	return &FairnessVerification{
		GameID:     gameID,
		Seed:       game.ServerSeed,
		Hash:       game.ServerSeedHash,
		ServerSeed: game.ServerSeed,
		ClientSeed: game.ClientSeed,
		IsVerified: isVerified,
		VerifiedAt: crashedAt,
	}, nil
}

// GameRepository extension — RevealServerSeed is the new method needed.
// It is added to the GameRepository interface here to keep the interface and
// its implementations in sync without touching crash_core_types.go.
// The postgres implementation is in game_repository.go.
type GameRepositoryWithReveal interface {
	GameRepository
	RevealServerSeed(ctx context.Context, gameID uuid.UUID, serverSeed string) error
}
