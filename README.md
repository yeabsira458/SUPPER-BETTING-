# 🚀 Unified High-Concurrency Betting & iGaming Platform
## Master Engineering & Implementation Blueprint

---

## 📌 Executive Summary & Architecture Strategy

This project consolidates three distinct codebases in this repository into **one enterprise-grade, highly scalable betting and iGaming web application**:

```
 ┌────────────────────────────────────────────────────────────────────────┐
 │                      FRONTEND TIER (From BETTING-3-R)                  │
 │   React 18 + TypeScript + Vite + Redux Toolkit + MUI v5 + Web3/Web2    │
 └───────────────────▲────────────────────────────────▲───────────────────┘
                     │ REST / WS                      │ Predictions API
 ┌───────────────────▼───────────────────────────┐   ┌▼────────────────────┐
 │      CORE BACKEND ENGINE (From lets-bet)       │   │ ML PREDICTIVE ENGINE│
 │         Go High-Concurrency Gateway           │   │(SportsBetting-Web) │
 │                                               │   │  Python / Sklearn   │
 │ ├── Wallet Service (Atomic Double-Entry)      │   │ ├── NBA / NFL Mod.  │
 │ ├── Betting Engine (Single/Multi/System/Edit) │   │ ├── +EV Line Scorer │
 │ ├── Settlement & Tax Engine (WHT Auto-calc)   │   │ └── Trend Analysis  │
 │ ├── Virtual Sports Engine (90s Poisson Loop)  │   └──────────┬──────────┘
 │ ├── Provably Fair Crash & Casino Engine       │              │
 │ └── Sportradar / Free Odds Ingest Hub         │              │
 └───────▲───────────────────────────────▲───────┘              │
         │                               │                      │
 ┌───────▼────────────────┐    ┌─────────▼──────────────┐       │
 │   REDIS 7 (State/Cache)│    │  NATS (Message Bus)    │◄──────┘ (Async Events)
 └────────────────────────┘    └─────────▲──────────────┘
                                         │
                               ┌─────────▼──────────────┐
                               │ POSTGRESQL 15 (Ledger) │
                               └────────────────────────┘
```

1. **`lets-bet` (Go Engine):** Serves as the core high-concurrency microservice backend (API Gateway, Double-Entry Wallet, Betting Engine, Crash WebSocket Hub, Virtual Sports, Compliance, and Settlement).
2. **`BETTING-3-R` (React/TypeScript UI):** Serves as the client-facing UI, featuring a modern dark-mode Sportsbook, interactive Betslip, Web3 (Solana/Metamask) and Web2 wallet drawers, and 9 complete Casino games (Blackjack, Roulette, Plinko, Limbo, etc.).
3. **`SportsBetting-Website` (Python Machine Learning):** Runs as an asynchronous background worker that parses odds, trains polynomial models, detects Positive Expected Value (+EV) discrepancies, and broadcasts smart picks to bettors.

---

## 🎯 Full Product Scope

The unified platform delivers four distinct gaming experiences powered by one unified wallet:

1. **Real Sportsbook (Pre-match & Live In-Play):**
   * Football/Soccer, Basketball (NBA), American Football (NFL), Tennis, and more.
   * Bet types: Singles, Accumulators/Parlays, System bets (Trixie, Yankee).
   * Live in-play cash out and bet editing.
2. **24/7 Live Virtual Sports:**
   * Automated 90-second match cycle (Virtual Football League).
   * Realistic Poisson-distribution score generator.
   * Real-time 2D Canvas Match Tracker with live commentary and score updates.
3. **High-Frequency Crash / Aviator Game:**
   * Provably Fair SHA-256 / HMAC multiplier engine.
   * Low-latency WebSocket hub handling 100k+ players simultaneously.
4. **Provably Fair Casino Suite:**
   * Blackjack, Roulette, Plinko, Limbo, Coinflip, Dice, Diamonds, Wheel, and Keno.
