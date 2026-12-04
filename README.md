# SupperBet — High-Concurrency Sportsbook, Virtuals, Crash & AI +EV Platform

> Full-stack real-time betting and iGaming platform combining a **Go microservice backend**, a **React + TypeScript + Vite frontend**, a **Python ML +EV analytics worker**, and **PostgreSQL / Redis / NATS JetStream** infrastructure.

---

## 📊 Current Project Status & Phase Tracker

| Phase | Scope | Status | Notes |
| :--- | :--- | :--- | :--- |
| **Phase 1: Infrastructure & Database** | Docker Compose (`betting_postgres`, `betting_redis`, `betting_nats`), SQL migrations (`20240429000001`–`09`), `.env` config | ✅ **Connected & Running** | Docker Desktop containers are up (`postgres:15-alpine` `:5432`, `redis:7-alpine` `:6379`, `nats:latest` `:4222` / `:18222`). All 25 PostgreSQL tables migrated and connected to both Go Gateway and Python ML worker. |
| **Phase 2: Core Go Backend & Live Odds** | API Gateway (`:8080`), JWT Auth, Atomic Wallet, Live Odds Ingestion Worker | ✅ **Implemented & Built** | `backend/bin/gateway.exe` compiles and serves `/api/v1/sports/*`, `/api/v1/auth/*`, `/api/v1/users/me/wallet`, `/api/v1/bets*`, `/api/v1/payments/*`, `/api/v1/predictions/ev`, `/api/v1/games/crash/*`, `/api/v1/virtuals/*`. |
| **Phase 3A: Frontend UI, Betslip & Wallet** | Multi-tier Header, PlayerVault Auth, Dynamic Sidebar, Betslip (`Idempotency-Key`), `WalletDrawer`, `MyBetsHistory`, Cash-Out (`POST /api/v1/bets/{id}/cashout`), More Markets modal | ✅ **Complete & Verified** | `npx tsc --noEmit` passes (0 errors). Auth + Deposit + Single/Multi Bet + Balance Deduction + Cash-Out (`CASHOUT`) + History flow verified end-to-end via Vite `:3000` -> Go `:8080`. |
| **Phase 3B: Real-Time WebSockets & Crash Canvas** | Unified `ws://localhost:8080/ws` (`WSHub` + `http.Hijacker` middleware fix), 100ms Crash ticker, 60fps HTML5 `<canvas>` Crash UI, Zustand `useLiveStore` live odds selectors (`▲`/`▼` flash) | ✅ **Complete & Stream-Verified** | `ws://localhost:8080/ws` and Vite proxy `ws://localhost:3000/ws` verified streaming ~58 `crash_tick` (100ms) + 13 `odds_update` (5s) frames. Visual Chrome click-through pending remote-debugging Chrome connection. |
| **Phase 4: Virtual Sports Engine** | 90-second Bivariate Poisson loop, `/ws/virtuals`, 2D `MatchTrackerCanvas` | ✅ **Implemented** | `backend/internal/virtualsports/service.go` + `frontend/src/views/virtuals/MatchTrackerCanvas.tsx`. Needs end-to-end QA with live bets. |
| **Phase 5: Python ML +EV Worker** | `ml-engine/worker.py`, `NBAModel.py`, `NFLModel.py`, `GameModel.py`, `/ev-picks` page | 🟡 **Partially Wired** | Evaluates Redis odds and writes `+EV` picks to Redis/`ai_predictions` for `/ev-picks` and sportsbook cards. Model training / live external odds ingestion still uses fallback/mock fixtures when `ODDS_API_KEY` is unset. |
| **Phase 6: Casino, Production DB, Load Testing & Hardening** | Enable `CasinoRoutes`, wire live PostgreSQL transactions in all paths, anti-courtsiding live bet delay, automated settlement worker, k6 load tests | ⏳ **Pending** | Casino views exist in `frontend/src/views/casino/` but `CasinoRoutes` is commented out in `frontend/src/routes/index.tsx`. k6 scripts and security/compliance packages exist in `backend/` and `tests/k6/` awaiting live DB/Docker execution. |

---

## 🏗️ System Architecture

