#!/bin/sh
# Usage: ./run.sh <k6 image tag> <page URL> [extra docker args...]
# Linux only (uses --network host). Runs script.js in grafana/k6:<tag> on the host network, so "localhost" inside
# the container is the machine running the server.
set -eu
tag="$1"; url="$2"; shift 2
dir="$(cd "$(dirname "$0")" && pwd)"
exec docker run --rm --network host \
  --add-host app.test:127.0.0.1 --add-host ws.test:127.0.0.1 \
  -e PAGE_URL="$url" \
  -e HOLD_SECONDS="${HOLD_SECONDS:-5}" \
  -e IGNORE_HTTPS_ERRORS="${IGNORE_HTTPS_ERRORS:-false}" \
  -e GRANT_PERMISSIONS="${GRANT_PERMISSIONS:-}" \
  ${K6_BROWSER_ARGS:+-e K6_BROWSER_ARGS="$K6_BROWSER_ARGS"} \
  "$@" \
  -v "$dir/script.js:/script.js:ro" \
  "grafana/k6:$tag" run --quiet --no-usage-report /script.js