5. **AI Smart Betting Insights:**
   * AI-generated predictions and value badges embedded directly on match cards.

---

## 🛡️ Critical Engineering & Security Rules

Before writing application logic, the following architectural guarantees must be respected:

1. **Atomic Financial Ledger (No Floating-Point Math):**
   * All balances and stakes must use fixed-point decimal precision (`NUMERIC(18,4)` in PostgreSQL / `shopspring/decimal` in Go).
   * Every balance movement requires an atomic double-entry transaction (`*sql.Tx`) with row-level locking (`SELECT ... FOR UPDATE`).
2. **Anti-Courtsiding Live Bet Delay:**
   * All live in-play sports bets must undergo a mandatory **3 to 6-second acceptance delay**.
   * If the market status changes to `SUSPENDED` or odds move unfavorably while queued, the bet is automatically cancelled.
3. **Risk Management & Liability Caps:**
   * Automated global exposure limits per match and market to prevent platform insolvency on long-shot accumulators.
4. **Idempotent API Operations:**
   * Every bet placement and withdrawal must require an `Idempotency-Key` (UUIDv4) header to prevent duplicate charges during network retries.
5. **Cryptographic Provably Fair Verification:**
   * Casino and Virtual rounds commit an SHA-256 hash of the `ServerSeed` before betting begins, revealing the raw seed after the round for client verification.
6. **Regulatory Compliance & Tax Automation:**
   * Automated Withholding Tax (WHT) deduction on winnings (e.g. 20% BCLB standard).
   * Mandatory KYC flags, self-exclusion, and deposit limit controls.

---

## 🗺️ Step-by-Step Implementation Roadmap

```
Phase 1: Infrastructure & Database Consolidation
   ├── Task 1.1: Root Docker Environment Setup
   ├── Task 1.2: PostgreSQL Database Migrations
   └── Task 1.3: Unified Environment Configuration

Phase 2: Core Go Backend Services Setup
   ├── Task 2.1: API Gateway & Wallet Service Validation
   ├── Task 2.2: Betting Engine & Sportradar/Free Odds Ingest
   └── Task 2.3: Provably Fair Crash WebSocket Service

Phase 3: Frontend Modernization & API Integration
   ├── Task 3.1: Upgrade BETTING-3-R to Vite + React 18 + TS
   ├── Task 3.2: Connect Redux Toolkit to Go API Gateway
   └── Task 3.3: Wire Live Odds & Betslip Submissions

Phase 4: Live Virtual Games Engine
   ├── Task 4.1: 90-Second Virtual Sports Scheduler
   ├── Task 4.2: Poisson Outcome & Event Generator
   └── Task 4.3: Frontend 2D Match Tracker Canvas

Phase 5: Python Machine Learning Service
   ├── Task 5.1: Package Models as Background Worker
   └── Task 5.2: Expose AI +EV Insights API

Phase 6: Stress Testing, Security Hardening & Launch
   ├── Task 6.1: Run k6 High-Concurrency Load Tests (100k Users)
   ├── Task 6.2: Penetration Testing & Wallet Audit
   └── Task 6.3: Production Deployment (Cloudflare + Docker)
```

---

### Phase 1: Infrastructure & Database Consolidation

#### Step 1.1: Root Docker Environment
Ensure PostgreSQL 15, Redis 7, and NATS JetStream run seamlessly via Docker:
```yaml
# docker-compose.yml
version: '3.8'
services:
  postgres:
    image: postgres:15-alpine
    container_name: betting_postgres
    environment:
      POSTGRES_USER: betting_user
      POSTGRES_PASSWORD: betting_password
      POSTGRES_DB: betting_platform
    ports:
      - "5432:5432"
    volumes:
      - postgres_data:/var/lib/postgresql/data

  redis:
    image: redis:7-alpine
    container_name: betting_redis
    ports:
      - "6379:6379"

  nats:
    image: nats:latest
    container_name: betting_nats
    ports:
      - "4222:4222"
      - "8222:8222"

volumes:
  postgres_data:
```

