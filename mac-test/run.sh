#!/bin/bash
# Tests FluidAudio (Parakeet and speaker detection on Apple silicon) with recordings from
# a Whishper server, and compares the result with the transcripts on that server.
#
#   ./run.sh http://<whishper-server>:8081 <transcription id>...
#
# The first start runs setup.sh, which builds and downloads everything that is needed.
#
# Summaries come from the Ollama on this Mac. SUMMARY_MODEL=<name> ./run.sh ... tries
# another model than gemma4:12b.
#
# The recordings only travel between the server and this Mac. Code and models are
# downloaded from GitHub and Hugging Face. Everything stays in ./work, except the models
# FluidAudio manages itself, in ~/Library/Application Support/FluidAudio.
set -euo pipefail
cd "$(dirname "$0")"

fail() { echo "ERROR: $*" >&2; exit 1; }
step() { echo; echo "== $*"; }

[ $# -ge 2 ] || fail "usage: ./run.sh http://<whishper-server>:8081 <transcription id>..."
server=${1%/}; shift

export SUMMARY_MODEL=${SUMMARY_MODEL:-gemma4:12b}
./setup.sh
cli=$(cat work/fluidaudiocli.path)
mkdir -p work/audio work/results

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
export OLLAMA_ENDPOINT=localhost:11434 SUMMARY_TASK_SECTION=12000
rm -f work/results/*-summary.*
for id in "$@"; do
    step "$id: summary and action items with $SUMMARY_MODEL"
    out=work/results/$id-summary
    started=$(date +%s)
    if work/summarize "work/audio/$id.json" > "$out.part" 2> "$out.log"; then
        echo $(($(date +%s) - started)) > "$out.seconds"
        curl -fsS "http://$OLLAMA_ENDPOINT/api/ps" > "$out.ps" || true
        mv "$out.part" "$out.json"
    else
        cat "$out.log"
    fi
done
# Free the memory again.
curl -fsS "http://$OLLAMA_ENDPOINT/api/generate" -d "{\"model\":\"$SUMMARY_MODEL\",\"keep_alive\":0}" > /dev/null || true

step "Comparison"
python3 compare.py "$@" | tee work/results/report.md
echo
echo "Transcripts to read side by side: $(pwd)/work/results/<id>-*.txt"
echo "Summaries: $(pwd)/work/results/<id>-summary.md"