```text
 ┌──────────────────────────────────────────────────────────────────────────────┐
 │                     FRONTEND (frontend/ — Vite + React + TS)                 │
 │  MUI v5 · Redux Toolkit (Auth/Betslip) · Zustand (Live Odds/Crash WS)       │
 │  Routes: /sports · /virtuals · /crash · /ev-picks · /my-bets · /auth        │
 └───────────────────────▲──────────────────────────────────▲───────────────────┘
                         │ HTTP (/api -> :8080)             │ WebSocket (/ws, /ws/virtuals)
 ┌───────────────────────▼──────────────────────────────────▼───────────────────┐
 │                  CORE BACKEND (backend/cmd/gateway — Go :8080)               │
 │                                                                              │
 │  ├── GatewayHandler        REST API, JWT Auth, Idempotency-Key bet handling │
 │  ├── WSHub                 /ws (NATS subscriber + 100ms Crash ticker)        │
 │  ├── LiveOddsWorker        5s odds polling/fallback + 5% vig + NATS emit     │
 │  ├── VirtualEngine         90s Poisson virtual match cycle (/ws/virtuals)    │
 │  └── Domain/UseCases       Atomic Wallet, PlaceBet, Tax (WHT), Provably Fair │
 └──────────▲──────────────────────────▲──────────────────────────▲─────────────┘
            │                          │                          │
 ┌──────────▼───────────┐   ┌──────────▼───────────┐   ┌──────────▼─────────────┐
 │   Redis 7            │   │   NATS JetStream     │   │   PostgreSQL 15        │
 │   (In-memory fallback│   │   (sports.odds.      │   │   (9 SQL Migrations:   │
 │    when offline)     │   │    updated)          │   │    NUMERIC(18,4))      │
 └──────────────────────┘   └──────────▲───────────┘   └──────────▲─────────────┘
                                       │                          │
                            ┌──────────┴──────────────────────────┴─────────────┐
                            │        ML ENGINE (ml-engine/worker.py)            │
                            │   Python · Reads Redis odds · Computes +EV Picks  │
                            └───────────────────────────────────────────────────┘
```

---

## 📂 Actual Repository Structure

