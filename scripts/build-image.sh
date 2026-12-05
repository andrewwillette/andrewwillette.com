#!/bin/bash
# Build the production image, tagged by git commit. Prints the image name.
set -euo pipefail
cd "$(dirname "$0")/.."

tag=$(git rev-parse --short=12 HEAD)
# A dirty tree gets a unique tag so it never overwrites the commit's image.
[ -z "$(git status --porcelain)" ] || tag="$tag-dirty-$(date +%Y%m%d%H%M%S)"
image="localhost/andrewwillette.com:$tag"

podman build -f Dockerfile.prod -t "$image" . >&2
echo "$image"
