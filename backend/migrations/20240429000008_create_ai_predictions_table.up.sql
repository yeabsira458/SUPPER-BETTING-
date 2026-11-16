-- Migration: Create ai_predictions table
-- Purpose: Store +EV value picks produced by ml-engine/worker.py
--          Displayed as "Value Pick" badges on match cards in the frontend.

CREATE TABLE IF NOT EXISTS ai_predictions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Match identification
    event_id         VARCHAR(255) NOT NULL,  -- External ID from odds provider / sport_events.event_id
    sport            VARCHAR(50)  NOT NULL,  -- 'nba', 'nfl', 'football', etc.
    home_team        VARCHAR(255) NOT NULL,
    away_team        VARCHAR(255) NOT NULL,
    match_date       TIMESTAMP WITH TIME ZONE NOT NULL,

    -- Model output
    model_name       VARCHAR(100) NOT NULL,  -- 'NBAModel' | 'NFLModel'
    model_version    VARCHAR(20)  NOT NULL DEFAULT '1.0.0',
    best_bet_type    VARCHAR(50)  NOT NULL,  -- 'home_moneyline' | 'away_spread' | 'over_total' | etc.
    best_bet_edge    NUMERIC(6,4) NOT NULL,  -- EV percentage, e.g. 0.0825 = 8.25%
    model_prob       NUMERIC(6,4) NOT NULL,  -- Model win probability (0.0 – 1.0)

    -- Live bookmaker line at time of analysis
    bookmaker_odds   NUMERIC(10,4) NOT NULL,  -- Decimal odds, e.g. 1.9100
    implied_prob     NUMERIC(6,4)  NOT NULL,  -- Bookmaker implied probability

    -- Display / UI metadata
    is_ev_positive   BOOLEAN NOT NULL DEFAULT TRUE,
    confidence       VARCHAR(10) NOT NULL DEFAULT 'MEDIUM', -- LOW | MEDIUM | HIGH
    badge_label      VARCHAR(100),  -- e.g. "+EV Pick · 8.25% Edge"

    -- Worker run provenance
    run_at           TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    expires_at       TIMESTAMP WITH TIME ZONE,  -- Match start time — after which badge is hidden

    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- ── Indexes ────────────────────────────────────────────────────────────────
CREATE INDEX IF NOT EXISTS idx_ai_predictions_event_id   ON ai_predictions(event_id);
CREATE INDEX IF NOT EXISTS idx_ai_predictions_sport      ON ai_predictions(sport);
CREATE INDEX IF NOT EXISTS idx_ai_predictions_match_date ON ai_predictions(match_date);
CREATE INDEX IF NOT EXISTS idx_ai_predictions_expires_at ON ai_predictions(expires_at);
CREATE INDEX IF NOT EXISTS idx_ai_predictions_ev         ON ai_predictions(is_ev_positive, best_bet_edge DESC);
