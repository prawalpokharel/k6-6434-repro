#!/bin/sh
# Usage: [PUBLIC_IP=a.b.c.d PRIVATE_IP=e.f.g.h] ./matrix.sh <k6 image tag> [log dir]
# Runs every case in cases.txt against grafana/k6:<tag> and prints one line per case.
# Both server instances from the README must be running.
set -u
tag="$1"
dir="$(cd "$(dirname "$0")" && pwd)"
logs="${2:-$dir/logs}/$tag"
mkdir -p "$logs"
grep -v '^#' "$dir/cases.txt" | while read -r name ignore args url; do
  [ -n "$name" ] || continue
  case "$url" in
    *PUBLIC_IP*|*PRIVATE_IP*)
      if [ -z "${PUBLIC_IP:-}" ] || [ -z "${PRIVATE_IP:-}" ]; then
        printf '%s\t%s\tskipped (PUBLIC_IP/PRIVATE_IP not set)\n' "$tag" "$name"
        continue
      fi
      url="$(printf '%s' "$url" | sed "s/PUBLIC_IP/$PUBLIC_IP/g; s/PRIVATE_IP/$PRIVATE_IP/g")"
      ;;
  esac
  [ "$args" = "-" ] && args=""
  IGNORE_HTTPS_ERRORS="$ignore" K6_BROWSER_ARGS="$args" "$dir/run.sh" "$tag" "$url" >"$logs/$name.log" 2>&1 </dev/null
  rc=$?
  line="$(grep -o 'ws url=.*' "$logs/$name.log" | sed 's/" source=console$//; s/\\"/"/g' | head -1)"
  printf '%s\t%s\texit=%s\t%s\n' "$tag" "$name" "$rc" "${line:-no result line, see $logs/$name.log}"
done
