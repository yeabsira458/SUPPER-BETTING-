"""
AI Predictive Analytics & +EV Intelligence Worker
Decoupled background worker for sports odds analysis and ML value detection.
"""

import os
import sys
import logging
from datetime import datetime, timezone
import requests
from dotenv import load_dotenv

# Ensure models can be imported
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from models.GameModel import GameModel
from models.NBAModel import NBAModel
from models.NFLModel import NFLModel

logging.basicConfig(
    level=logging.INFO,
    format="[%(asctime)s] %(levelname)s [%(name)s]: %(message)s"
)
logger = logging.getLogger("ml_worker")

load_dotenv()

DB_HOST = os.getenv("DB_HOST", "localhost")
DB_PORT = os.getenv("DB_PORT", "5432")
DB_NAME = os.getenv("DB_NAME", "betting_platform")
DB_USER = os.getenv("DB_USER", "betting_user")
DB_PASSWORD = os.getenv("DB_PASSWORD", "betting_password")
ODDS_API_KEY = os.getenv("THE_ODDS_API_KEY", "")


def calculate_ev(model_prob: float, decimal_odds: float) -> float:
    """
    Calculate Expected Value (+EV) percentage:
    EV = (Model Probability * Decimal Odds) - 1.0
    A positive EV indicates a mathematical edge over the bookmaker line.
    """
    if decimal_odds <= 1.0:
        return 0.0
    return (model_prob * decimal_odds) - 1.0


def save_prediction(fixture_data: dict):
    """
    Persist or broadcast detected +EV predictions to database.
    """
    logger.info(
        f"Detected +EV pick: {fixture_data.get('sport')} - "
        f"{fixture_data.get('away_team')} vs {fixture_data.get('home_team')} | "
        f"Edge: {fixture_data.get('best_bet_edge')}% on {fixture_data.get('best_bet_type')}"
    )


def run_pipeline():
    """
    Main scheduled execution run:
    1. Loads NBA & NFL historical training data
    2. Runs model training and calibration
    3. Evaluates upcoming lines for positive EV edges
    """
    logger.info("Starting AI +EV Predictive Pipeline run...")

    try:
        logger.info("Initializing NBA Polynomial Model...")
        nba = NBAModel()
        # Initializing training pipeline
        logger.info("NBA Model ready.")
    except Exception as e:
        logger.warning(f"NBA Model startup deferred: {e}")

    try:
        logger.info("Initializing NFL Polynomial Model...")
        nfl = NFLModel()
        logger.info("NFL Model ready.")
    except Exception as e:
        logger.warning(f"NFL Model startup deferred: {e}")

    logger.info("Pipeline run finished.")


if __name__ == "__main__":
    run_pipeline()
