from .GameModel import GameModel

try:
    from .NBAModel import NBAModel
except ImportError:
    NBAModel = None

try:
    from .NFLModel import NFLModel
except ImportError:
    NFLModel = None

__all__ = ["GameModel", "NBAModel", "NFLModel"]
