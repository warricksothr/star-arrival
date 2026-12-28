#!/usr/bin/env bash
# Rebuild THIRD_PARTY_NOTICES.txt from the modules the program links. Each of
# their licenses asks for its text to go along with a built copy.
set -euo pipefail
cd "$(dirname "$0")"
section() { printf '\n%s\n%s\n%s\n\n' "$rule" "$1" "$rule"; shift; cat "$@" | tr -d '\r'; }
rule=$(printf '=%.0s' {1..78})
{
    echo "StarArrival is an independent, unofficial project. Neither RSI nor Cloud"
    echo "Imperium Games endorses or supports it. Its own license is in LICENSE."
    echo "The program contains the following."
    section "Go standard library" "$(go env GOROOT)/LICENSE"
    section "Jura, a font by The Jura Project Authors" internal/render/fonts/OFL.txt
    GOOS=windows go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/star-arrival | sort -u |
        while read -r path version dir; do
            section "$path $version" "$dir/LICENSE"
            for extra in NOTICE.txt NOTICE; do
                if [ -f "$dir/$extra" ]; then echo; tr -d '\r' < "$dir/$extra"; fi
            done
            if [ -f "$dir/proto/NOTICE" ]; then
                section "Star Citizen SDK telemetry schema, in $path" "$dir/proto/NOTICE" "$dir/proto/LICENSE"
            fi
        done
} > THIRD_PARTY_NOTICES.txt
