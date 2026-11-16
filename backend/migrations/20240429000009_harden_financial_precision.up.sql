-- Migration: Harden financial columns to fixed-point NUMERIC(18,4)
-- Rationale: Per architecture rules, all monetary amounts must use
--            fixed-point decimal precision (NUMERIC(18,4) in PostgreSQL)
--            to prevent floating-point rounding errors in the double-entry ledger.

-- wallets table
ALTER TABLE wallets
    ALTER COLUMN balance       TYPE NUMERIC(18,4) USING balance::NUMERIC(18,4),
    ALTER COLUMN bonus_balance TYPE NUMERIC(18,4) USING bonus_balance::NUMERIC(18,4),
    ALTER COLUMN today_deposit TYPE NUMERIC(18,4) USING today_deposit::NUMERIC(18,4);

-- transactions table
ALTER TABLE transactions
    ALTER COLUMN amount         TYPE NUMERIC(18,4) USING amount::NUMERIC(18,4),
    ALTER COLUMN balance_before TYPE NUMERIC(18,4) USING balance_before::NUMERIC(18,4),
    ALTER COLUMN balance_after  TYPE NUMERIC(18,4) USING balance_after::NUMERIC(18,4);

-- bets table
ALTER TABLE bets
    ALTER COLUMN stake         TYPE NUMERIC(18,4) USING stake::NUMERIC(18,4),
    ALTER COLUMN potential_win TYPE NUMERIC(18,4) USING potential_win::NUMERIC(18,4),
    ALTER COLUMN actual_win    TYPE NUMERIC(18,4) USING actual_win::NUMERIC(18,4),
    ALTER COLUMN tax_amount    TYPE NUMERIC(18,4) USING tax_amount::NUMERIC(18,4);

-- game_bets table
ALTER TABLE game_bets
    ALTER COLUMN amount  TYPE NUMERIC(18,4) USING amount::NUMERIC(18,4),
    ALTER COLUMN payout  TYPE NUMERIC(18,4) USING payout::NUMERIC(18,4);

-- games table (min/max bet limits)
ALTER TABLE games
    ALTER COLUMN min_bet TYPE NUMERIC(18,4) USING min_bet::NUMERIC(18,4),
    ALTER COLUMN max_bet TYPE NUMERIC(18,4) USING max_bet::NUMERIC(18,4);