#### Step 1.2: Run SQL Migrations
Apply the full relational schema from `lets-bet/migrations/`:
```bash
# 1. Start containers
docker-compose up -d

# 2. Run migrations
docker exec -i betting_postgres psql -U betting_user -d betting_platform < lets-bet/scripts/schema.sql
```

---

### Phase 2: Core Go Backend Services Setup

The backend in `lets-bet` is divided into distinct microservices / executables:

| Service | Directory | Port | Responsibility |
| :--- | :--- | :--- | :--- |
| **Gateway** | `lets-bet/cmd/gateway/` | `:8080` | Public REST/WebSocket API, JWT Auth, Rate Limiting |
| **Wallet** | `lets-bet/cmd/wallet/` | `:8081` | Atomic balance debit/credit, transaction history |
| **Engine** | `lets-bet/cmd/engine/` | `:8082` | Bet placement validation, odds rules, market locks |
| **Games** | `lets-bet/cmd/games/` | `:8083` | Provably Fair Crash/Aviator WebSocket loop |
| **Settlement** | `lets-bet/cmd/settlement/` | `:8084` | Match outcome resolution, winnings payout, tax deductions |

#### Step 2.1: Build and Run Backend Services
```bash
cd lets-bet
make build
make run-all
# Alternatively:
go run cmd/gateway/main.go
```
Verify health endpoints:
```bash
curl http://localhost:8080/health
```

---

### Phase 3: Frontend Modernization & API Integration

`BETTING-3-R` provides the full UI. To make it production-ready:

1. **Migrate Build System to Vite:**
   * Replace Create-React-App (`react-scripts`) with `@vitejs/plugin-react`.
   * Eliminate old Webpack polyfills (`config-overrides.js`, `https-browserify`, `stream-http`).
2. **Hook Redux Toolkit to Gateway Endpoints:**
   * `authSlice.ts`: Connect login/registration to `POST /api/v1/auth/login`.
   * `walletSlice.ts`: Connect balance polling and deposit triggers to `GET /api/v1/users/me/wallet`.
   * `activeBetSlice.ts`: Submit betslip selections to `POST /api/v1/bets`.
3. **Establish WebSocket Connection for Live Odds:**
   * Connect client to `ws://localhost:8080/ws/odds` for real-time odds flashing.

---

### Phase 4: Live Virtual Games Engine

Virtual games require an automated perpetual loop:

#### Step 4.1: The 90-Second Match Cycle (`lets-bet/internal/virtualsports/`)
1. **00:00 - 00:45 (Betting Phase):**
   * Generate two teams with strength attributes (Attack, Defense, Form).
   * Generate 1X2, Over/Under, and GG/NG odds.
   * Accept user bets.
2. **00:45 - 01:30 (Live Simulation Phase):**
   * Generate total goals via Bivariate Poisson model.
   * Generate chronological events (goals, cards, near misses).
   * Stream events over WebSocket room `/ws/virtuals`.
3. **01:30 - 01:35 (Instant Settlement Phase):**
   * Trigger `SettlementService` to credit winners atomically.
   * Broadcast updated balances to connected clients.
   * Schedule the next fixture immediately.

#### Step 4.2: Frontend 2D Match Tracker
* Implement an HTML5 Canvas component in React:
  * Green pitch layout with radar zones.
  * Ball tracking animation triggered by incoming WebSocket event payloads.
  * Goal alert overlay with real-time score counter.

---

### Phase 5: Python Machine Learning Intelligence Worker

1. **Decouple ML from HTTP Server:**
   * Convert `SportsBetting-Website/backend/algos/NBAModel.py` and `NFLModel.py` into a background worker script.
2. **Execution Schedule (Cron / Celery):**
   * Every morning at 06:00 UTC, fetch upcoming match schedules from The-Odds-API.
   * Run polynomial regression against historical SDQL performance data.
   * Identify betting markets where model probability > bookmaker implied probability (+EV).
