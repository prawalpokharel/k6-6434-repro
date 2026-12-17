# Local reproduction attempt for grafana/k6#6434

A page opens a WebSocket to an echo server and sends a message every 250 ms.
`script.js` loads the page in k6 browser, waits 5 seconds, and checks that the
socket is still open and messages were echoed.

With Chromium 147 or newer the socket fails with close code 1006 when the page
is on a public address and the WebSocket is on a private or loopback one.
Chromium's Local Network Access check blocks it
(`ERR_BLOCKED_BY_LOCAL_NETWORK_ACCESS_CHECKS`). Whether this is what the
reporter of the issue hit is not confirmed.

## Run it

Needs Go 1.22+, k6, and Chrome or Chromium 147+.

Start the server:

```sh
cd server
go run . -page 127.0.0.1:8080 -ws 127.0.0.1:8081
```

In a second terminal, from the repo root:

```sh
K6_BROWSER_ARGS='no-sandbox,ip-address-space-overrides=127.0.0.1:8080=public' \
PAGE_URL='http://127.0.0.1:8080/?ws=ws://127.0.0.1:8081/ws' \
k6 run script.js
```

`ip-address-space-overrides` makes Chromium treat the page's address as public,
so no public IP is needed. The failing run prints a line like this:

```
ws url=ws://127.0.0.1:8081/ws state=CLOSED sent=0 msgs=0 events=[{"ev":"error","at":7},{"ev":"close","at":8,"code":1006,"reason":"","wasClean":false}]
```

The socket stays open if you remove the override, or if you append
`,disable-features=LocalNetworkAccessChecks` to `K6_BROWSER_ARGS`.

If there is no `ws url=` line, the browser did not start and the result means
nothing, whatever the exit code. Set `K6_BROWSER_EXECUTABLE_PATH` to the
browser you want k6 to use.

Tested with k6 2.4.0 and Chrome 159 on macOS, and with k6 2.2.0 and Chrome for
Testing 158 on Linux.

## Docker images (Linux only)

With the server running:

```sh
export K6_BROWSER_ARGS='no-sandbox,ip-address-space-overrides=127.0.0.1:8080=public'
URL='http://127.0.0.1:8080/?ws=ws://127.0.0.1:8081/ws'
./run.sh 1.3.0-with-browser "$URL"
./run.sh 2.2.0-with-browser "$URL"
```

1.3.0 (Chromium 140) passes. 2.2.0 (Chromium 151) fails with 1006.

## More cases (Linux only)

`matrix.sh` runs the cases in `cases.txt` against one image. It also needs the
TLS server, in another terminal:

```sh
cd server
go run . -tls -page 127.0.0.1:8443 -ws 127.0.0.1:8444
```

```sh
./matrix.sh 2.2.0-with-browser
```

Cases that use real public and private addresses are skipped unless
`PUBLIC_IP` and `PRIVATE_IP` are set to two addresses of the machine. For those,
start both servers on `0.0.0.0` and add the two addresses to `-cert-hosts` on
the TLS one.
