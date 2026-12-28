"""Compares FluidAudio's results with the transcripts of the Whishper server (see run.sh).

Needs only the Python that comes with Apple's developer tools (3.9).
"""

import json
import os
import platform
import re
import subprocess
import sys
from collections import Counter

RESULTS = "work/results"
MODELS = {"v3": "Parakeet v3", "primeline": "Parakeet Primeline"}


def load(path):
    with open(path) as f:
        return json.load(f)


def normalize(text):
    return re.sub(r"[^\w\s]", " ", text.lower()).split()


def distance(a, b):
    """Word edits between a and b. Only a band around the diagonal is searched; the
    result is exact once it is not larger than the band."""
    band = max(64, len(a) // 6, 2 * abs(len(a) - len(b)))
    far = len(a) + len(b)
    while True:
        previous = [j if j <= band else far for j in range(len(b) + 1)]
        for i, word in enumerate(a, 1):
            current = [far] * (len(b) + 1)
            low, high = max(1, i - band), min(len(b), i + band)
            left = current[0] = i if i <= band else far
            if low > 1:
                left = far
            for j in range(low, high + 1):
                best = previous[j - 1] + (word != b[j - 1])
                if previous[j] < best:
                    best = previous[j] + 1
                if left < best:
                    best = left + 1
                current[j] = left = best
            previous = current
        if previous[-1] <= band or band >= max(len(a), len(b)):
            return previous[-1]
        band *= 2


def speaker_at(turns, time):
    """The speaker at a time, or the nearest one when nobody is speaking."""
    if not turns:
        return None
    return min(turns, key=lambda t: max(t[0] - time, time - t[1], 0))[2]


def match_speakers(pairs):
    """Matches detected to known speakers one to one, largest overlap first."""
    names, taken = {}, set()
    for (found, known), _ in Counter(pairs).most_common():
        if found not in names and known not in taken:
            names[found] = known
            taken.add(known)
    return names


def peak_memory(log):
    with open(log, errors="replace") as f:
        match = re.search(r"(\d+)\s+peak memory footprint", f.read())
    return f"{int(match.group(1)) / 1e9:.1f} GB" if match else "?"


def clock(seconds):
    return f"{int(seconds) // 60:02d}:{int(seconds) % 60:02d}"


def write_transcript(path, words):
    """words: (start, text, speaker). A new line starts when the speaker changes."""
    with open(path, "w") as f:
        last = None
        for start, text, speaker in words:
            if speaker != last:
                f.write(f"\n\n[{clock(start)}] {speaker}:")
                last = speaker
            f.write(" " + text.strip())
        f.write("\n")


def summary_row(tid):
    base = f"{RESULTS}/{tid}-summary"
    if not os.path.exists(base + ".json"):
        return "| Summary | - | - | - | not created |"
    s = load(base + ".json")
    with open(base + ".seconds") as f:
        took = int(f.read())
    memory = "?"
    for m in (load(base + ".ps").get("models") or []) if os.path.getsize(base + ".ps") else []:
        if m["name"] == s["model"]:
            memory = f"{m['size'] / 1e9:.1f} GB, {100 * m['size_vram'] / m['size']:.0f}% on the GPU"
    items = s["actionItems"]
    with open(base + ".md", "w") as f:
        f.write(f"# Summary ({s['model']})\n\n{s['overview']}\n\n## Action items\n\n")
        for a in items:
            due = f" ({a['due']})" if a["due"] else ""
            check = "" if a["quote"] else " [source not found]"
            f.write(f"- {a['owner'] or '?'}: {a['task']}{due}{check}\n")
        for title, key in (("Decisions", "decisions"), ("Topics", "topics"), ("Open questions", "openQuestions")):
            f.write(f"\n## {title}\n\n")
            for p in s[key]:
                f.write(f"- {p['title'] + ': ' if p.get('title') else ''}{p['text']}\n")
    return (
        f"| Summary, {s['model']} | {took} s | - | {memory} | {len(items)} action items "
        f"({sum(bool(a['quote']) for a in items)} with source), {len(s['decisions'])} decisions, {len(s['topics'])} topics |"
    )


def compare(tid):
    reference = load(f"work/audio/{tid}.json")
    names = reference.get("speakerNames") or {}
    known = [
        (w["start"], w["end"], w["word"], names.get(s.get("speaker"), s.get("speaker") or "?"))
        for s in reference["result"]["segments"]
        for w in s.get("words") or []
    ]
    server_model = reference["modelSize"]
    expected = normalize(reference["result"]["text"])
    duration = reference["result"]["duration"]

    speakers = load(f"{RESULTS}/{tid}-speakers.json")
    turns = [(s["startTimeSeconds"], s["endTimeSeconds"], s["speakerId"]) for s in speakers["segments"]]
    pairs = [(speaker_at(turns, (start + end) / 2), name) for start, end, _, name in known]
    matched = match_speakers(pairs)
    agree = sum(matched.get(found) == name for found, name in pairs)

    print(f"\n## {tid}: {clock(duration)} minutes, {len(set(n for *_, n in known))} speakers\n")
    print("| Step | Time | Speed | Peak memory | Result |")
    print("|---|---|---|---|---|")
    write_transcript(f"{RESULTS}/{tid}-server.txt", [(s, w, n) for s, _, w, n in known])
    for key, label in MODELS.items():
        result = load(f"{RESULTS}/{tid}-{key}.json")
        got = normalize(result["text"])
        took = result["processingTimeSeconds"]
        print(
            f"| {label} | {took:.0f} s | {duration / took:.0f}x | {peak_memory(f'{RESULTS}/{tid}-{key}.log')} "
            f"| {100 * distance(expected, got) / max(1, len(expected)):.1f}% of the words differ from {server_model} "
            f"({len(got)} words, server {len(expected)}) |"
        )
        words = []
        for w in result["wordTimings"]:
            found = speaker_at(turns, (w["startTime"] + w["endTime"]) / 2)
            words.append((w["startTime"], w["word"], matched.get(found, f"extra speaker {found}")))
        write_transcript(f"{RESULTS}/{tid}-{key}.txt", words)
    took = speakers["processingTimeSeconds"]
    print(
        f"| Speaker detection | {took:.0f} s | {duration / took:.0f}x | {peak_memory(f'{RESULTS}/{tid}-speakers.log')} "
        f"| {len(set(t[2] for t in turns))} speakers found, {100 * agree / max(1, len(pairs)):.1f}% of the words "
        f"have the same speaker as on the server |"
    )
    print(summary_row(tid))


def main():
    try:
        chip = subprocess.run(
            ["sysctl", "-n", "machdep.cpu.brand_string"], capture_output=True, text=True
        ).stdout.strip()
    except OSError:
        chip = platform.machine()
    print(f"# FluidAudio on {chip}, macOS {platform.mac_ver()[0]}")
    for tid in sys.argv[1:]:
        compare(tid)
    print(
        "\nThe server's transcripts contain mistakes too, so these numbers show how much the "
        "results differ, not how many errors they have."
    )


if __name__ == "__main__":
    main()