```text
supper_bet/
├── README.md                          # Project overview, roadmap & setup guide
├── docker-compose.yml                 # Postgres 15, Redis 7, NATS JetStream, gateway, ml-engine, frontend
├── .env / .env.example                # Environment variables (DB, Redis, NATS, JWT, ODDS_API_KEY)
├── How to Run Everything Locally.txt  # Quick local startup notes
├── prisma/                            # Minimal Prisma template (primary SQL schema is in backend/migrations/)
│   └── schema.prisma
│
├── backend/                           # Go 1.x Multi-Service Backend
│   ├── Makefile                       # build, run-all, test, vet, lint, migrate-up/down
│   ├── go.mod / go.sum
│   ├── bin/                           # Pre-built Windows binaries (gateway.exe, wallet.exe, engine.exe, ...)
│   ├── cmd/
│   │   ├── gateway/main.go            # Main HTTP + WebSocket API Gateway (:8080)
│   │   ├── wallet/main.go             # Standalone Wallet microservice
│   │   ├── engine/main.go             # Standalone Betting Engine microservice
│   │   ├── games/main.go              # Standalone Crash/Games microservice
│   │   ├── settlement/main.go         # Match/bet settlement service
│   │   └── migrate/main.go            # SQL migration runner
│   ├── internal/
│   │   ├── core/
│   │   │   ├── domain/                # User, Wallet, Bet, Match, Game, Payment, Transaction
│   │   │   └── usecase/               # place_bet, provably_fair, wallet/, tax/, odds/, games/ (Crash)
│   │   ├── infrastructure/
│   │   │   ├── auth/                  # JWT service
│   │   │   ├── config/                # Env & config loaders
│   │   │   ├── database/              # Postgres connection
│   │   │   ├── events/                # Event bus
│   │   │   ├── http/
│   │   │   │   ├── gateway_handlers.go # All /api/v1/* REST handlers + mock/Redis fallbacks
│   │   │   │   ├── ws_hub.go          # Unified /ws hub (NATS odds relay + 100ms Crash ticker)
│   │   │   │   └── middleware/        # JWTAuth, CORS, RateLimiter, Geolocation, Logging, Recovery
│   │   │   ├── repository/postgres/   # SQL repositories (users, wallets, bets, jackpots, mpesa, ...)
│   │   │   ├── storage/               # Redis client + automatic in-memory fallback
│   │   │   └── websocket/             # Standalone game WS hub
│   │   ├── odds/
│   │   │   ├── ingestion/worker.go    # 5s multi-league odds ingest, 5% vig, Redis & NATS emitter
│   │   │   ├── sportradar/            # Sportradar integration types/client
│   │   │   └── genius/                # Genius Sports client
│   │   ├── virtualsports/             # 90-second Bivariate Poisson virtual match engine
│   │   ├── sports/                    # Live match & bet editing services
│   │   ├── tenant/                    # Regional payment providers (KE M-Pesa, NG/GH Flutterwave)
│   │   ├── compliance/bclb/           # Regulatory reporting
│   │   ├── security/                  # Audit, GDPR, pentest, responsible gaming modules
│   │   ├── jackpots/                  # Jackpot service
│   │   └── admin/                     # Admin management service
│   ├── migrations/                    # 9 versioned up/down PostgreSQL migrations
│   ├── scripts/schema.sql             # Consolidated SQL schema
│   ├── test/                          # contract/, e2e/, integration/ Go test suites
│   └── monitoring/                    # Grafana, Prometheus & Datadog configs
│
├── frontend/                          # React + TypeScript + Vite Client (:3000)
│   ├── vite.config.ts                 # Vite config with /api -> :8080 and /ws -> :8080 proxy
│   ├── package.json
│   └── src/
│       ├── contexts/ApiContext.tsx    # REST client wrapper + Idempotency-Key generation
│       ├── routes/
│       │   ├── index.tsx              # Root router (CasinoRoutes currently disabled)
│       │   ├── MainRoutes.tsx         # /sports, /inplay, /upcoming, /events/:id, /virtuals, /crash, /ev-picks, /my-bets, /login, /register
│       │   ├── MyBetsRoutes.tsx
│       │   ├── ProfileRoutes.tsx
│       │   └── AuthenticationRoutes.tsx
│       ├── store/
│       │   ├── index.ts               # Redux store
│       │   ├── reducers/              # auth.ts, sports.ts, menu.ts, snackbar.ts
│       │   └── useLiveStore.ts        # Zustand WebSocket store (crashLiveRef + granular oddsByKey)
│       ├── layout/MainLayout/
│       │   ├── Header/                # Multi-tier header, Wallet balance chip, Deposit trigger
│       │   └── LiveMatches/           # Dynamic sports & league sidebar
│       ├── ui-component/
│       │   ├── WalletDrawer.tsx       # Telebirr / CBE Birr / Bank deposit & withdraw drawer
│       │   └── index.tsx              # Shared UI primitives (OddWarraper, TeamAvatar, ...)
│       └── views/
│           ├── auth/PlayerVaultAuth.tsx # Split-panel Register / Login with 6-digit PIN
│           ├── sports/                # Sportsbook views, Event cards, OddNum, Betslip/Tabs
│           ├── virtuals/              # Virtual Sports UI + 2D MatchTrackerCanvas
│           ├── crash/index.tsx        # 60fps HTML5 <canvas> Crash Game + live players feed
│           ├── ev-picks/index.tsx     # AI +EV value picks view
│           ├── mybets/MyBetsHistory.tsx # Active / Settled / All bets + Cash-out UI
│           ├── casino/                # 9 casino games (Blackjack, Roulette, Plinko, Limbo, ...)
│           └── profile/               # Account, Wallet & Transaction views
│
├── ml-engine/                         # Python +EV Analytics Worker
│   ├── worker.py                      # Evaluates sportsbook odds for +EV edges -> Redis / DB
│   ├── db.py                          # PostgreSQL connection & ai_predictions upsert
│   ├── requirements.txt
│   └── models/                        # GameModel.py, NBAModel.py, NFLModel.py
│
└── tests/k6/                          # k6 Load & Stress Testing Scripts
    ├── smoke-test.js
    ├── basic-load-test.js
    ├── sports-betting-load-test.js
    └── payment-load-test.js
```

---

## 🎯 What Is Needed Next (Actionable Roadmap)

