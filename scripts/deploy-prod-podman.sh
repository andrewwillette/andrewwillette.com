#!/bin/bash
# Usage: deploy-prod-podman.sh [image]
# Build, push and start the site. Given an image already on the instance,
# only starts that one (manual rollback).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)

: "${ANDREWWILLETTE_PODMAN_PUBLIC_IP:?}" "${PERSONAL_WEBSITE_PASSWORD:?}"
host="ubuntu@$ANDREWWILLETTE_PODMAN_PUBLIC_IP"
env_file="/home/ubuntu/andrewwillette.com/site.env"

image=${1:-}
if [ -z "$image" ]; then
  image=$("$here/build-image.sh")
  "$here/push-image.sh" "$image" "$host"
fi

# Sent over stdin so the password never appears in a process list or image.
printf 'PERSONAL_WEBSITE_PASSWORD=%s\n' "$PERSONAL_WEBSITE_PASSWORD" |
  ssh "$host" "umask 077 && mkdir -p $(dirname "$env_file") && cat >$env_file && chmod 600 $env_file"

ssh "$host" "IMAGE='$image' ENV_FILE='$env_file' bash -s" <"$here/remote-deploy.sh"

echo "Deployed $image and verified https://andrewwillette.com/"
