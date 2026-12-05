#!/bin/sh
# Format the local .chord files, then sync them to S3.
# Arguments go to the sync, e.g. --dry-run or --yes.
set -eu
bin=${BIN:-andrewwillettedotcom}
"$bin" format-chord-charts
exec "$bin" sync-chord-charts "$@"
