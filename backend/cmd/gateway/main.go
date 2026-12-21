package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/betting-platform/internal/casino"
	"github.com/betting-platform/internal/core/usecase"
	"github.com/betting-platform/internal/core/usecase/tax"
	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/auth"
	"github.com/betting-platform/internal/infrastructure/config"
	"github.com/betting-platform/internal/infrastructure/database"
	gatewayhttp "github.com/betting-platform/internal/infrastructure/http"
	"github.com/betting-platform/internal/infrastructure/http/health"
	"github.com/betting-platform/internal/infrastructure/http/middleware"
	"github.com/betting-platform/internal/infrastructure/logging"
	"github.com/betting-platform/internal/infrastructure/metrics"
	"github.com/betting-platform/internal/infrastructure/ratelimit"
	"github.com/betting-platform/internal/infrastructure/repository/postgres"
	"github.com/betting-platform/internal/infrastructure/server"
	"github.com/betting-platform/internal/infrastructure/storage"
	"github.com/betting-platform/internal/infrastructure/tracing"
	"github.com/betting-platform/internal/odds/ingestion"
	"github.com/betting-platform/internal/payments"
	"github.com/betting-platform/internal/settlement"
	"github.com/betting-platform/internal/sports"
	"github.com/betting-platform/internal/virtualsports"
	"github.com/gorilla/mux"
)

