#!/bin/bash
# Usage: delete-many.sh audio|sheet-music|shows
# Pick any number of entries with fzf (Tab to mark), then confirm each delete.
set -euo pipefail
bin=${BIN:-andrewwillettedotcom}
kind=${1:?usage: delete-many.sh audio|sheet-music|shows}
case "$kind" in
audio | sheet-music) del="delete-$kind" ;;
shows) del="delete-show" ;;
*) echo "unknown kind: $kind" >&2; exit 1 ;;
esac

keys=()
picked=$("$bin" "list-$kind" | fzf -m | cut -f1)
while IFS= read -r key; do keys+=("$key"); done <<<"$picked"
exec "$bin" "$del" "${keys[@]}"
