-- Revert financial columns back to DECIMAL(15,2)
ALTER TABLE wallets
    ALTER COLUMN balance       TYPE DECIMAL(15,2) USING balance::DECIMAL(15,2),
    ALTER COLUMN bonus_balance TYPE DECIMAL(15,2) USING bonus_balance::DECIMAL(15,2),
    ALTER COLUMN today_deposit TYPE DECIMAL(15,2) USING today_deposit::DECIMAL(15,2);

ALTER TABLE transactions
    ALTER COLUMN amount         TYPE DECIMAL(15,2) USING amount::DECIMAL(15,2),
    ALTER COLUMN balance_before TYPE DECIMAL(15,2) USING balance_before::DECIMAL(15,2),
    ALTER COLUMN balance_after  TYPE DECIMAL(15,2) USING balance_after::DECIMAL(15,2);

ALTER TABLE bets
    ALTER COLUMN stake         TYPE DECIMAL(15,2) USING stake::DECIMAL(15,2),
    ALTER COLUMN potential_win TYPE DECIMAL(15,2) USING potential_win::DECIMAL(15,2),
    ALTER COLUMN actual_win    TYPE DECIMAL(15,2) USING actual_win::DECIMAL(15,2),
    ALTER COLUMN tax_amount    TYPE DECIMAL(15,2) USING tax_amount::DECIMAL(15,2);

ALTER TABLE game_bets
    ALTER COLUMN amount TYPE DECIMAL(15,2) USING amount::DECIMAL(15,2),
    ALTER COLUMN payout TYPE DECIMAL(15,2) USING payout::DECIMAL(15,2);

ALTER TABLE games
    ALTER COLUMN min_bet TYPE DECIMAL(15,2) USING min_bet::DECIMAL(15,2),
    ALTER COLUMN max_bet TYPE DECIMAL(15,2) USING max_bet::DECIMAL(15,2);
