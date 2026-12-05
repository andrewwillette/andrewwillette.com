#!/bin/bash
# Runs ON the production instance, fed over ssh by deploy-prod-podman.sh.
# Starts $IMAGE, checks that it answers, and puts the previous image back if not.
set -euo pipefail

# Braces make bash read the whole script before running it, so no command can
# swallow the rest of it from stdin.
{
: "${IMAGE:?}" "${ENV_FILE:?}"
NAME="andrewwillette.com"
SITE_HOST="andrewwillette.com"
CACHE_DIR="/var/www/.cache"
LOG_DIR="/home/ubuntu"
TRAFFIC_DB="/home/ubuntu/traffic.db"
# The website and Forgejo share a pod so the website can proxy to Forgejo
# over localhost (podman 3.x on the instance has no container-name DNS).
POD_NAME="site"
GIT_HOST="git.andrewwillette.com"
FORGEJO_NAME="forgejo"
# Bump this tag to upgrade Forgejo; the next deploy recreates its container.
FORGEJO_IMAGE="codeberg.org/forgejo/forgejo:17-rootless"
FORGEJO_DIR="/home/ubuntu/forgejo"

run_site() {
  sudo podman rm -f "$NAME" >/dev/null 2>&1 || true
  # /app/logs defined in Dockerfile, server.go configs cache dir on server
  sudo podman run -d --name "$NAME" --pod "$POD_NAME" \
    --env-file "$ENV_FILE" \
    -v "$CACHE_DIR:/var/www/.cache" \
    -v "$LOG_DIR:/app/logs" \
    -v "$TRAFFIC_DB:/app/traffic.db" \
    "$1"
}

healthy() {
  for _ in $(seq 1 30); do
    if curl -fsS -o /dev/null --max-time 5 \
      --resolve "$SITE_HOST:443:127.0.0.1" "https://$SITE_HOST/" 2>/dev/null ||
      # In case the pod's ports aren't reachable over loopback.
      curl -fsS -o /dev/null --max-time 5 "https://$SITE_HOST/" 2>/dev/null; then
      return 0
    fi
    sleep 2
  done
  return 1
}

touch "$TRAFFIC_DB"

# The pod owns the public ports; its containers share one network namespace.
if ! sudo podman pod exists "$POD_NAME"; then
  echo "Creating pod $POD_NAME..."
  sudo podman pod create --name "$POD_NAME" -p 80:80 -p 443:443
fi

# Forgejo keeps running across website deploys; it is only (re)created when
# missing or when FORGEJO_IMAGE changes. Its data lives in $FORGEJO_DIR.
if sudo podman container exists "$FORGEJO_NAME" &&
  [ "$(sudo podman inspect "$FORGEJO_NAME" --format '{{.ImageName}}')" != "$FORGEJO_IMAGE" ]; then
  echo "Forgejo image changed, recreating container..."
  sudo podman rm -f "$FORGEJO_NAME"
fi
if ! sudo podman container exists "$FORGEJO_NAME"; then
  sudo podman pull "$FORGEJO_IMAGE"
  sudo mkdir -p "$FORGEJO_DIR/data"
  # The rootless image runs as uid 1000.
  sudo chown 1000:1000 "$FORGEJO_DIR/data"
  if ! sudo test -f "$FORGEJO_DIR/secrets.env"; then
    echo "Generating Forgejo secrets..."
    secret_key=$(sudo podman run --rm --entrypoint forgejo "$FORGEJO_IMAGE" generate secret SECRET_KEY)
    internal_token=$(sudo podman run --rm --entrypoint forgejo "$FORGEJO_IMAGE" generate secret INTERNAL_TOKEN)
    printf 'FORGEJO__security__SECRET_KEY=%s\nFORGEJO__security__INTERNAL_TOKEN=%s\n' \
      "$secret_key" "$internal_token" | sudo tee "$FORGEJO_DIR/secrets.env" >/dev/null
    sudo chmod 600 "$FORGEJO_DIR/secrets.env"
  fi
  echo "Running Forgejo..."
  # HTTP_ADDR=127.0.0.1 keeps Forgejo reachable only from inside the pod,
  # i.e. through the website's TLS reverse proxy.
  sudo podman run -d --name "$FORGEJO_NAME" --pod "$POD_NAME" \
    -v "$FORGEJO_DIR/data:/var/lib/gitea" \
    --env-file "$FORGEJO_DIR/secrets.env" \
    -e FORGEJO__server__DOMAIN="$GIT_HOST" \
    -e FORGEJO__server__ROOT_URL="https://$GIT_HOST/" \
    -e FORGEJO__server__HTTP_ADDR=127.0.0.1 \
    -e FORGEJO__server__HTTP_PORT=3000 \
    -e FORGEJO__server__DISABLE_SSH=true \
    -e FORGEJO__server__START_SSH_SERVER=false \
    -e FORGEJO__database__DB_TYPE=sqlite3 \
    -e FORGEJO__security__INSTALL_LOCK=true \
    -e FORGEJO__service__DISABLE_REGISTRATION=true \
    "$FORGEJO_IMAGE"
fi

# Starts the pod and Forgejo if they were stopped (e.g. after a reboot).
sudo podman pod start "$POD_NAME"

previous=""
if sudo podman container exists "$NAME"; then
  previous=$(sudo podman inspect "$NAME" --format '{{.ImageName}}')
fi

echo "Starting $IMAGE (was: ${previous:-nothing})..."
if ! run_site "$IMAGE" || ! healthy; then
  echo "ERROR: $IMAGE is not answering; its last log lines:" >&2
  sudo podman logs --tail 30 "$NAME" >&2 || true
  if [ -n "$previous" ] && [ "$previous" != "$IMAGE" ]; then
    echo "Rolling back to $previous..." >&2
    if run_site "$previous" && healthy; then
      echo "Rolled back." >&2
    else
      echo "ERROR: the rollback is not answering either" >&2
    fi
  fi
  exit 1
fi

# Keep only the running image and the previous one.
sudo podman images --format '{{.Repository}}:{{.Tag}}' |
  { grep '^localhost/andrewwillette\.com:' || true; } |
  while read -r old; do
    case "$old" in
    "$IMAGE" | "$previous") ;;
    *) sudo podman rmi "$old" >/dev/null </dev/null || true ;;
    esac
  done
sudo podman image prune -f >/dev/null
exit 0
}
