#!/bin/sh
set -e

cd "$(dirname "$0")/.."

# Not 80, so a server that is already running can't be tested by mistake.
PORT="${PORT:-18080}"
SERVER_PID=""

cleanup() {
    if [ -n "$SERVER_PID" ]; then
        echo "local-integration-test: Stopping server (PID: $SERVER_PID)..."
        kill "$SERVER_PID" 2>/dev/null || true
        wait "$SERVER_PID" 2>/dev/null || true
    fi
}

trap cleanup EXIT

# prepends message with local-integration-test:
print_integration_test_message() {
    echo "local-integration-test: $1"
}

print_integration_test_message "Building application..."
go build -o andrewwillettedotcom .

print_integration_test_message "Starting server on port $PORT..."
if curl -s -o /dev/null "http://localhost:$PORT/"; then
    print_integration_test_message "ERROR: something is already listening on port $PORT"
    exit 1
fi
HTTP_PORT="$PORT" BACKGROUND_JOBS_ENABLED=false ./andrewwillettedotcom serve &
SERVER_PID=$!

# Wait for server to be ready
print_integration_test_message "Waiting for server to start..."
for i in $(seq 1 30); do
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
        print_integration_test_message "ERROR: Server exited during startup"
        exit 1
    fi
    if curl -s -o /dev/null -w "" "http://localhost:$PORT/" 2>/dev/null; then
        print_integration_test_message "Server is ready"
        break
    fi
    if [ "$i" -eq 30 ]; then
        print_integration_test_message "ERROR: Server failed to start within 30 seconds"
        exit 1
    fi
    sleep 1
done

FAILED=0

test_endpoint() {
    local path="$1"
    local expected_status="$2"
    local description="$3"

    status=$(curl -s -o /dev/null -w "%{http_code}" "http://localhost:$PORT$path")
    if [ "$status" -eq "$expected_status" ]; then
        print_integration_test_message "✓ $description ($path) - $status"
    else
        print_integration_test_message "✗ $description ($path) - expected $expected_status, got $status"
        FAILED=1
    fi
}

# fetch_page prints the full HTML body of a path on the running server.
fetch_page() {
    curl -s "http://localhost:$PORT$1"
}

# test_contains passes when the page body contains needle as a literal string.
test_contains() {
    local path="$1"
    local needle="$2"
    local description="$3"

    if fetch_page "$path" | grep -qF -- "$needle"; then
        print_integration_test_message "✓ $description"
    else
        print_integration_test_message "✗ $description - expected to find: $needle"
        FAILED=1
    fi
}

# test_chord_count passes when the page renders exactly the expected number of
# <span class="chord"> tokens, i.e. every measure in the chart came through.
test_chord_count() {
    local path="$1"
    local expected="$2"
    local description="$3"
    local count

    count=$(fetch_page "$path" | grep -o 'class="chord"' | wc -l | tr -d ' ')
    if [ "$count" -eq "$expected" ]; then
        print_integration_test_message "✓ $description ($count chords)"
    else
        print_integration_test_message "✗ $description - expected $expected chords, got $count"
        FAILED=1
    fi
}

echo ""
print_integration_test_message "Testing endpoints..."
print_integration_test_message "===================="

test_endpoint "/" 200 "Homepage"
test_endpoint "/music" 200 "Music page"
test_endpoint "/sheet-music" 200 "Sheet music page"
test_endpoint "/blog" 200 "Blog listing"
test_endpoint "/chord-charts" 200 "Chord charts listing"
test_endpoint "/chord-charts/angels_waltz" 200 "Chord chart detail"
test_endpoint "/key-of-the-day" 200 "Key of the day"
test_endpoint "/static/main.css" 200 "CSS file"
test_endpoint "/static/fuzzysearch.js" 200 "Fuzzy search JS"
test_endpoint "/robots.txt" 200 "Robots.txt"

echo ""
print_integration_test_message "Testing chord chart rendering..."
print_integration_test_message "===================="

# The pages are served from the chord chart cache, which the server loads from
# S3 at startup. These expectations come from the chart files under
# server/chordcharts/charts, so they only hold once those files have been
# published with ./scripts/publish-chords.sh.

# angels_waltz: plain I/II/V with flats and 3/4 time.
test_contains "/chord-charts/angels_waltz" 'data-default-key="G"' "Angel's Waltz default key"
test_contains "/chord-charts/angels_waltz" 'Time: 3/4' "Angel's Waltz time signature"
test_contains "/chord-charts/angels_waltz" 'A part:' "Angel's Waltz section label"
test_contains "/chord-charts/angels_waltz" 'data-numeral="I" data-degree="1" data-quality=""' "Angel's Waltz I chord"
test_contains "/chord-charts/angels_waltz" 'data-numeral="bVI" data-degree="b6" data-quality=""' "Angel's Waltz bVI chord"
test_chord_count "/chord-charts/angels_waltz" 32 "Angel's Waltz measure count"

# k_and_b_polka: a mid-chart key change ("B (-> IV):") that tags the section's
# chords with data-tonic.
test_contains "/chord-charts/k_and_b_polka" 'class="modulation" data-numeral="IV" data-degree="4"' "K and B Polka key change marker"
test_contains "/chord-charts/k_and_b_polka" 'data-degree="1" data-quality="" data-tonic="4"' "K and B Polka tonic-tagged chord"
test_chord_count "/chord-charts/k_and_b_polka" 32 "K and B Polka measure count"

# loser: seventh chords, slash chords, repeated modulations, and a time-sig
# header, exercising most of the renderer.
test_contains "/chord-charts/loser" 'data-numeral="ii7" data-degree="2" data-quality="m7"' "Loser ii7 chord"
test_contains "/chord-charts/loser" 'data-numeral="IV/III" data-degree="4" data-quality="" data-bass="3"' "Loser slash chord"
test_contains "/chord-charts/loser" 'class="modulation" data-numeral="II" data-degree="2"' "Loser key change marker"
test_chord_count "/chord-charts/loser" 45 "Loser measure count"

if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    print_integration_test_message "ERROR: Server died during the tests"
    FAILED=1
fi

echo ""
if [ "$FAILED" -eq 0 ]; then
    print_integration_test_message "All tests passed!"
    exit 0
else
    print_integration_test_message "Some tests failed!"
    exit 1
fi