3. **Store Predictions:**
   * Write predictions directly to PostgreSQL table `ai_predictions`.
   * Display "+EV Value Pick" badges on the corresponding match cards in `BETTING-3-R`.

---

### Phase 6: Load Testing, Hardening & Production Launch

#### Step 6.1: Run k6 Concurrency Benchmarks
Use the load testing scripts in `lets-bet/loadtests/k6/`:
```bash
# Test wallet operations under 10,000 concurrent players
k6 run --vus 10000 --duration 10m lets-bet/loadtests/k6/basic-load-test.js

# Test live bet placement under peak match rush
k6 run --vus 10000 --duration 10m lets-bet/loadtests/k6/sports-betting-load-test.js
```
*Target Thresholds:* Bet placement latency $< 200\text{ms}$, wallet balance update $< 50\text{ms}$, 0% double-spend error rate.

#### Step 6.2: Security Hardening Checklist
* [ ] Enforce rate limits via Redis (max 30 requests/sec per IP, max 5 bets/sec).
* [ ] Verify CORS policy (whitelist frontend production domain only).
* [ ] Set withdrawal approval threshold (automated for $<\$200$, manual review for $\ge \$200$).
* [ ] Audit Provably Fair seed generation using Go's `crypto/rand`.
* [ ] Enable database backup cron to encrypted offsite S3 buckets.

---

## 📂 Consolidated Target Folder Structure

```
supper_bet/
├── README.md                      # This Master Blueprint
├── docker-compose.yml             # Postgres 15, Redis 7, NATS JetStream
├── .env.example                   # Master environment template
│
├── backend/                       # CORE HIGH-CONCURRENCY GO ENGINE (from lets-bet)
│   ├── cmd/
│   │   ├── gateway/               # API Gateway & WebSockets
│   │   ├── wallet/                # Double-entry ledger service
│   │   ├── engine/                # Betting rules & validation
│   │   ├── games/                 # Crash & Provably Fair engine
│   │   └── settlement/            # Payouts & tax engine
│   ├── internal/
│   │   ├── core/                  # Domain entities & usecases
│   │   ├── virtualsports/         # 90-second Virtual Sports loop
│   │   ├── odds/                  # Odds feed clients (The-Odds-API / Sportradar)
│   │   └── security/              # Fraud checks, compliance, audit logs
│   ├── migrations/                # Database SQL migrations
│   └── Makefile                   # Build & test commands
│
├── frontend/                      # UNIFIED REACT + TS CLIENT (from BETTING-3-R)
│   ├── src/
│   │   ├── views/
│   │   │   ├── sports/            # Sportsbook, Live In-Play, Betslip
│   │   │   ├── virtuals/          # Virtual Football & 2D Match Tracker
│   │   │   ├── casino/            # 9 Casino games (Crash, Blackjack, etc.)
│   │   │   └── profile/           # Wallet, Deposits, Transactions, KYC
│   │   ├── store/                 # Redux Toolkit state management
│   │   └── hooks/                 # WebSocket & Web3 hooks
│   ├── vite.config.ts             # High-speed Vite build config
│   └── package.json
│
├── ml-engine/                     # AI PREDICTIVE ANALYTICS (from SportsBetting-Website)
│   ├── models/                    # NBA & NFL Polynomial Regression models
│   ├── worker.py                  # Scheduled odds scraper & +EV calculator
│   └── requirements.txt
│
└── tests/                         # k6 LOAD & STRESS SCRIPTS
    └── k6/
        ├── basic-load-test.js
        └── sports-betting-load-test.js
```

---

## ⚡ Quickstart Commands

To boot up the unified local platform:

```bash
# 1. Start core infrastructure
docker-compose up -d

# 2. Build and start backend engine
cd backend
make run-all

# 3. Start modern frontend development server
cd ../frontend
npm install
npm run dev

# 4. Open application in browser
# http://localhost:3000
```
