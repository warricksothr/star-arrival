# star-arrival dev tasks. `just` lists them.

set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

# Every build and test is cgo-free.
export CGO_ENABLED := "0"

default:
    @just --list

# Build bin/star-arrival.exe.
build:
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o bin/star-arrival.exe ./cmd/star-arrival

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
