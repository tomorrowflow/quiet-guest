#!/bin/bash
# Prepares this Mac for run.sh: checks what is needed, builds the programs and downloads
# the models. Safe to run again; what is already there is kept.
#
#   ./setup.sh
#
# Everything goes into ./work, except the language model, which Ollama manages, and the
# models FluidAudio downloads by itself on the first run.
set -euo pipefail
cd "$(dirname "$0")"

FLUIDAUDIO_VERSION=v0.18.8
PRIMELINE=https://huggingface.co/ValentinWeyer/parakeet-primeline-de-coreml/resolve/d912a28d658a93c7eba99760d52a462f1bd3810a
GO_VERSION=1.27.5
GO_SHA256=fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0
SUMMARY_MODEL=${SUMMARY_MODEL:-gemma4:12b}
OLLAMA=http://localhost:11434

fail() { echo "ERROR: $*" >&2; exit 1; }
step() { echo; echo "== $*"; }

# Everything that is missing is listed at once.
missing=()
need() { missing+=("$1"); }
[ "$(uname -s)" = Darwin ] && [ "$(uname -m)" = arm64 ] || fail "this needs a Mac with Apple silicon"
[ "$(sw_vers -productVersion | cut -d. -f1)" -ge 14 ] || need "macOS 14 or newer"
if ! xcode-select -p > /dev/null 2>&1; then
    need "Apple's developer tools. Install them with: xcode-select --install"
else
    swift_major=$(swift --version 2> /dev/null | sed -n 's/.*Swift version \([0-9]*\).*/\1/p' | head -1) || true
    [ "${swift_major:-0}" -ge 6 ] || need "Swift 6, which comes with Xcode 16 or newer. Update Xcode or the developer tools."
fi
if [ ! -d /Applications/Ollama.app ] && ! command -v ollama > /dev/null; then
    need "Ollama, for the summaries. Get it from https://ollama.com/download"
fi
[ -d ../backend/cmd/summarize ] || need "the whole Whishper Reloaded repository, not only this folder. Get it with git clone."
free_gb=$(df -g . | awk 'NR==2 {print $4}')
if [ ! -e work/ready ] && [ "$free_gb" -lt 18 ]; then
    need "18 GB of free disk space. df reports $free_gb GB; Finder can show more, because it counts space that macOS can clear."
fi
if [ ${#missing[@]} -gt 0 ]; then
    echo "Before this can start, the Mac needs:" >&2
    printf '  - %s\n' "${missing[@]}" >&2
    exit 1
fi

mkdir -p work/primeline
[ -e work/ready ] || echo "The first setup downloads about 11 GB and builds two programs."

step "Summary program"
go=$PWD/work/go-$GO_VERSION/bin/go
if [ ! -x "$go" ]; then
    # A private copy of Go, so that nothing has to be installed on this Mac.
    archive=work/go.tar.gz
    curl -fL# "https://go.dev/dl/go$GO_VERSION.darwin-arm64.tar.gz" -o "$archive"
    echo "$GO_SHA256  $archive" | shasum -a 256 -c - > /dev/null || fail "the download of Go is damaged, please start again"
    rm -rf work/go "work/go-$GO_VERSION"
    tar -xzf "$archive" -C work
    mv work/go "work/go-$GO_VERSION"
    rm "$archive"
fi
(
    export GOPATH=$PWD/work/gopath GOCACHE=$PWD/work/gocache GOFLAGS=-modcacherw GOTOOLCHAIN=local CGO_ENABLED=0
    out=$PWD/work/summarize
    cd ../backend && "$go" build -o "$out" ./cmd/summarize
) || fail "building the summary program failed"

step "FluidAudio $FLUIDAUDIO_VERSION (the first build takes a few minutes)"
source=work/FluidAudio-$FLUIDAUDIO_VERSION
if [ ! -d "$source" ]; then
    rm -rf "$source.part"
    git clone -q --depth 1 -c advice.detachedHead=false --branch "$FLUIDAUDIO_VERSION" \
        https://github.com/FluidInference/FluidAudio.git "$source.part"
    mv "$source.part" "$source"
fi
(cd "$source" && swift build -c release --product fluidaudiocli) > work/build.log 2>&1 \
    || { tail -20 work/build.log; fail "the build failed, see work/build.log"; }
echo "$(cd "$source" && swift build -c release --show-bin-path)/fluidaudiocli" > work/fluidaudiocli.path

step "German Parakeet model (1.2 GB)"
files=parakeet_vocab.json
for part in Preprocessor Encoder Decoder JointDecisionv3; do
    for file in analytics/coremldata.bin coremldata.bin model.mil weights/weight.bin; do
        files="$files $part.mlmodelc/$file"
    done
done
for file in $files; do
    [ -s "work/primeline/$file" ] && continue
    mkdir -p "$(dirname "work/primeline/$file")"
    curl -fL# "$PRIMELINE/$file" -o "work/primeline/$file.part"
    mv "work/primeline/$file.part" "work/primeline/$file"
done

step "Language model $SUMMARY_MODEL"
if ! curl -fsS "$OLLAMA/api/version" > /dev/null 2>&1; then
    [ ! -d /Applications/Ollama.app ] || open -a Ollama
    for _ in $(seq 30); do
        curl -fsS "$OLLAMA/api/version" > /dev/null 2>&1 && break
        sleep 1
    done
    curl -fsS "$OLLAMA/api/version" > /dev/null 2>&1 || fail "Ollama is not running. Start it with: ollama serve"
fi
if ! curl -fsS "$OLLAMA/api/show" -d "{\"model\":\"$SUMMARY_MODEL\"}" > /dev/null 2>&1; then
    PATH=$PATH:/Applications/Ollama.app/Contents/Resources ollama pull "$SUMMARY_MODEL"
fi

touch work/ready
echo
echo "Ready."
