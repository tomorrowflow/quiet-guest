#!/bin/bash
# Tests FluidAudio (Parakeet and speaker detection on Apple silicon) with recordings from
# a Whishper server, and compares the result with the transcripts on that server.
#
#   ./run.sh http://<whishper-server>:8081 <transcription id>...
#
# Summaries come from the Ollama on this Mac. SUMMARY_MODEL=<name> ./run.sh ... tries
# another model than gemma4:12b.
#
# The recordings only travel between the server and this Mac. Code and models are
# downloaded from GitHub and Hugging Face. Everything stays in ./work, except the models
# FluidAudio manages itself, in ~/Library/Application Support/FluidAudio.
set -euo pipefail
cd "$(dirname "$0")"

FLUIDAUDIO_VERSION=v0.18.8
PRIMELINE=https://huggingface.co/ValentinWeyer/parakeet-primeline-de-coreml/resolve/d912a28d658a93c7eba99760d52a462f1bd3810a

fail() { echo "ERROR: $*" >&2; exit 1; }
step() { echo; echo "== $*"; }

[ $# -ge 2 ] || fail "usage: ./run.sh http://<whishper-server>:8081 <transcription id>..."
server=${1%/}; shift

[ "$(uname -m)" = arm64 ] || fail "this needs a Mac with Apple silicon"
[ "$(sw_vers -productVersion | cut -d. -f1)" -ge 14 ] || fail "this needs macOS 14 or newer"
xcode-select -p > /dev/null 2>&1 || fail "install Apple's developer tools first: xcode-select --install"
swift_major=$(swift --version 2>/dev/null | sed -n 's/.*Swift version \([0-9]*\).*/\1/p' | head -1)
[ "${swift_major:-0}" -ge 6 ] || fail "this needs Swift 6 (Xcode 16 or newer), found: ${swift_major:-none}"
[ "$(df -g . | awk 'NR==2 {print $4}')" -ge 8 ] || fail "this needs about 8 GB of free disk space"

mkdir -p work/audio work/primeline work/results

step "Recordings from $server"
for id in "$@"; do
    [ -s "work/audio/$id.path" ] && continue
    curl -fsS "$server/api/transcriptions/$id" -o "work/audio/$id.json" || fail "cannot load $id from $server"
    # AVFoundation goes by the file extension, so it is kept.
    ext=$(python3 -c 'import json,os,sys; print(os.path.splitext(json.load(open(sys.argv[1]))["fileName"])[1])' "work/audio/$id.json")
    name=$(python3 -c 'import json,sys,urllib.parse; print(urllib.parse.quote(json.load(open(sys.argv[1]))["fileName"]))' "work/audio/$id.json")
    curl -f# "$server/api/video/$name" -o "work/audio/$id.part"
    mv "work/audio/$id.part" "work/audio/$id$ext"
    echo "work/audio/$id$ext" > "work/audio/$id.path"
done

step "FluidAudio $FLUIDAUDIO_VERSION (the first build takes a few minutes)"
[ -d work/FluidAudio ] || git clone -q --depth 1 --branch "$FLUIDAUDIO_VERSION" \
    https://github.com/FluidInference/FluidAudio.git work/FluidAudio
(cd work/FluidAudio && swift build -c release --product fluidaudiocli) > work/build.log 2>&1 \
    || { tail -20 work/build.log; fail "the build failed, see work/build.log"; }
cli=$(cd work/FluidAudio && swift build -c release --show-bin-path)/fluidaudiocli

step "German Parakeet model (1.2 GB)"
for part in Preprocessor Encoder Decoder JointDecisionv3; do
    for file in analytics/coremldata.bin coremldata.bin model.mil weights/weight.bin; do
        path="$part.mlmodelc/$file"
        [ -s "work/primeline/$path" ] && continue
        mkdir -p "$(dirname "work/primeline/$path")"
        curl -fL# "$PRIMELINE/$path" -o "work/primeline/$path.part"
        mv "work/primeline/$path.part" "work/primeline/$path"
    done
done
[ -s work/primeline/parakeet_vocab.json ] || curl -fsSL "$PRIMELINE/parakeet_vocab.json" -o work/primeline/parakeet_vocab.json

# measure <result name> <command>...: keeps the output and the peak memory in a log.
measure() {
    local out=work/results/$1; shift
    rm -f "$out.json"
    /usr/bin/time -l "$@" > "$out.log" 2>&1 || true
    [ -s "$out.json" ] || { tail -15 "$out.log"; fail "no result, see $out.log"; }
}

for id in "$@"; do
    audio=$(cat "work/audio/$id.path")
    if [ -z "${warm:-}" ]; then
        # macOS prepares each model for this chip the first time it is used, which can take
        # minutes and would distort the timings.
        step "First run, to prepare the models (not measured)"
        measure warmup-v3 "$cli" transcribe "$audio" --model-version v3 --output-json work/results/warmup-v3.json
        measure warmup-primeline "$cli" transcribe "$audio" --model-version v3 --local-model-dir work/primeline --output-json work/results/warmup-primeline.json
        measure warmup-speakers "$cli" process "$audio" --mode offline --output work/results/warmup-speakers.json
        warm=1
    fi
    step "$id: Parakeet v3"
    measure "$id-v3" "$cli" transcribe "$audio" --model-version v3 --language de --output-json "work/results/$id-v3.json"
    step "$id: Parakeet Primeline (German)"
    measure "$id-primeline" "$cli" transcribe "$audio" --model-version v3 --local-model-dir work/primeline --language de --output-json "work/results/$id-primeline.json"
    step "$id: speaker detection"
    measure "$id-speakers" "$cli" process "$audio" --mode offline --exclusive-segments --output "work/results/$id-speakers.json"
done

# Whishper's own summary code (backend/cmd/summarize), with the Ollama on this Mac. It gets
# the server's transcript, so that only the language model makes a difference.
export OLLAMA_ENDPOINT=localhost:11434 SUMMARY_MODEL=${SUMMARY_MODEL:-gemma4:12b} SUMMARY_TASK_SECTION=12000
rm -f work/results/*-summary.*
if ! curl -fsS -m 5 "http://$OLLAMA_ENDPOINT/api/version" > /dev/null 2>&1; then
    step "Summaries skipped: Ollama is not running on this Mac"
elif ! curl -fsS "http://$OLLAMA_ENDPOINT/api/show" -d "{\"model\":\"$SUMMARY_MODEL\"}" > /dev/null 2>&1; then
    step "Summaries skipped: run this first, then start again: ollama pull $SUMMARY_MODEL"
else
    for id in "$@"; do
        step "$id: summary and action items with $SUMMARY_MODEL"
        out=work/results/$id-summary
        started=$(date +%s)
        if ./summarize "work/audio/$id.json" > "$out.part" 2> "$out.log"; then
            echo $(($(date +%s) - started)) > "$out.seconds"
            curl -fsS "http://$OLLAMA_ENDPOINT/api/ps" > "$out.ps" || true
            mv "$out.part" "$out.json"
        else
            cat "$out.log"
        fi
    done
    # Free the memory again.
    curl -fsS "http://$OLLAMA_ENDPOINT/api/generate" -d "{\"model\":\"$SUMMARY_MODEL\",\"keep_alive\":0}" > /dev/null || true
fi

step "Comparison"
python3 compare.py "$@" | tee work/results/report.md
echo
echo "Transcripts to read side by side: $(pwd)/work/results/<id>-*.txt"
echo "Summaries: $(pwd)/work/results/<id>-summary.md"