### 1. Immediate Browser Visual QA (Optional — Backend & TS Already Verified)
- Start Chrome with remote debugging (or open **http://localhost:3000** directly) to visually inspect:
  - `/crash` 60fps `<canvas>` curve, round history, auto-cashout, and live players feed.
  - `/sports` odds buttons flashing green `▲` / red `▼` for 2 seconds on live ticks.
  - Full UI click-through: Register → Deposit → Place Bet → Cash Out in `/my-bets`.

### 2. Switch from Local Fallback to Real Persistence (Infrastructure & DB)
- Start Docker Desktop and run `docker-compose up -d` (PostgreSQL 15, Redis 7, NATS JetStream).
- Run migrations (`backend/bin/migrate.exe -dir ./migrations -action up`) so auth, wallets, bets, and `ai_predictions` persist in PostgreSQL rather than in-memory Redis fallback.
- Remove/gate dev mock fallbacks in `gateway_handlers.go` behind an explicit `APP_ENV=development` flag.

### 3. Complete Core Betting Features
- **Cash-Out & Settlement:** `POST /api/v1/bets/{id}/cashout` is wired in `MyBetsHistory.tsx` and `gateway_handlers.go`; next step is connecting `backend/cmd/settlement` to automatically settle finished matches against PostgreSQL.
- **Anti-Courtsiding Delay:** Enforce the 3–6 second acceptance queue in `placeBetHandler` for `LIVE` in-play selections.
- **Sportsbook + Casino Unification:**
  - Uncomment and modernize `CasinoRoutes` in `frontend/src/routes/index.tsx` and wire the header's `LIVE CASINO` link to `/casino` (currently points to `/sports`).
  - Connect casino games (`Blackjack`, `Roulette`, `Plinko`, `Dice`, etc.) to `backend/internal/core/usecase/provably_fair.go` endpoints instead of client-only simulation.

### 4. Production Hardening & Load Testing (Phase 6)
- Lock down CORS (`ALLOWED_ORIGINS`) and enforce real JWT secrets (`JWT_SECRET`) + password verification in production.
- Configure live external credentials in `.env` (`ODDS_API_KEY`, M-Pesa/Flutterwave/Telebirr keys) if moving beyond demo feeds.
- Run Go unit/integration tests (`cd backend && go test ./...`) and `tests/k6/` load tests against PostgreSQL + Redis + NATS.

---

## ⚡ How to Run Locally

### Option A: Windows Local Dev (No Docker Required — In-Memory Fallback)

1. **Build & start Go API Gateway (`:8080`):**
   ```powershell
   cd backend
   go build -o bin/gateway.exe ./cmd/gateway/
   .\bin\gateway.exe
   ```
2. **Start Vite Frontend (`:3000`):**
   ```powershell
   cd frontend
   npm install
   npm run dev
   ```
3. **Start Python ML +EV Worker (optional):**
   ```powershell
   cd ml-engine
   pip install -r requirements.txt
   python -u worker.py --daemon
   ```
4. Open **http://localhost:3000** in your browser.

### Option B: Full Stack with Docker (PostgreSQL + Redis + NATS)

```bash
# 1. Start PostgreSQL 15, Redis 7, and NATS JetStream
docker-compose up -d postgres redis nats

# 2. Apply all 9 SQL migrations
cd backend
go run ./cmd/migrate -dir ./migrations -action up

# 3. Start backend gateway, ml-engine, and frontend (or run all via docker-compose)
docker-compose up -d
```

---

## 🔌 Key API & WebSocket Endpoints

| Protocol | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/health` | Gateway health check |
| `POST` | `/api/v1/auth/register` | Register player account & initialize wallet |
| `POST` | `/api/v1/auth/login` | Authenticate & issue JWT |
| `GET` | `/api/v1/sports/lists` | Sports & league counts |
| `POST` / `GET` | `/api/v1/sports/matchs` | Pre-match / live fixtures & odds |
| `GET` | `/api/v1/predictions/ev` | ML-generated `+EV` value picks |
| `GET` | `/api/v1/users/me/wallet` | Current user wallet balance (JWT required) |
| `POST` | `/api/v1/bets` | Place single/multi bet (`Idempotency-Key` + JWT required) |
| `GET` | `/api/v1/bets/history` | User bet history (JWT required) |
| `POST` | `/api/v1/bets/{id}/cashout` | Cash out an active bet (JWT required) |
| `POST` | `/api/v1/payments/deposit` | Deposit funds (JWT required) |
| `POST` | `/api/v1/payments/withdraw` | Withdraw funds (`< 200` auto-approved, `>= 200` manual review) |
| `GET` | `/api/v1/games/crash/current` & `/history` | Crash game state & past round multipliers |
| `GET` | `/api/v1/virtuals/current` & `/history` | 90s Virtual Sports match state & history |
| `WS` | `/ws` | Unified stream: `crash_tick` (100ms) & `odds_update` (5s) |
| `WS` | `/ws/virtuals` | Live Virtual Sports 2D match coordinates & events |
