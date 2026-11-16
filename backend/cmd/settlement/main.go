package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/betting-platform/internal/core/domain"
	"github.com/betting-platform/internal/core/usecase/tax"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/config"
	"github.com/betting-platform/internal/infrastructure/database"
	settlementhttp "github.com/betting-platform/internal/infrastructure/http"
	"github.com/betting-platform/internal/infrastructure/http/health"
	"github.com/betting-platform/internal/infrastructure/http/middleware"
	"github.com/betting-platform/internal/infrastructure/logging"
	"github.com/betting-platform/internal/infrastructure/metrics"
	"github.com/betting-platform/internal/infrastructure/ratelimit"
	"github.com/betting-platform/internal/infrastructure/server"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/shopspring/decimal"
)

func main() {
	cfg, err := config.LoadFromFile(".env")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	logger := logging.Setup(cfg.Logging.Level, cfg.Logging.Format)
	logger.Info("starting settlement", "env", cfg.Service.Environment)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize database
	db, err := database.NewPostgresConnection(database.Config{
		Host:            cfg.Database.Host,
		Port:            cfg.Database.Port,
		User:            cfg.Database.User,
		Password:        cfg.Database.Password,
		DBName:          cfg.Database.Name,
		SSLMode:         cfg.Database.SSLMode,
		MaxOpenConns:    cfg.Database.MaxOpenConns,
		MaxIdleConns:    cfg.Database.MaxIdleConns,
		ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
	})
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// Initialize wallet & tax services
	walletService := wallet.New(db)
	taxEngine, err := tax.Default()
	if err != nil {
		logger.Warn("tax engine fallback to default", "error", err)
	}

	// Initialize MaxMind provider (optional)
	geoProvider, err := middleware.NewMaxMindProvider(middleware.DefaultDBPath())
	if err != nil {
		logger.Warn("failed to load maxmind database", "error", err)
	}

	r := mux.NewRouter()

	// Initialize metrics
	rec := metrics.New("settlement")
	rec.RegisterRoutes(r)

	// Apply middleware stack
	r.Use(middleware.RequestID)
	r.Use(middleware.Recovery)
	r.Use(middleware.Logging)
	r.Use(middleware.CORS(cfg.Security))
	r.Use(rec.Middleware)
	r.Use(middleware.Geolocation(middleware.GeoConfig{
		Provider: geoProvider,
		Allowed:  cfg.Tenant.AllowedCountries,
	}))

	// Use Redis-backed rate limiter
	rateLimitConfig := &ratelimit.Config{
		IPRequestsPerWindow:     cfg.Security.RateLimitRequests,
		IPWindow:                cfg.Security.RateLimitWindow,
		UserRequestsPerWindow:   cfg.Security.RateLimitRequests * 2,
		UserWindow:              cfg.Security.RateLimitWindow,
		GlobalRequestsPerWindow: cfg.Security.RateLimitRequests * 10,
		GlobalWindow:            cfg.Security.RateLimitWindow,
		RedisAddr:               cfg.Redis.Addr(),
		RedisPassword:           cfg.Redis.Password,
		RedisDB:                 0,
		UserPrefix:              "rate_limit:settlement:user:",
		IPPrefix:                "rate_limit:settlement:ip:",
		GlobalPrefix:            "rate_limit:settlement:global:",
	}

	redisRateLimiter, err := ratelimit.NewRedisLimiter(ctx, rateLimitConfig)
	if err != nil {
		logger.Error("failed to create Redis rate limiter", "error", err)
		os.Exit(1)
	}
	defer redisRateLimiter.Close()

	proxyValidator, err := middleware.NewDefaultProxyValidator([]string{})
	if err != nil {
		logger.Error("failed to create proxy validator", "error", err)
		os.Exit(1)
	}

	r.Use(middleware.RateLimitMiddleware(redisRateLimiter, rateLimitConfig, proxyValidator))

	// Health checks
	h := health.NewHandler("settlement", "dev")
	h.Register(&health.PostgresChecker{DB: db})
	h.RegisterRoutes(r)

	// Settlement handlers
	settlementhttp.NewSettlementHandler().RegisterRoutes(r)

	// Start asynchronous background bet settlement loop
	go runSettlementProcessor(ctx, db, walletService, taxEngine, logger)

	addr := fmt.Sprintf(":%d", cfg.Service.Port)
	if err := server.RunHTTP(ctx, addr, r, logger); err != nil {
		logger.Error("server terminated with error", "error", err)
		os.Exit(1)
	}
}

