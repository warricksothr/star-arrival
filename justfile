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

# From WSL: build, then replace and restart the copy running in Windows.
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
    # Windows locks a running program's file, and lets go of it a moment after
    # the program ends. Forced, because a program with only a tray icon does not
    # answer a polite request; its old icon goes when the mouse passes over it.
    taskkill.exe /F /IM star-arrival.exe >/dev/null 2>&1 || true
    for try in 1 2 3 4 5; do
        if cp "$exe" "$to/star-arrival.exe" 2>/dev/null; then break; fi
        if [ "$try" = 5 ]; then echo "could not replace $dir\\star-arrival.exe" >&2; exit 1; fi
        sleep 1
    done
    cmd.exe /c start "" "$dir\\star-arrival.exe"
    echo "started {{version}} from $dir"

# A version with a dash, such as v0.1.0-test1, is published as a pre-release.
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
