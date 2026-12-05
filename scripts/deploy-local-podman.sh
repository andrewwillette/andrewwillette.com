#!/bin/sh
# Run the site in podman on http://localhost:8080, using the local nonprod.env.
set -eu
cd "$(dirname "$0")/.."

IMAGE_NAME="andrewwillette.com-local"
podman build -t "$IMAGE_NAME" .
exec podman run --rm --replace --name "$IMAGE_NAME" -p 8080:80 \
  -v "$PWD/nonprod.env:/app/nonprod.env:ro" \
  -e AWS_ACCESS_KEY_ID \
  -e AWS_SECRET_ACCESS_KEY \
  -e AWS_REGION=us-east-2 \
  "$IMAGE_NAME"