type pendingBetRow struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	CountryCode  string
	Stake        decimal.Decimal
	PotentialWin decimal.Decimal
}

// runSettlementProcessor settles finished matches, credits player wallets, and applies WHT taxes.
func runSettlementProcessor(
	ctx context.Context,
	db *sql.DB,
	walletSvc *wallet.Service,
	taxEng *tax.Engine,
	logger *slog.Logger,
) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	logger.Info("settlement processor worker started")

	for {
		select {
		case <-ctx.Done():
			logger.Info("settlement processor worker stopped")
			return
		case <-ticker.C:
			if db == nil || walletSvc == nil {
				continue
			}

			// 1. Query pending bets that are ready for resolution check
			query := `
				SELECT id, user_id, country_code, stake, potential_win
				FROM bets
				WHERE status = 'PENDING'
				LIMIT 25`

			rows, err := db.QueryContext(ctx, query)
			if err != nil {
				logger.Debug("error querying pending bets", "error", err)
				continue
			}

			var pendingBets []pendingBetRow
			for rows.Next() {
				var b pendingBetRow
				if err := rows.Scan(&b.ID, &b.UserID, &b.CountryCode, &b.Stake, &b.PotentialWin); err == nil {
					pendingBets = append(pendingBets, b)
				}
			}
			rows.Close()

			if len(pendingBets) == 0 {
				continue
			}

			// 2. Resolve each bet against its selections
			for _, bet := range pendingBets {
				selQuery := `SELECT id, status FROM bet_selections WHERE bet_id = $1`
				selRows, err := db.QueryContext(ctx, selQuery, bet.ID)
				if err != nil {
					continue
				}

				allWon := true
				anyLost := false
				selectionCount := 0

				for selRows.Next() {
					var selID uuid.UUID
					var selStatus string
					if err := selRows.Scan(&selID, &selStatus); err == nil {
						selectionCount++
						if selStatus == "LOST" {
							anyLost = true
							allWon = false
						} else if selStatus != "WON" {
							allWon = false
						}
					}
				}
				selRows.Close()

				// If selections are unfinished, continue to next bet
				if selectionCount == 0 || (!anyLost && !allWon) {
					continue
				}

				if anyLost {
					// Mark bet as LOST
					_, err := db.ExecContext(ctx, `UPDATE bets SET status = 'LOST', settled_at = NOW() WHERE id = $1`, bet.ID)
					if err == nil {
						logger.Info("bet settled as LOST", "bet_id", bet.ID)
					}
					continue
				}

				if allWon {
					// Bet is WON! Calculate Withholding Tax (20% BCLB standard)
					profit := bet.PotentialWin.Sub(bet.Stake)
					wht := decimal.Zero
					if profit.GreaterThan(decimal.Zero) {
						wht = profit.Mul(decimal.NewFromFloat(0.20)).Round(2)
					}
					netPayout := bet.PotentialWin.Sub(wht).Round(2)

					// Atomic double-entry wallet settlement
					tx, err := db.BeginTx(ctx, nil)
					if err != nil {
						logger.Error("failed to start settlement tx", "error", err)
						continue
					}

					// 1. Credit winnings to wallet
					_, err = walletSvc.ApplyTx(ctx, tx, wallet.Movement{
						UserID:        bet.UserID,
						Amount:        netPayout,
						Type:          domain.TransactionTypeBetWon,
						ReferenceID:   &bet.ID,
						ReferenceType: "BET",
						Description:   fmt.Sprintf("Winnings payout for bet %s (net of tax)", bet.ID),
						CountryCode:   bet.CountryCode,
					})
					if err != nil {
						_ = tx.Rollback()
						logger.Error("failed to credit wallet for bet", "bet_id", bet.ID, "error", err)
						continue
					}

					// 2. Mark bet as WON
					updateBetSQL := `
						UPDATE bets
						SET status = 'WON', actual_win = $2, tax_amount = $3, tax_paid = true, settled_at = NOW()
						WHERE id = $1`
					_, err = tx.ExecContext(ctx, updateBetSQL, bet.ID, netPayout, wht)
					if err != nil {
						_ = tx.Rollback()
						logger.Error("failed to update bet status", "bet_id", bet.ID, "error", err)
						continue
					}

					if err := tx.Commit(); err == nil {
						logger.Info("bet settled as WON with tax deduction",
							"bet_id", bet.ID,
							"gross_win", bet.PotentialWin,
							"wht_tax", wht,
							"net_payout", netPayout,
						)
					}
				}
			}
		}
	}
}