func main() {
	cfg, err := config.LoadFromFile(".env")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	logger := logging.Setup(cfg.Logging.Level, cfg.Logging.Format)
	logger.Info("starting gateway", "env", cfg.Service.Environment)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize OpenTelemetry tracing (optional — degrades gracefully)
	tracerCfg := tracing.DefaultConfig("gateway")
	cleanup, err := tracing.InitTracer(ctx, tracerCfg)
	if err != nil {
		logger.Warn("tracing unavailable, continuing without telemetry", "error", err)
		cleanup = func() {}
	}
	defer cleanup()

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
		logger.Warn("database connection deferred or failed", "error", err)
	} else {
		defer db.Close()
	}
	// Initialize Redis cache (with resilient fallback if Redis is offline)
	redisCache := storage.NewRedisCacheWithFallback(storage.RedisConfig{
		Host:     cfg.Redis.Host,
		Port:     fmt.Sprintf("%d", cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	defer redisCache.Close()

	// Initialize MaxMind GeoIP provider (optional)
	geoProvider, err := middleware.NewMaxMindProvider(middleware.DefaultDBPath())
	if err != nil {
		logger.Warn("failed to load maxmind database", "error", err)
	}

	// Initialize Redis rate limiter
	rateLimiterConfig := ratelimit.DefaultConfig()
	rateLimiterConfig.RedisAddr = cfg.Redis.Addr()
	rateLimiterConfig.RedisPassword = cfg.Redis.Password
	rateLimiterConfig.RedisDB = cfg.Redis.DB

	// Initialize Redis rate limiter (optional — falls back to no-op when Redis unavailable)
	rateLimiter, err := ratelimit.NewRedisLimiter(ctx, rateLimiterConfig)
	if err != nil {
		logger.Warn("Redis rate limiter unavailable, running without rate limiting", "error", err)
		rateLimiter = nil
	} else {
		defer rateLimiter.Close()
	}

	// Core domain services
	var (
		userRepo   *postgres.UserRepository
		walletRepo *postgres.WalletRepository
		betRepo    *postgres.BetRepository
		walletSvc  *wallet.Service
		taxEng     *tax.Engine
		placeBetUC *usecase.PlaceBetUseCase
	)

	if db != nil {
		userRepo = postgres.NewUserRepository(db)
		walletRepo = postgres.NewWalletRepository(db)
		betRepo = postgres.NewBetRepository(db)
		walletSvc = wallet.New(db)
		taxEng, _ = tax.Default()
		placeBetUC = usecase.NewPlaceBetUseCase(betRepo, walletSvc, userRepo, taxEng)
	}

	// ── Payment services ──────────────────────────────────────────────────────
	paymentCfg := payments.LoadConfig()
	var (
		mpesaRepo         *postgres.MPesaDepositRepository
		fwRepo            *postgres.FlutterwaveDepositRepository
		depositSvc        *payments.DepositService
		withdrawalSvc     *payments.WithdrawalService
		paymentsProviders map[string]payments.Provider
	)
	if db != nil && walletSvc != nil {
		mpesaRepo = postgres.NewMPesaDepositRepository(db)
		fwRepo = postgres.NewFlutterwaveDepositRepository(db)
		depositSvc, withdrawalSvc, paymentsProviders = payments.BuildAll(
			paymentCfg, db, walletSvc, mpesaRepo, fwRepo,
		)
	}

	jwtSecret := cfg.JWT.Secret
	if jwtSecret == "" {
		jwtSecret = "dev-secret-key-change-in-production"
	}
	jwtService := auth.NewJWTService(jwtSecret, "betting-platform", 24, 168)

	r := mux.NewRouter()

	rec := metrics.New("gateway")
	rec.RegisterRoutes(r)

	// Apply middleware stack
	r.Use(tracing.HTTPMiddleware("gateway"))
	r.Use(middleware.RequestID)
	r.Use(middleware.Recovery)
	r.Use(middleware.Logging)
	r.Use(middleware.CORS(cfg.Security))
	r.Use(rec.Middleware)
	r.Use(middleware.Geolocation(middleware.GeoConfig{
		Provider: geoProvider,
		Allowed:  cfg.Tenant.AllowedCountries,
	}))

	// Apply Redis rate limiter middleware
	if rateLimiter != nil {
		r.Use(rateLimiter.HTTPMiddleware())
	}

	h := health.NewHandler("gateway", "dev")
	if db != nil {
		h.Register(&health.PostgresChecker{DB: db})
	}
	h.RegisterRoutes(r)

	// Initialize Virtual Sports Engine (90-second Poisson cycle).
	// settleFn is called when each match reaches SETTLED phase; it resolves
	// all PENDING bets on that virtual match against the final score.
	virtualEngine := virtualsports.NewVirtualEngine(
		func(state *virtualsports.VirtualMatchState) {
			// Broadcast match state over WebSocket (wsHub not yet constructed here;
			// we set the broadcast function after wsHub is built below).
		},
		func(match *virtualsports.VirtualMatchState) {
			// Settle all PENDING bets whose event_id matches this virtual match.
			if db == nil || walletSvc == nil {
				return
			}
			virtualsports.SettleVirtualBets(context.Background(), db, walletSvc, taxEng, match)
		},
	)
	go virtualEngine.StartLoop(ctx)

	// Initialize WebSocket Hub (NATS JetStream subscriber + 100ms Crash game ticker)
	wsHub := gatewayhttp.NewWSHub()
	wsHub.Start(ctx, cfg.NATS.URL)

	// Initialize Live Odds Ingestion Worker (Polls The Odds API / multi-league generator, applies 5% vig, persists to Redis 7, emits to NATS JetStream)
	oddsWorker := ingestion.NewLiveOddsWorker(ingestion.IngestionConfig{
		OddsAPIKey:   os.Getenv("ODDS_API_KEY"),
		PollInterval: 5 * time.Second,
		HouseMargin:  0.05,
		NatsURL:      cfg.NATS.URL,
	}, redisCache)
	if db != nil {
		oddsWorker.SetDB(db) // enables match/market persistence to PostgreSQL
	}
	oddsWorker.SetOnUpdate(func(ev ingestion.OddsUpdateEvent) {
		wsHub.Broadcast(map[string]any{
			"type": "odds_update",
			"data": ev,
		})
	})
	oddsWorker.Start(ctx)
	defer oddsWorker.Stop()

	// ── Casino game engine ────────────────────────────────────────────────────
	var casinoEngine *casino.Engine
	if db != nil && walletSvc != nil {
		casinoEngine = casino.New(db, walletSvc)
	}

	// ── Settlement worker ────────────────────────────────────────────────────
	settlementCfg := settlement.DefaultConfig(os.Getenv("ODDS_API_KEY"), cfg.Tenant.DefaultCountry)
	settlementWorker := settlement.NewSettlementWorker(settlementCfg, db, walletSvc, taxEng, redisCache)
	settlementWorker.Start(ctx)
	defer settlementWorker.Stop()

	// ── Live in-play bet queue (anti-courtsiding + liability cap) ─────────────
	liveBetQueueCfg := sports.DefaultLiveBetQueueConfig()
	var liveBetQueue *sports.LiveBetQueue
	if placeBetUC != nil {
		liveBetQueue = sports.NewLiveBetQueue(liveBetQueueCfg, placeBetUC, redisCache)
		liveBetQueue.Start(ctx)
	}

	// Register full Gateway HTTP handlers
	gatewayHandler := gatewayhttp.NewGatewayHandler(gatewayhttp.GatewayConfig{
		DB:                db,
		UserRepo:          userRepo,
		WalletRepo:        walletRepo,
		WalletSvc:         walletSvc,
		BetRepo:           betRepo,
		PlaceBetUC:        placeBetUC,
		JWTService:        jwtService,
		Cache:             redisCache,
		VirtualEngine:     virtualEngine,
		OddsWorker:        oddsWorker,
		WSHub:             wsHub,
		DepositSvc:        depositSvc,
		WithdrawalSvc:     withdrawalSvc,
		PaymentsProviders: paymentsProviders,
		CasinoEngine:      casinoEngine,
		LiveBetQueue:      liveBetQueue,
	})
	gatewayHandler.RegisterRoutes(r)

	addr := fmt.Sprintf(":%d", cfg.Service.Port)
	if err := server.RunHTTP(ctx, addr, r, logger); err != nil {
		logger.Error("server terminated with error", "error", err)
		os.Exit(1)
	}
}
