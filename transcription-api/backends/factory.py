from .backend import Backend
from .fasterwhisper import FasterWhisperBackend
from .parakeet import PARAKEET_MODELS, ParakeetBackend


def create_backend(model_size: str, device: str = "cpu") -> Backend:
    """The backend that runs the given model."""
    if model_size in PARAKEET_MODELS:
        return ParakeetBackend(model_size=model_size, device=device)
    return FasterWhisperBackend(model_size=model_size, device=device)
