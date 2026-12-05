#!/bin/bash
# Usage: push-image.sh <image> <user@host>
# Load a local image into podman on the host.
set -euo pipefail
image=${1:?usage: push-image.sh <image> <user@host>}
host=${2:?usage: push-image.sh <image> <user@host>}

podman save "$image" | gzip | ssh "$host" 'gunzip | sudo podman load' >&2
