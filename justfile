# star-arrival dev tasks. `just` lists them.

set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

# Every build and test is cgo-free.
export CGO_ENABLED := "0"

# The tag at HEAD, or the last tag and how far past it, or the commit.
version := `git describe --tags --always --dirty 2>/dev/null || echo dev`

default:
    @just --list

# Build bin/star-arrival.exe. Works from Linux, WSL or macOS.
build:
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.version={{version}}" -o bin/star-arrival.exe ./cmd/star-arrival

# From WSL: build, close any copy running in Windows, and start the new one.
run: build
    #!/usr/bin/env bash
    set -euo pipefail
    if ! command -v wslpath >/dev/null || ! command -v cmd.exe >/dev/null; then
        echo "just run needs WSL; copy bin/star-arrival.exe to a Windows PC instead" >&2
        exit 1
    fi
    exe=$PWD/bin/star-arrival.exe
    # cmd.exe complains about starting in a Linux folder.
    cd "$(wslpath 'C:\')"
    dir=$(cmd.exe /c 'echo %LOCALAPPDATA%' | tr -d '\r')\\StarArrival
    to=$(wslpath "$dir")
    mkdir -p "$to"
    # Any copy counts, wherever it was started from: a browser names a second
    # download "star-arrival (1).exe". Forced, because a program with only a
    # tray icon does not answer a polite request; its old icon goes when the
    # mouse passes over it.
    ours='IMAGENAME eq star-arrival*'
    running() { tasklist.exe /NH /FI "$ours" 2>/dev/null | grep -qi '^star-arrival'; }
    if running; then
        echo "closing the copy that is running"
        taskkill.exe /F /FI "$ours" >/dev/null 2>&1 || true
        # A new copy that starts before the old one is gone closes itself.
        for try in {1..20}; do
            if ! running; then break; fi
            if [ "$try" = 20 ]; then echo "it would not close; quit it from the tray, then try again" >&2; exit 1; fi
            sleep .5
        done
    fi
    cp "$exe" "$to/star-arrival.exe"
    cmd.exe /c start "" "$dir\\star-arrival.exe"
    sleep 1
    if ! running; then echo "it closed again right after starting" >&2; exit 1; fi
    echo "started {{version}} from $dir"

alias dev := run

# A version with a dash, such as v0.1.1-test1, is published as a pre-release.
# Tag HEAD and push the tag, which makes GitHub build and publish it.
tag VERSION: ci
    #!/usr/bin/env bash
    set -euo pipefail
    if ! [[ "{{VERSION}}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
        echo "a version looks like v0.1.0 or v0.1.0-test1, not {{VERSION}}" >&2
        exit 1
    fi
    if [ -n "$(git status --porcelain)" ]; then
        echo "commit your changes first" >&2
        exit 1
    fi
    git fetch -q
    if [ "$(git rev-parse HEAD)" != "$(git rev-parse '@{u}')" ]; then
        echo "push this branch first, so the tag and the branch agree" >&2
        exit 1
    fi
    git tag -a "{{VERSION}}" -m "StarArrival {{VERSION}}"
    git push origin "{{VERSION}}"

# Run the tests.
test:
    go test ./...

# Draw a title into bin/typing.png and bin/done.png.
sample:
    @mkdir -p bin
    SAMPLE="$PWD/bin" go test -count=1 -run TestSample ./internal/render

# Rebuild THIRD_PARTY_NOTICES.txt from the modules the program links.
notices:
    ./notices.sh

# go vet, for this platform and for Windows.
vet:
    go vet ./...
    GOOS=windows go vet ./...

# Rewrite sources with gofmt.
fmt:
    gofmt -w .

# Fail if gofmt would change a file.
fmt-check:
    @diff=$(gofmt -l .); if [ -n "$diff" ]; then echo "gofmt issues in:"; echo "$diff"; exit 1; fi

# Every check a source checkout can run.
ci: vet fmt-check test build
