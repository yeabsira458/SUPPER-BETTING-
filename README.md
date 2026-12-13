# SupperBet — High-Concurrency Sportsbook, Crash, Virtual Sports & AI +EV Platform

> Unified full-stack sports betting and iGaming platform powered by a **Go API Gateway & microservices**, **PostgreSQL 15 / Redis 7 / NATS JetStream**, a **React + TypeScript + Vite UI**, and a **Python ML `+EV` analytics worker**.

---

## 📋 Table of Contents

- [Core Features](#-core-features)
- [Project Phase & Progress Tracker](#-project-phase--progress-tracker)
- [System Architecture](#-system-architecture)
- [Technology Stack](#-technology-stack)
- [Repository Structure](#-repository-structure)
- [Team & Outsourced Collaboration Guide](#-team--outsourced-collaboration-guide)
- [Prerequisites & Environment Variables](#-prerequisites--environment-variables)
- [Quick Start](#-quick-start)
- [Database Migrations](#-database-migrations)
- [Testing & Quality Checks](#-testing--quality-checks)
- [API & WebSocket Reference](#-api--websocket-reference)
- [Engineering & Security Guarantees](#-engineering--security-guarantees)

---

## ✨ Core Features

1. **Sportsbook & Interactive Betslip (`/sports`, `/inplay`, `/upcoming`, `/events/:id`)**
   - Multi-sport, multi-league sidebar (Soccer, Basketball, Tennis, NFL) served dynamically from Redis/worker.
   - Match cards with 1X2 / Money Line, Over/Under 2.5, GG/NG, **More Markets** modal (Asian Handicap, Corners, Half-Time), and amber `+EV Pick` badges.
   - Single, Multi/Accumulator, and Teaser betslip with `Idempotency-Key` headers, atomic wallet balance updates, and **My Bets** (`/my-bets`) with **Cash-Out** (`POST /api/v1/bets/{id}/cashout`).
   - Real-time sportsbook odds updates over WebSocket using Zustand selectors so only changed odds buttons re-render with 2-second `▲` / `▼` drift indicators.
2. **Real-Time Crash Game (`/crash`)**
   - 100ms WebSocket ticker (`WAITING` → `RUNNING` → `CRASHED`) streamed from Go `WSHub`.
   - 60fps HTML5 `<canvas>` curve driven by `requestAnimationFrame` and a mutable ref outside React state, with round history chips, Auto-Cashout target, and live players-in-round feed.
3. **24/7 Virtual Sports (`/virtuals`)**
   - Automated 90-second match cycle powered by Bivariate Poisson outcome generation and streamed via `/ws/virtuals` to a 2D `<canvas>` Match Tracker (`MatchTrackerCanvas`).
4. **AI `+EV` Value Picks (`/ev-picks`)**
   - Decoupled Python worker evaluating sportsbook odds for positive Expected Value edges and persisting recommendations to PostgreSQL (`ai_predictions`) and Redis (`predictions:ev`).
5. **Player Vault Auth & Wallet Drawer (`/login`, `/register`, `/auth`)**
   - Split-panel registration/login with phone prefix (`+251`), 6-digit PIN, JWT authentication, and a slide-out **Wallet Drawer** supporting Deposit and Withdrawal workflows.
6. **Provably Fair Casino UI (`frontend/src/views/casino/`)**
   - UI components for 9 games (Blackjack, Roulette, Plinko, Limbo, Coinflip, Dice, Diamonds, Wheel, Keno) awaiting route activation and Go provably-fair backend wiring.

---

## 📊 Project Phase & Progress Tracker

| Phase | Scope | Current Status |
| :--- | :--- | :--- |
| **Phase 1: Infrastructure & Database** | Docker Compose (`betting_postgres`, `betting_redis`, `betting_nats`), 9 SQL migrations (`20240429000001`–`09`), `.env` config | ✅ **Ready & Migrated** — 25 PostgreSQL tables defined and verified against Docker containers (with resilient in-memory Redis fallback when Docker is stopped). |
| **Phase 2: Core Go Gateway & Live Odds** | Go Gateway (`:8080`), JWT Auth, Atomic Wallet (`shopspring/decimal`), 5s Live Odds Ingestion Worker (5% vig) + NATS emitter | ✅ **Built** — Real external parser (`fetchFromTheOddsAPI`) still falls back to multi-league simulation (`Package 2`). |
| **Phase 3A: Betslip, Wallet, Cash-Out & History** | Header navigation, `PlayerVaultAuth`, `WalletDrawer`, `Betslip/Tabs`, `MyBetsHistory`, `POST /api/v1/bets/{id}/cashout` | ✅ **Complete & API-Verified** — Register, Login, Deposit, Single/Multi Bet, Balance Deduction, Cash-Out, and Bet History verified against PostgreSQL + Redis. |
| **Phase 3B: WebSockets & 60fps Crash Canvas** | Unified `/ws` (`WSHub` + `http.Hijacker` middleware fix), 100ms Crash ticker, `<canvas>` UI, Zustand `useLiveStore` | ✅ **Stream-Verified** — Both direct `:8080/ws` and Vite proxy `:3000/ws` verified streaming `crash_tick` and `odds_update` frames. |
| **Phase 4: Virtual Sports Engine** | 90-second Poisson loop (`backend/internal/virtualsports/`), `/ws/virtuals`, 2D `MatchTrackerCanvas` | ✅ **Implemented** — Real-money virtual bet placement/settlement QA pending. |
| **Phase 5: Python ML `+EV` Worker** | `ml-engine/worker.py`, `db.py`, `NBAModel.py`, `NFLModel.py`, `GameModel.py` | 🟡 **Partially Wired** — Persists `+EV` picks to PostgreSQL and Redis using `team_priors`; live ML model training & inference scheduled under `Package 6`. |
| **Phase 6: Production Launch Tasks** | Real Payment Gateways, Real Odds/Settlement, Admin/KYC UI, Auth OTP hardening, Casino activation, Cloud DevOps & k6 benchmarks | ⏳ **In Progress** — Split between Core & Outsourced tracks (see below). |

---

## 🏗️ System Architecture

```text
 ┌──────────────────────────────────────────────────────────────────────────────┐
 │                     FRONTEND (frontend/ — Vite + React + TS)                 │
 │  MUI v5 · Redux Toolkit (Auth/Betslip) · Zustand (Live Odds/Crash WS)       │
 │  Routes: /sports · /inplay · /upcoming · /events/:id · /virtuals · /crash   │
 │          /ev-picks · /my-bets · /login · /register · /auth                  │
 └───────────────────────▲──────────────────────────────────▲───────────────────┘
                         │ HTTP (/api -> :8080)             │ WebSocket (/ws, /ws/virtuals)
 ┌───────────────────────▼──────────────────────────────────▼───────────────────┐
 │                  CORE BACKEND (backend/cmd/gateway — Go :8080)               │
 │                                                                              │
 │  ├── GatewayHandler        REST API, JWT Auth, Idempotency-Key bet handling │
 │  ├── WSHub                 /ws (NATS subscriber + 100ms Crash ticker)        │
 │  ├── LiveOddsWorker        5s odds ingest/drift + 5% vig + NATS emit         │
 │  ├── VirtualEngine         90s Poisson virtual match cycle (/ws/virtuals)    │
 │  └── Domain & UseCases     Atomic Wallet, PlaceBet, Tax, Provably Fair       │
 └──────────▲──────────────────────────▲──────────────────────────▲─────────────┘
            │                          │                          │
 ┌──────────▼───────────┐   ┌──────────▼───────────┐   ┌──────────▼─────────────┐
 │   Redis 7            │   │   NATS JetStream     │   │   PostgreSQL 15        │
 │   (In-memory fallback│   │   (sports.odds.      │   │   (9 SQL Migrations:   │
 │    when offline)     │   │    updated)          │   │    25 Tables)          │
 └──────────────────────┘   └──────────▲───────────┘   └──────────▲─────────────┘
                                       │                          │
                            ┌──────────┴──────────────────────────┴─────────────┐
                            │        ML ENGINE (ml-engine/worker.py)            │
                            │   Python · Reads Redis odds · Computes +EV Picks  │
                            └───────────────────────────────────────────────────┘
```

---

## 🧰 Technology Stack

| Layer | Technologies |
| :--- | :--- |
| **Backend** | Go (`1.26.2`), Gorilla Mux, Gorilla WebSocket, `shopspring/decimal`, `golang-jwt/jwt/v5`, `golang-migrate/v4`, `nats.go`, `go-redis/v8`, `lib/pq`, OpenTelemetry, Prometheus |
| **Frontend** | React (`17.0.2`), TypeScript (`4.7.4`), Vite, Material UI v5 (`@mui/material`), Redux Toolkit, Zustand, Axios, `moment`, `oddslib`, Web3/Solana wallet adapters |
| **ML Worker** | Python 3, `pandas`, `numpy`, `scikit-learn`, `scipy`, `psycopg2-binary`, `redis`, `APScheduler` |
| **Data & Messaging** | PostgreSQL 15 (`postgres:15-alpine`), Redis 7 (`redis:7-alpine`), NATS JetStream (`nats:latest`) |
| **Testing & Ops** | Docker Compose, `testcontainers-go`, k6 Load Testing, Grafana / Prometheus / Datadog configs |

---

## 📂 Repository Structure

```text
supper_bet/
├── README.md                          # Master project documentation
├── docker-compose.yml                 # Postgres 15, Redis 7, NATS JetStream, gateway, ml-engine, frontend
├── .env / .env.example                # Master environment configuration template
├── How to Run Everything Locally.txt  # Quick local startup notes
├── prisma/                            # Minimal Prisma template (primary SQL schema is in backend/migrations/)
│   └── schema.prisma
│
├── backend/                           # Go Multi-Service Backend
│   ├── Makefile                       # build, run-all, test, vet, lint, migrate-up/down
│   ├── go.mod / go.sum
│   ├── bin/                           # Compiled binaries (ignored by git)
│   ├── cmd/
│   │   ├── gateway/main.go            # Main HTTP + WebSocket API Gateway (:8080)
│   │   ├── wallet/main.go             # Standalone Wallet microservice
│   │   ├── engine/main.go             # Standalone Betting Engine microservice
│   │   ├── games/main.go              # Standalone Crash/Games microservice
│   │   ├── settlement/main.go         # Match/bet settlement microservice
│   │   └── migrate/main.go            # SQL migration runner
│   ├── internal/
│   │   ├── core/
│   │   │   ├── domain/                # User, Wallet, Bet, Match, Game, Payment, Transaction
│   │   │   └── usecase/               # place_bet, provably_fair, wallet/, tax/, odds/, games/
│   │   ├── infrastructure/
│   │   │   ├── auth/                  # JWT service
│   │   │   ├── config/                # Env & config loaders
│   │   │   ├── database/              # PostgreSQL connection
│   │   │   ├── events/                # Event bus
│   │   │   ├── http/
│   │   │   │   ├── gateway_handlers.go # /api/v1/* REST handlers
│   │   │   │   ├── ws_hub.go          # Unified /ws hub (NATS relay + 100ms Crash ticker)
│   │   │   │   ├── mpesa_handlers.go  # Safaricom Daraja callbacks
│   │   │   │   ├── kyc_handlers.go    # KYC endpoints
│   │   │   │   └── middleware/        # JWTAuth, CORS, RateLimiter, Geolocation, Logging (Hijack-safe)
│   │   │   ├── repository/postgres/   # SQL repositories (users, wallets, bets, jackpots, mpesa, ...)
│   │   │   ├── storage/               # Redis client + automatic in-memory fallback
│   │   │   ├── metrics/               # Prometheus RED metrics middleware (Hijack-safe)
│   │   │   ├── tracing/               # OpenTelemetry tracing middleware (Hijack-safe)
│   │   │   ├── websocket/             # Standalone game WS hub
│   │   │   └── kyc/smileid.go         # Smile ID KYC integration
│   │   ├── odds/
│   │   │   ├── ingestion/worker.go    # 5s multi-league odds ingest, 5% vig, Redis & NATS emitter
│   │   │   ├── sportradar/            # Sportradar integration types/client
│   │   │   └── genius/                # Genius Sports client
│   │   ├── virtualsports/             # 90-second Bivariate Poisson virtual match engine
│   │   ├── sports/                    # Live match & bet editing services
│   │   ├── tenant/                    # Regional payments (KE M-Pesa, NG/GH Flutterwave)
│   │   ├── compliance/bclb/           # Regulatory reporting
│   │   ├── security/                  # Audit, GDPR, pentest, responsible gaming modules
│   │   ├── jackpots/                  # Jackpot service
│   │   ├── admin/                     # Admin backoffice domain logic
│   │   └── transport/http/            # Admin, compliance, edit, live & security HTTP handlers
│   ├── migrations/                    # 9 versioned up/down PostgreSQL migrations
│   ├── scripts/schema.sql             # Consolidated SQL schema
│   ├── test/                          # contract/, e2e/, integration/ Go test suites
│   └── monitoring/                    # Grafana, Prometheus & Datadog configs
│
├── frontend/                          # React + TypeScript + Vite Client (:3000)
│   ├── vite.config.ts                 # Vite proxy (/api -> :8080, /ws -> :8080)
│   ├── nginx.conf                     # Production Nginx SPA & proxy config
│   ├── package.json
│   └── src/
│       ├── contexts/ApiContext.tsx    # REST client wrapper + Idempotency-Key generation
│       ├── routes/
│       │   ├── index.tsx              # Root router (CasinoRoutes currently commented out)
│       │   ├── MainRoutes.tsx         # /sports, /inplay, /upcoming, /events/:id, /virtuals, /crash, /ev-picks, /my-bets, /login, /register, /auth
│       │   ├── CasinoRoutes.tsx       # 9 casino game routes (currently disabled)
│       │   ├── MyBetsRoutes.tsx
│       │   ├── ProfileRoutes.tsx
│       │   └── AuthenticationRoutes.tsx
│       ├── store/
│       │   ├── index.ts               # Redux store
│       │   ├── reducers/              # auth.ts, sports.ts, menu.ts, snackbar.ts
│       │   └── useLiveStore.ts        # Zustand WS store (crashLiveRef + granular oddsByKey)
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
│           ├── mybets/MyBetsHistory.tsx # Active / Settled / All bets + Cash-Out UI
│           ├── casino/                # 9 casino games (Blackjack, Roulette, Plinko, Limbo, ...)
│           └── profile/               # Account, Wallet & Transaction views
│
├── ml-engine/                         # Python +EV Analytics Worker
│   ├── worker.py                      # Evaluates sportsbook odds for +EV edges -> Redis / PostgreSQL
│   ├── db.py                          # PostgreSQL connection & ai_predictions upsert
│   ├── requirements.txt
│   └── models/                        # GameModel.py, NBAModel.py, NFLModel.py
│
├── scripts/                           # Backup scripts (backup.sh, backup.cron)
└── tests/k6/                          # k6 Load & Stress Testing Scripts
    ├── smoke-test.js
    ├── basic-load-test.js
    ├── sports-betting-load-test.js
    └── payment-load-test.js
```

---

## 🤝 Team & Outsourced Collaboration Guide

To prevent merge conflicts during parallel development, work is split into two tracks merging into `main`:

| Track | Git Branch | Owned Packages & Primary Files |
| :--- | :--- | :--- |
| **Core Track** | `main` (feature branches from `main`) | • **Package 1 — Payment Gateways:** Telebirr / CBE Birr, M-Pesa (`mpesa_handlers.go`, `internal/tenant/`), real webhook-confirmed deposits/withdrawals<br>• **Package 2 — Live Odds & Settlement:** Real `The-Odds-API` / Sportradar parser (`internal/odds/`), automated bet settlement (`cmd/settlement`), 3–6s live bet anti-courtsiding queue, Crash DB + `ProvablyFairService` persistence<br>• **Package 4 — Casino Suite:** Re-enabling `CasinoRoutes` and wiring the 9 casino games in `frontend/src/views/casino/` to Go `/api/v1/games/*` |
| **Outsourced Track** | `outsource/packages-3-5-6-7` | • **Package 3 — Admin Backoffice & KYC:** Mount `internal/transport/http/admin.go`, `kyc_handlers.go`, `smileid.go`, and build React `/admin` dashboard + player KYC UI<br>• **Package 5 — Auth Hardening & UI Polish:** Remove mock auth fallback in `PlayerVaultAuth.tsx`, wire SMS OTP (`internal/communications/africastalking/`), clean up legacy `api/v2/*` calls in `ApiContext.tsx`<br>• **Package 6 — Real ML Pipeline:** Replace static `team_priors` in `ml-engine/worker.py` with trained models in `ml-engine/models/` + scheduled retraining<br>• **Package 7 — DevOps, Security & k6:** Production Docker/Nginx (including `/ws` proxy fix in `frontend/nginx.conf`), TLS/CORS/JWT hardening, running `backend/test/` & `tests/k6/`, Grafana/Prometheus alerting |

**Branch Workflow:**
1. Pull latest `main` before starting new tasks.
2. Push outsourced work to `outsource/packages-3-5-6-7` and open a Pull Request into `main`.
3. Avoid overlapping edits inside `gateway_handlers.go` without coordinating route/handler blocks.

---

## ⚙️ Prerequisites & Environment Variables

### Prerequisites
- **Go** `1.22+` (module targets Go `1.26.2`)
- **Node.js** `18+` & `npm`
- **Python** `3.10+` & `pip`
- **Docker Desktop** (for PostgreSQL 15, Redis 7, and NATS JetStream)

### Environment Configuration
Copy [`.env.example`](file:///c:/Users/Yabew/OneDrive/Documents/supper_bet/.env.example) to `.env` (and configure `backend/.env` for local Go runs):

- **Database & Brokers:** `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, `REDIS_HOST`, `REDIS_PORT`, `NATS_URL`
- **Security:** `JWT_SECRET` (replace dev secret before production), `CORS_ALLOWED_ORIGINS`
- **Betting & Compliance:** `MIN_BET_STAKE`, `MAX_BET_STAKE`, `LIVE_BET_DELAY_MIN_SECONDS`, `LIVE_BET_DELAY_MAX_SECONDS`, `TAX_GGR_RATE`, `TAX_WHT_RATE`
- **External Integrations:** `THE_ODDS_API_KEY` / `ODDS_API_KEY`, `MPESA_*`, `FLUTTERWAVE_*`, `SMILE_ID_*`, `AFRICASTALKING_*`

> **Note:** On Windows, `docker-compose.yml` maps NATS monitoring to host port `18222` (`18222:8222`) to avoid Hyper-V/WinNAT port exclusions on `8222`. Client traffic still uses `4222`.

---

## ⚡ Quick Start

### Option A: Local Development with Docker Infrastructure (Recommended)

**1. Start PostgreSQL 15, Redis 7, and NATS JetStream:**
```powershell
docker compose up -d postgres redis nats
```

**2. Run PostgreSQL migrations & start the Go API Gateway (`:8080`):**
```powershell
cd backend
go run ./cmd/migrate -dir ./migrations -action up
go build -o bin/gateway.exe ./cmd/gateway/
.\bin\gateway.exe
```

**3. Start the Vite Frontend (`:3000`):**
```powershell
cd frontend
npm install --legacy-peer-deps
npm run dev
```

**4. Start the Python ML `+EV` Worker (optional):**
```powershell
cd ml-engine
pip install -r requirements.txt
pip install redis
python -u worker.py --daemon
```

Open **http://localhost:3000** in your browser.

---

### Option B: Quick Dev Without Docker (In-Memory Fallback)

If PostgreSQL/Redis/NATS are offline, the Go Gateway automatically falls back to in-memory Redis caching (`backend/internal/infrastructure/storage/redis.go`) for local UI/API development:

```powershell
# Terminal 1 — Backend (:8080)
cd backend
go run ./cmd/gateway/

# Terminal 2 — Frontend (:3000)
cd frontend
npm install --legacy-peer-deps
npm run dev
```

### Option C: Full Docker Compose Stack

```bash
docker compose up -d --build
```

---

## 🗄️ Database Migrations

All 9 up/down migrations live in `backend/migrations/` (`20240429000001` through `20240429000009`) creating 25 tables (`users`, `wallets`, `transactions`, `bets`, `bet_selections`, `sport_bets`, `games`, `game_bets`, `matches`, `match_markets`, `match_outcomes`, `mpesa_deposits`, `flutterwave_deposits`, `ai_predictions`, communication/OTP logs, etc.):

```powershell
cd backend
# Apply migrations
go run ./cmd/migrate -dir ./migrations -action up
# Roll back 1 step
go run ./cmd/migrate -dir ./migrations -action down -steps 1
# Check version
go run ./cmd/migrate -dir ./migrations -action version
```

---

## 🧪 Testing & Quality Checks

```powershell
# Backend Go unit tests
cd backend
go test ./...

# Tax & security package quick check
go test ./internal/core/usecase/tax/...

# Frontend TypeScript check & production bundle
cd ../frontend
npx tsc --noEmit
npm run build
```

For load & stress testing (with stack running via Docker):
```bash
k6 run tests/k6/smoke-test.js
k6 run tests/k6/sports-betting-load-test.js
k6 run tests/k6/payment-load-test.js
```

---

## 🔌 API & WebSocket Reference

| Protocol | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/health`, `/healthz` | Public | Gateway health check |
| `POST` | `/api/v1/auth/register` | Public | Register user account & initialize wallet (`1000.00` dev seed) |
| `POST` | `/api/v1/auth/login` | Public | Authenticate & issue JWT + wallet balance |
| `GET` | `/api/v1/sports/lists` | Public | Sports categories & league counts |
| `POST` / `GET` | `/api/v1/sports/matchs` | Public | Pre-match / live fixtures & odds |
| `GET` | `/api/v1/predictions/ev` | Public | ML-generated `+EV` value picks |
| `GET` | `/api/v1/games/crash/current`, `/history` | Public | Current Crash state & past round multipliers |
| `GET` | `/api/v1/virtuals/current`, `/history` | Public | 90s Virtual Sports match state & history |
| `GET` | `/api/v1/users/me` | JWT | Current authenticated user profile |
| `GET` | `/api/v1/users/me/wallet`, `/api/v1/wallet/balance` | JWT | Current user wallet balance |
| `POST` | `/api/v1/bets`, `/api/v1/sports/bets` | JWT + `Idempotency-Key` | Place single/multi/teaser bet |
| `GET` | `/api/v1/bets/history` | JWT | User bet history |
| `GET` | `/api/v1/bets/{id}` | JWT | Bet detail lookup |
| `POST` | `/api/v1/bets/{id}/cashout` | JWT | Cash out active bet (`CASHOUT`) |
| `POST` | `/api/v1/payments/deposit` | JWT | Deposit funds (also mapped to M-Pesa/Flutterwave aliases) |
| `POST` | `/api/v1/payments/withdraw` | JWT | Withdraw funds (`< 200` auto-approved, `>= 200` manual review) |
| `POST` | `/api/v1/games/crash/bet` | JWT | Place Crash game bet |
| `WS` | `/ws` | Public | Unified stream: `crash_tick` (100ms) & `odds_update` (5s) |
| `WS` | `/ws/virtuals` | Public | Live Virtual Sports 2D match state (1s ticks) |
| `WS` | `/ws/games/{gameId}` | Public | Live game room stream |

---

## 🛡️ Engineering & Security Guarantees

1. **Fixed-Point Financial Math:** All backend balances, stakes, taxes, and payouts use `shopspring/decimal` in Go and `NUMERIC`/`DECIMAL` types in PostgreSQL — never IEEE-754 floats.
2. **ACID Pessimistic + Optimistic Wallet Locking:** Wallet updates execute inside `*sql.Tx` using `SELECT ... FOR UPDATE` and `version` checks alongside an immutable `transactions` audit trail (`balance_before` / `balance_after`).
3. **Idempotent Bet Placement:** `POST /api/v1/bets` supports `Idempotency-Key` headers backed by Redis caching to prevent duplicate debits on retries.
4. **Provably Fair Game Design:** Server seeds are hashed with `SHA-256` prior to rounds and combined with client seeds via `HMAC-SHA256` ([`provably_fair.go`](file:///c:/Users/Yabew/OneDrive/Documents/supper_bet/backend/internal/core/usecase/provably_fair.go)).
5. **Anti-Courtsiding & Compliance Targets:** Live bet delay enforcement (`LIVE_BET_DELAY_MIN_SECONDS`–`MAX_SECONDS`), country-aware stake/withholding tax engine (`KE`, `ET`), rate limiting, and `>= $200` withdrawal manual compliance review.
