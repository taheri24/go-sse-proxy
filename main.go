
package main

import (
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"context"
	"os"
	"strings"
	"time"
)

func main() {
	source := strings.TrimSpace(os.Getenv("PROXY_SOURCE"))
	if source == "" {
		log.Fatal("PROXY_SOURCE environment variable is required")
	}

	target, err := url.Parse(source)
	if err != nil {
		log.Fatalf("Invalid PROXY_SOURCE: %v", err)
	}

	if target.Scheme != "http" && target.Scheme != "https" {
		log.Fatal("PROXY_SOURCE must use http or https")
	}

	proxy := httputil.NewSingleHostReverseProxy(target)

	// Customize the transport for streaming and long-lived connections.
	proxy.Transport = &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&netDialer).DialContext,
		ForceAttemptHTTP2: true,
		MaxIdleConns: 100,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout: 90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	// Preserve the original Host header if needed by upstream.
	proxy.Director = func(req *http.Request) {
		originalHost := req.Host

		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.Host = target.Host

		// Preserve the original request path and query.
		_ = originalHost
	}

	// Avoid response buffering and preserve SSE headers.
	proxy.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("Content-Length")

		if strings.Contains(
			resp.Header.Get("Content-Type"),
			"text/event-stream",
		) {
			resp.Header.Set("Cache-Control", "no-cache")
			resp.Header.Set("X-Accel-Buffering", "no")
		}

		return nil
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Proxy error: %v", err)
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxy.ServeHTTP(w, r)
	})

	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,

		// Do not impose a write timeout on long-lived SSE streams.
		WriteTimeout: 0,
		IdleTimeout: 120 * time.Second,
	}

	log.Printf("Proxy listening on :8080 -> %s", source)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// Custom dialer with connection timeout.
var netDialer = struct {
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
}{
	DialContext: (&net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext,
}

var _ = io.Discard
