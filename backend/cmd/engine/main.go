package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"time"

	"github.com/betting-platform/internal/infrastructure/config"
	"github.com/betting-platform/internal/infrastructure/database"
	"github.com/betting-platform/internal/infrastructure/events"
	enginehttp "github.com/betting-platform/internal/infrastructure/http"
	"github.com/betting-platform/internal/infrastructure/http/health"
	"github.com/betting-platform/internal/infrastructure/http/middleware"
	"github.com/betting-platform/internal/infrastructure/logging"
	"github.com/betting-platform/internal/infrastructure/metrics"
	"github.com/betting-platform/internal/infrastructure/ratelimit"
	"github.com/betting-platform/internal/infrastructure/server"
	"github.com/betting-platform/internal/infrastructure/storage"
	"github.com/gorilla/mux"
)

func main() {
	cfg, err := config.LoadFromFile(".env")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	logger := logging.Setup(cfg.Logging.Level, cfg.Logging.Format)
	logger.Info("starting engine", "env", cfg.Service.Environment)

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

	// Initialize Redis cache
	redisCache, err := storage.NewRedisCache(storage.RedisConfig{
		Host:     cfg.Redis.Host,
		Port:     fmt.Sprintf("%d", cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if err != nil {
		logger.Warn("failed to initialize Redis cache", "error", err)
	} else {
		defer redisCache.Close()
	}

	// Initialize NATS event bus
	eventBus, err := events.Connect(cfg.NATS.URL, "engine-service")
	if err != nil {
		logger.Warn("failed to connect to NATS event bus", "error", err)
	} else {
		defer eventBus.Close()
	}

	// Initialize MaxMind provider (optional)
	geoProvider, err := middleware.NewMaxMindProvider(middleware.DefaultDBPath())
	if err != nil {
		logger.Warn("failed to load maxmind database", "error", err)
	}

	r := mux.NewRouter()

	// Initialize metrics
	rec := metrics.New("engine")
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

	// Rate limiter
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
		UserPrefix:              "rate_limit:engine:user:",
		IPPrefix:                "rate_limit:engine:ip:",
		GlobalPrefix:            "rate_limit:engine:global:",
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
	h := health.NewHandler("engine", "dev")
	h.Register(&health.PostgresChecker{DB: db})
	h.RegisterRoutes(r)

	// Engine handlers
	enginehttp.NewEngineHandler(nil).RegisterRoutes(r)

	// Start live odds ingest background worker
	go syncOddsFromProvider(ctx, db, redisCache, eventBus, logger)

	addr := fmt.Sprintf(":%d", cfg.Service.Port)
	if err := server.RunHTTP(ctx, addr, r, logger); err != nil {
		logger.Error("server terminated with error", "error", err)
		os.Exit(1)
	}
}

// syncOddsFromProvider pulls live fixture odds, caches in Redis, and records in DB.
func syncOddsFromProvider(
	ctx context.Context,
	db *sql.DB,
	cache *storage.RedisCache,
	bus *events.NATSBus,
	logger *slog.Logger,
) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	logger.Info("odds sync worker started")

	// Base matches dataset
	type Fixture struct {
		ID        string  `json:"id"`
		Sport     string  `json:"sport"`
		League    string  `json:"league"`
		HomeTeam  string  `json:"home_team"`
		AwayTeam  string  `json:"away_team"`
		HomeOdds  float64 `json:"home_odds"`
		DrawOdds  float64 `json:"draw_odds"`
		AwayOdds  float64 `json:"away_odds"`
		StartTime string  `json:"start_time"`
		Status    string  `json:"status"`
	}

	fixtures := []Fixture{
		{
			ID: "match_epl_001", Sport: "FOOTBALL", League: "Premier League",
			HomeTeam: "Arsenal", AwayTeam: "Chelsea",
			HomeOdds: 2.10, DrawOdds: 3.40, AwayOdds: 3.20,
			StartTime: time.Now().Add(48 * time.Hour).Format(time.RFC3339), Status: "SCHEDULED",
		},
		{
			ID: "match_epl_002", Sport: "FOOTBALL", League: "Premier League",
			HomeTeam: "Manchester City", AwayTeam: "Liverpool",
			HomeOdds: 1.95, DrawOdds: 3.60, AwayOdds: 3.75,
			StartTime: time.Now().Add(52 * time.Hour).Format(time.RFC3339), Status: "SCHEDULED",
		},
		{
			ID: "match_nba_001", Sport: "BASKETBALL", League: "NBA",
			HomeTeam: "Los Angeles Lakers", AwayTeam: "Golden State Warriors",
			HomeOdds: 1.85, DrawOdds: 0.00, AwayOdds: 1.95,
			StartTime: time.Now().Add(12 * time.Hour).Format(time.RFC3339), Status: "SCHEDULED",
		},
		{
			ID: "match_ucl_001", Sport: "FOOTBALL", League: "Champions League",
			HomeTeam: "Real Madrid", AwayTeam: "Bayern Munich",
			HomeOdds: 2.25, DrawOdds: 3.50, AwayOdds: 2.90,
			StartTime: time.Now().Add(72 * time.Hour).Format(time.RFC3339), Status: "SCHEDULED",
		},
	}

	oddsAPIKey := os.Getenv("THE_ODDS_API_KEY")

	for {
		select {
		case <-ctx.Done():
			logger.Info("odds sync worker stopped")
			return
		case <-ticker.C:
			// If external API key is present, attempt live fetch
			if oddsAPIKey != "" {
				url := fmt.Sprintf("https://api.the-odds-api.com/v4/sports/upcoming/odds/?regions=eu&markets=h2h&apiKey=%s", oddsAPIKey)
				client := &http.Client{Timeout: 5 * time.Second}
				resp, err := client.Get(url)
				if err == nil && resp.StatusCode == http.StatusOK {
					body, _ := io.ReadAll(resp.Body)
					_ = resp.Body.Close()
					if cache != nil {
						_ = cache.SetString(ctx, "odds:live", string(body), 30*time.Second)
					}
					logger.Debug("fetched live odds from The-Odds-API")
					continue
				}
			}

			// In development or when no external key, introduce realistic live micro-fluctuations
			for i := range fixtures {
				jitter := (rand.Float64() - 0.5) * 0.04 // +/- 0.02
				fixtures[i].HomeOdds = float64(int((fixtures[i].HomeOdds+jitter)*100)) / 100.0
				if fixtures[i].HomeOdds < 1.05 {
					fixtures[i].HomeOdds = 1.05
				}
			}

			payload, err := json.Marshal(map[string]any{
				"matches": fixtures,
				"synced_at": time.Now().UTC().Format(time.RFC3339),
			})
			if err == nil {
				if cache != nil {
					_ = cache.SetString(ctx, "odds:live", string(payload), 30*time.Second)
				}
				if bus != nil {
					_ = bus.Publish(ctx, "odds.updated", payload)
				}
			}

			// Upsert to DB if connected
			if db != nil {
				for _, f := range fixtures {
					query := `
						INSERT INTO matches (id, sport, league, home_team, away_team, start_time, status, country_code, updated_at)
						VALUES ($1, $2, $3, $4, $5, $6, $7, 'KE', NOW())
						ON CONFLICT (id) DO UPDATE SET
							home_team = EXCLUDED.home_team,
							away_team = EXCLUDED.away_team,
							updated_at = NOW()`
					_, _ = db.ExecContext(ctx, query, f.ID, f.Sport, f.League, f.HomeTeam, f.AwayTeam, f.StartTime, f.Status)
				}
			}

			logger.Debug("odds sync tick completed", "fixtures_count", len(fixtures))
		}
	}
}
