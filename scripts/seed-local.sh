#!/bin/sh
set -eu
[ "$SEED_FILE" = db/seeds/prod/help-capabilities.v1.json ] && [ "$HELP_CONTAINER" = learning-workspace-local-help-1 ] && [ -z "${HELP_API_ORIGIN:-}" ] || {
 echo 'Local seed accepts only the stock bundle and local Help container. Use seed-import and seed-publish for custom targets.' >&2
 exit 1
}
[ "$(docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}' "$HELP_CONTAINER")" = help ]
arch=$(docker exec "$HELP_CONTAINER" uname -m)
case "$arch" in
 aarch64|arm64) arch=arm64 ;;
 x86_64) arch=amd64 ;;
 *) exit 1 ;;
esac
tmp=$(mktemp -d)
trap 'rm -f "$tmp/seed"; rmdir "$tmp"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$tmp/seed" ./cmd/ms-go-help-seed
docker exec -i "$HELP_CONTAINER" sh -ec '
 dir=$(mktemp -d)
 trap '\''rm -f "$dir/seed"; rmdir "$dir"'\'' EXIT
 cat > "$dir/seed"
 chmod 700 "$dir/seed"
 "$dir/seed"
' < "$tmp/seed"
