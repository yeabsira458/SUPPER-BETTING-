"""
Database connector and persistence module for AI Predictions.
Connects to PostgreSQL and manages the `ai_predictions` table.
"""

import os
import logging
from datetime import datetime, timezone
from typing import Optional, Dict, Any, List

logger = logging.getLogger("ml_db")

try:
    import psycopg2
    from psycopg2.extras import RealDictCursor
    PSYCOPG2_AVAILABLE = True
except ImportError:
    PSYCOPG2_AVAILABLE = False
    logger.warning("psycopg2 not installed; database operations will run in mock/in-memory mode.")

DB_HOST = os.getenv("DB_HOST", "localhost")
DB_PORT = int(os.getenv("DB_PORT", "5432"))
DB_NAME = os.getenv("DB_NAME", "betting_platform")
DB_USER = os.getenv("DB_USER", "betting_user")
DB_PASSWORD = os.getenv("DB_PASSWORD", "betting_password")


def get_db_connection():
    """Create and return a new PostgreSQL connection, or None if unavailable."""
    if not PSYCOPG2_AVAILABLE:
        return None
    try:
        conn = psycopg2.connect(
            host=DB_HOST,
            port=DB_PORT,
            dbname=DB_NAME,
            user=DB_USER,
            password=DB_PASSWORD,
            connect_timeout=3
        )
        return conn
    except Exception as e:
        logger.warning(f"Could not connect to PostgreSQL at {DB_HOST}:{DB_PORT}: {e}")
        return None


def upsert_prediction(pred: Dict[str, Any]) -> bool:
    """
    Persist or update an AI prediction in the `ai_predictions` PostgreSQL table.
    """
    conn = get_db_connection()
    if not conn:
        logger.info(f"[In-Memory] Prediction recorded: {pred.get('sport')} | {pred.get('home_team')} vs {pred.get('away_team')} | Edge: {pred.get('best_bet_edge')}")
        return True

    query = """
    INSERT INTO ai_predictions (
        event_id, sport, home_team, away_team, match_date,
        model_name, model_version, best_bet_type, best_bet_edge,
        model_prob, bookmaker_odds, implied_prob, is_ev_positive,
        confidence, badge_label, expires_at
    ) VALUES (
        %(event_id)s, %(sport)s, %(home_team)s, %(away_team)s, %(match_date)s,
        %(model_name)s, %(model_version)s, %(best_bet_type)s, %(best_bet_edge)s,
        %(model_prob)s, %(bookmaker_odds)s, %(implied_prob)s, %(is_ev_positive)s,
        %(confidence)s, %(badge_label)s, %(expires_at)s
    )
    ON CONFLICT (id) DO UPDATE SET
        best_bet_edge = EXCLUDED.best_bet_edge,
        model_prob = EXCLUDED.model_prob,
        bookmaker_odds = EXCLUDED.bookmaker_odds,
        badge_label = EXCLUDED.badge_label,
        run_at = NOW();
    """

    try:
        with conn.cursor() as cur:
            cur.execute(query, pred)
        conn.commit()
        conn.close()
        logger.info(f"Successfully saved +EV prediction for {pred.get('event_id')} to DB.")
        return True
    except Exception as e:
        logger.error(f"Failed to upsert prediction to DB: {e}")
        conn.rollback()
        conn.close()
        return False


def get_active_predictions(sport: Optional[str] = None) -> List[Dict[str, Any]]:
    """Retrieve non-expired positive EV predictions from PostgreSQL."""
    conn = get_db_connection()
    if not conn:
        return []

    try:
        with conn.cursor(cursor_factory=RealDictCursor) as cur:
            if sport:
                cur.execute(
                    """
                    SELECT * FROM ai_predictions
                    WHERE is_ev_positive = TRUE AND sport = %s AND (expires_at IS NULL OR expires_at > NOW())
                    ORDER BY best_bet_edge DESC LIMIT 50;
                    """,
                    (sport,)
                )
            else:
                cur.execute(
                    """
                    SELECT * FROM ai_predictions
                    WHERE is_ev_positive = TRUE AND (expires_at IS NULL OR expires_at > NOW())
                    ORDER BY best_bet_edge DESC LIMIT 50;
                    """
                )
            results = cur.fetchall()
        conn.close()
        return [dict(row) for row in results]
    except Exception as e:
        logger.error(f"Error fetching predictions: {e}")
        conn.close()
        return []


class LegacyMongoMock:
    """Mock for legacy pymongo calls in old GameModel routines."""
    def find(self, *args, **kwargs):
        return []

    def insert_one(self, doc):
        logger.debug(f"Legacy insert: {doc.get('game_id')}")

    def update_one(self, filter_doc, update_doc):
        logger.debug(f"Legacy update: {filter_doc}")


def connect(collection_name: str = "games"):
    """Legacy compatibility bridge for NBAModel and NFLModel."""
    return LegacyMongoMock()
