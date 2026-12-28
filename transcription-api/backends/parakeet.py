"""NVIDIA Parakeet TDT models, run through ONNX Runtime with onnx-asr.

Parakeet differs from Whisper in ways that show here: it takes no prompt, hotwords
or beam size, it recognizes the language by itself without reporting it, and it
hears a whole chunk at once, so long audio has to be cut up first.
"""

import os
import uuid
from typing import NamedTuple, Optional

import numpy as np

from .backend import Backend, Segment, Transcription

SAMPLE_RATE = 16000


class ParakeetModel(NamedTuple):
    repo: str
    revision: str
    languages: tuple


# Weights are CC-BY-4.0. Revisions are pinned, so a changed upload cannot break this.
PARAKEET_MODELS = {
    "parakeet-tdt-0.6b-v3": ParakeetModel(
        "istupakov/parakeet-tdt-0.6b-v3-onnx",
        "14bad591109f9512ad41f964d38c55b3c5d4a67e",
        (
            "bg", "cs", "da", "de", "el", "en", "es", "et", "fi", "fr", "hr", "hu", "it",
            "lt", "lv", "mt", "nl", "pl", "pt", "ro", "ru", "sk", "sl", "sv", "uk",
        ),
    ),
    "parakeet-tdt-0.6b-v2": ParakeetModel(
        "istupakov/parakeet-tdt-0.6b-v2-onnx",
        "13288b36e8b7a7e90d46f10cae60d9c5ec7b1d45",
        ("en",),
    ),
    # Parakeet v3 trained further on German by primeline.
    "parakeet-primeline": ParakeetModel(
        "Buttermilk03/parakeet-primeline-onnx",
        "2e2f9169c7030984cf0e9e35c0a68eadfac376e4",
        ("de",),
    ),
}

MAX_CHUNK_SECONDS = 24
BATCH_SIZE = 4
# Where audio may be cut (ms), and the silence that is dropped (ms, as in faster-whisper).
CUT_AT_SILENCE = 500
DROP_SILENCE = 2000
# A new segment starts after a sentence, or after a pause this long (seconds).
PAUSE = 1.0
# Tokens carry only a start time. This is how long the last one of a word may last.
LAST_TOKEN_SECONDS = 0.24


class ParakeetBackend(Backend):
    name = "parakeet"

    def __init__(self, model_size: str, device: str = "cpu"):
        self.model_size = model_size
        self.device = device
        self.model = None
        self.__post_init__()

    def supported_model_sizes(self) -> list[str]:
        return list(PARAKEET_MODELS)

    def model_path(self) -> str:
        return os.path.join(os.environ["WHISPER_MODELS_DIR"], self.model_size)

    def _marker(self) -> str:
        # The GPU and the CPU use different weights of the same model.
        return os.path.join(self.model_path(), f".complete-{self.device}")

    def is_model_cached(self) -> bool:
        return os.path.exists(self._marker())

    def get_model(self) -> None:
        if self.is_model_cached():
            return
        from huggingface_hub import snapshot_download

        print(f"Downloading model {self.model_size}...", flush=True)
        spec = PARAKEET_MODELS[self.model_size]
        if self.device == "cuda":
            files = {"ignore_patterns": ["*int8*", "*fp16*", "*.md", ".gitattributes"]}
        else:
            # The 8-bit weights are several times smaller and faster on a CPU.
            files = {"allow_patterns": ["config.json", "vocab.txt", "*int8.onnx"]}
        snapshot_download(spec.repo, revision=spec.revision, local_dir=self.model_path(), **files)
        # Written last, so that an interrupted download is resumed.
        open(self._marker(), "w").close()

    def load(self) -> None:
        if self.device == "cuda":
            # torch, used for diarization, brings its own CUDA libraries and cannot be
            # imported once ONNX Runtime has loaded the system's. The other way round works.
            try:
                import torch  # noqa: F401
            except ImportError:
                pass
        import onnx_asr
        import onnxruntime as rt

        options = rt.SessionOptions()
        options.log_severity_level = 3  # errors only
        providers: list = ["CPUExecutionProvider"]
        if self.device == "cuda":
            if "CUDAExecutionProvider" not in rt.get_available_providers():
                raise RuntimeError("Parakeet on the GPU needs onnxruntime-gpu (see Dockerfile.gpu)")
            # Grow by what is needed; the default doubles the reserved memory each time.
            providers.insert(0, ("CUDAExecutionProvider", {"arena_extend_strategy": "kSameAsRequested"}))
        else:
            options.intra_op_num_threads = int(os.environ.get("CPU_THREADS", 4))
        self.model = onnx_asr.load_model(
            "nemo-conformer-tdt",
            self.model_path(),
            quantization=None if self.device == "cuda" else "int8",
            sess_options=options,
            providers=providers,
        ).with_timestamps()

    def transcribe(
        self,
        input: np.ndarray,
        silent: bool = False,
        language: Optional[str] = None,
        beam_size: int = 5,
        initial_prompt: Optional[str] = None,
        hotwords: Optional[list[str]] = None,
        vad_filter: bool = False,
        vad_threshold: Optional[float] = None,
        vad_min_speech_duration_ms: Optional[int] = None,
        vad_min_silence_duration_ms: Optional[int] = None,
        progress_callback=None,
        diarize: bool = False,
        hf_token: Optional[str] = None,
        min_speakers: Optional[int] = None,
        max_speakers: Optional[int] = None,
    ) -> Transcription:
        """Transcribe with word timings. beam_size, initial_prompt and hotwords have no
        counterpart in Parakeet and are ignored."""
        assert self.model is not None
        languages = PARAKEET_MODELS[self.model_size].languages
        if language and language not in languages:
            raise ValueError(f"{self.model_size} does not support the language '{language}'")

        duration = len(input) / SAMPLE_RATE
        chunks = _chunks(
            input, vad_filter, vad_threshold, vad_min_speech_duration_ms, vad_min_silence_duration_ms
        )
        segments: list[Segment] = []
        for i in range(0, len(chunks), BATCH_SIZE):
            batch = chunks[i : i + BATCH_SIZE]
            results = self.model.recognize([input[s:e] for s, e in batch], sample_rate=SAMPLE_RATE)
            for (start, end), result in zip(batch, results):
                words = _words(result.tokens or [], result.timestamps or [], start / SAMPLE_RATE, end / SAMPLE_RATE)
                segments.extend(_segments(words))
            if progress_callback is not None:
                progress_callback(min(batch[-1][1] / len(input), 1.0), None)

        text = " ".join(" ".join(s["text"] for s in segments).split())
        if diarize:
            from .diarize import assign_speakers

            segments = assign_speakers(
                input, segments, hf_token=hf_token,
                min_speakers=min_speakers, max_speakers=max_speakers, device=self.device,
            )
        return {
            "text": text,
            "language": language or _detect_language(text, languages),
            "duration": duration,
            "segments": segments,
        }


