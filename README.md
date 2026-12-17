# Candidate local reproduction for grafana/k6#6434

A page opens a WebSocket to an echo server and sends a message every 250 ms.
The k6 browser script loads the page, waits, and checks that the socket is
still open, that messages were echoed, and that no `error` or `close` event
fired. Everything runs on one machine; no cloud provider is involved.

- `server/` Go program: serves the page and the WebSocket echo endpoint
  (`-tls` uses a self-signed certificate; listens on 127.0.0.1 by default).
- `script.js` the k6 browser test. It exits non-zero if a check fails or the
  script throws (for example when the server is unreachable).
- `run.sh` runs `script.js` in a `grafana/k6:<tag>` image. It uses
  `--network host`, so it is Linux-only.
- `matrix.sh` + `cases.txt` run every case against one image (Linux only, same reason).

Needs Go 1.22+ for the server.

## Shortest reproduction (no Docker; also works on macOS)

Tested with k6 2.2.0 and Chrome for Testing 158. It needs a Chromium that
enforces Local Network Access checks for WebSockets (147 or newer).

```sh
# terminal 1
cd server && go run . -page 127.0.0.1:8080 -ws 127.0.0.1:8081

# terminal 2
K6_BROWSER_ARGS='no-sandbox,ip-address-space-overrides=127.0.0.1:8080=public' \
PAGE_URL='http://127.0.0.1:8080/?ws=ws://127.0.0.1:8081/ws' \
k6 run script.js
```

`ip-address-space-overrides` is a Chromium switch that makes Chromium treat
`127.0.0.1:8080` as a public address. It stands in for a page that really is
served from a public IP while its WebSocket backend is on a private or
loopback one. Without the switch the check passes, because page and backend
are then in the same address space.

The failing run prints:

```
console[error]: repro: websocket closed
ws url=ws://127.0.0.1:8081/ws state=CLOSED sent=0 msgs=0 events=[{"ev":"error",...},{"ev":"close",...,"code":1006,"reason":"","wasClean":false}]
```

Adding `disable-features=LocalNetworkAccessChecks` to `K6_BROWSER_ARGS` makes
a failing run pass.

## Same thing in the Docker images (Linux)

```sh
ARGS='no-sandbox,ip-address-space-overrides=127.0.0.1:8080=public'
URL='http://127.0.0.1:8080/?ws=ws://127.0.0.1:8081/ws'

K6_BROWSER_ARGS="$ARGS" ./run.sh 1.3.0-with-browser "$URL"   # passes
K6_BROWSER_ARGS="$ARGS" ./run.sh 2.2.0-with-browser "$URL"   # fails, close code 1006
```

## Full matrix (Linux)

```sh
# terminal 1
cd server && go run . -page 127.0.0.1:8080 -ws 127.0.0.1:8081
# terminal 2
cd server && go run . -tls -page 127.0.0.1:8443 -ws 127.0.0.1:8444

# terminal 3
./matrix.sh 1.3.0-with-browser
./matrix.sh 2.2.0-with-browser
```

The `*-public-to-*` and `*-private-to-*` cases use real addresses instead of
the Chromium switch. They need two addresses of the machine itself, one that
Chromium classifies as public and one in a private range, and are skipped
unless both are given. Start the servers with `0.0.0.0` instead of
`127.0.0.1` for these:

```sh
PUBLIC_IP=192.0.2.2 PRIVATE_IP=172.17.0.1 ./matrix.sh 2.2.0-with-browser
```

For TLS with those addresses, add them to the certificate:
`-cert-hosts localhost,127.0.0.1,app.test,ws.test,192.0.2.2,172.17.0.1`.
The `app.test` and `ws.test` cases need those names to resolve to 127.0.0.1
(`run.sh` adds them inside the container).

## Script environment variables

| Variable | Meaning |
| --- | --- |
| `PAGE_URL` | Page to load. `?ws=<url>` overrides the WebSocket target; default is `/ws` on the page's origin. |
| `HOLD_SECONDS` | How long to keep the page open before checking (default 5). |
| `IGNORE_HTTPS_ERRORS` | `true` to accept the self-signed certificate. |
| `GRANT_PERMISSIONS` | Patched build only: comma-separated list passed to `context.grantPermissions`. |
