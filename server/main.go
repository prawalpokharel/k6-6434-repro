// Local stand-in for "a web application with a backend websocket service".
//
// It serves one HTML page and one WebSocket echo endpoint. The page and the
// WebSocket can be put on different listeners (-page / -ws) so the page origin
// and the WebSocket origin differ. The page connects to the URL given in its
// ?ws= query parameter, or to /ws on its own origin.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"flag"
	"html/template"
	"log"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<meta charset="utf-8">
<title>ws repro</title>
<pre id="log"></pre>
<script>
const t0 = performance.now();
const at = () => Math.round(performance.now() - t0);
const wsURL = new URLSearchParams(location.search).get("ws") || {{.WSURL}};
const state = window.__ws = { url: wsURL, state: "CONNECTING", sent: 0, msgs: 0, events: [] };
const record = (e) => {
  state.events.push(e);
  document.getElementById("log").textContent += JSON.stringify(e) + "\n";
};
const ws = new WebSocket(state.url);
let timer;
ws.onopen = () => {
  state.state = "OPEN";
  record({ ev: "open", at: at() });
  timer = setInterval(() => { ws.send("ping " + state.sent++); }, 250);
};
ws.onmessage = () => { state.msgs++; };
ws.onerror = () => {
  record({ ev: "error", at: at() });
  console.error("repro: websocket closed");
};
ws.onclose = (e) => {
  state.state = "CLOSED";
  clearInterval(timer);
  record({ ev: "close", at: at(), code: e.code, reason: e.reason, wasClean: e.wasClean });
};
</script>
`))

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

func echo(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade failed: origin=%q err=%v", r.Header.Get("Origin"), err)
		return
	}
	defer c.Close()
	log.Printf("ws open: host=%q origin=%q remote=%s", r.Host, r.Header.Get("Origin"), r.RemoteAddr)
	n := 0
	for {
		mt, msg, err := c.ReadMessage()
		if err != nil {
			log.Printf("ws closed after %d messages: %v", n, err)
			return
		}
		n++
		if err := c.WriteMessage(mt, msg); err != nil {
			log.Printf("ws write failed after %d messages: %v", n, err)
			return
		}
	}
}

func selfSigned(hosts []string) tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "ws-repro self-signed"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		log.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func serve(name, addr string, h http.Handler, cert *tls.Certificate) {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("%s listening on %s (tls=%v)", name, addr, cert != nil)
	if cert == nil {
		log.Fatal(srv.ListenAndServe())
	}
	srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{*cert}, MinVersion: tls.VersionTLS12}
	log.Fatal(srv.ListenAndServeTLS("", ""))
}

func main() {
	pageAddr := flag.String("page", "127.0.0.1:8080", "listen address of the HTML page")
	wsAddr := flag.String("ws", "", "listen address of the WebSocket backend; empty means the page listener serves /ws")
	useTLS := flag.Bool("tls", false, "serve everything over TLS with a fresh self-signed certificate")
	certHosts := flag.String("cert-hosts", "localhost,127.0.0.1,app.test,ws.test", "comma-separated SANs of the self-signed certificate")
	flag.Parse()

	var cert *tls.Certificate
	if *useTLS {
		c := selfSigned(strings.Split(*certHosts, ","))
		cert = &c
	}

	pageMux := http.NewServeMux()
	pageMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		scheme := "ws"
		if *useTLS {
			scheme = "wss"
		}
		target := scheme + "://" + r.Host + "/ws"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(w, struct{ WSURL string }{target}); err != nil {
			log.Printf("render: %v", err)
		}
	})
	pageMux.HandleFunc("/ws", echo)

	if *wsAddr != "" {
		wsMux := http.NewServeMux()
		wsMux.HandleFunc("/ws", echo)
		go serve("ws backend", *wsAddr, wsMux, cert)
	}

	serve("page", *pageAddr, pageMux, cert)
}