def _chunks(
    audio: np.ndarray,
    vad_filter: bool,
    threshold: Optional[float],
    min_speech_ms: Optional[int],
    min_silence_ms: Optional[int],
) -> list[tuple[int, int]]:
    """Cut the audio at pauses into (start, end) samples of at most MAX_CHUNK_SECONDS.

    Chunks are made as long as possible, because Parakeet starts a new sentence at each
    one. With vad_filter, silence longer than min_silence_ms is dropped; without it,
    everything is kept and voice detection only decides where to cut.
    """
    from faster_whisper.vad import VadOptions, get_speech_timestamps

    if len(audio) == 0:
        return []
    drop_ms = DROP_SILENCE if min_silence_ms is None else min_silence_ms
    speech = get_speech_timestamps(
        audio,
        VadOptions(
            threshold=0.5 if threshold is None else threshold,
            min_speech_duration_ms=min_speech_ms or 0,
            min_silence_duration_ms=min(CUT_AT_SILENCE, drop_ms),
            max_speech_duration_s=MAX_CHUNK_SECONDS,
            speech_pad_ms=200,
        ),
    )
    spans = [(int(s["start"]), int(s["end"])) for s in speech]
    max_gap = drop_ms * SAMPLE_RATE // 1000
    if not vad_filter:
        cuts = [(a[1] + b[0]) // 2 for a, b in zip(spans, spans[1:])]
        spans = list(zip([0] + cuts, cuts + [len(audio)]))

    limit = MAX_CHUNK_SECONDS * SAMPLE_RATE
    chunks: list[tuple[int, int]] = []
    for start, end in spans:
        if chunks and start - chunks[-1][1] <= max_gap and end - chunks[-1][0] <= limit:
            chunks[-1] = (chunks[-1][0], end)
            continue
        parts = max(1, -(-(end - start) // limit))
        edges = [start + (end - start) * k // parts for k in range(parts + 1)]
        chunks.extend((a, b) for a, b in zip(edges, edges[1:]) if b > a)
    return chunks


def _words(tokens: list[str], times: list[float], offset: float, chunk_end: float) -> list[dict]:
    """Join subword tokens to words, keeping Whisper's leading space on each."""
    words: list[dict] = []
    for token, time in zip(tokens, times):
        start = min(offset + time, chunk_end)
        if words and not token.startswith(" "):
            words[-1]["word"] += token
            # Punctuation is often emitted late, in the pause after the word.
            if any(c.isalnum() for c in token):
                words[-1]["last"] = start
        else:
            words.append({"word": token if token.startswith(" ") else " " + token, "start": start, "last": start})
    words = [w for w in words if w["word"].strip()]
    for i, word in enumerate(words):
        following = words[i + 1]["start"] if i + 1 < len(words) else chunk_end
        end = max(word["start"], min(word.pop("last") + LAST_TOKEN_SECONDS, following))
        word["start"], word["end"] = round(word["start"], 3), round(end, 3)
    return words


def _ends_sentence(word: str, following: str) -> bool:
    word, following = word.strip(), following.strip()
    if word.endswith(("?", "!", "…")):
        return True
    # "am 3. Mai" and "z. B." are not sentence ends.
    stem = word[:-1]
    return word.endswith(".") and not stem.isdigit() and len(stem) > 1 and not following[:1].islower()


def _segments(words: list[dict]) -> list[Segment]:
    segments: list[Segment] = []
    current: list[dict] = []
    for i, word in enumerate(words):
        current.append(word)
        following = words[i + 1] if i + 1 < len(words) else None
        if (
            following is None
            or following["start"] - word["end"] >= PAUSE
            or _ends_sentence(word["word"], following["word"])
        ):
            segments.append(
                {
                    "id": uuid.uuid4().hex,
                    "text": "".join(w["word"] for w in current),
                    "start": current[0]["start"],
                    "end": current[-1]["end"],
                    "words": current,
                }
            )
            current = []
    return segments


def _detect_language(text: str, languages: tuple) -> str:
    """Parakeet does not say which language it heard, so read it off the transcript."""
    if len(languages) == 1:
        return languages[0]
    if not text:
        return "en"
    from py3langid.langid import MODEL_FILE, LanguageIdentifier

    identifier = LanguageIdentifier.from_pickled_model(MODEL_FILE)
    identifier.set_languages(list(languages))
    return identifier.classify(text[:20000])[0]
