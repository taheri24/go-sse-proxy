
package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	source := strings.TrimSpace(os.Getenv("PROXY_SOURCE"))
	sourceIP := strings.TrimSpace(os.Getenv("PROXY_SOURCE_IP"))

	if source == "" {
		log.Fatal("PROXY_SOURCE environment variable is required")
	}

	target, err := url.Parse(source)
	if err != nil ||
		target.Hostname() == "" ||
		(target.Scheme != "http" && target.Scheme != "https") {
		log.Fatal("PROXY_SOURCE must be a valid HTTP/HTTPS URL")
	}

	if sourceIP != "" && net.ParseIP(sourceIP) == nil {
		log.Fatal("PROXY_SOURCE_IP must be a valid IPv4 or IPv6 address")
	}

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,

		DialContext: func(
			ctx context.Context,
			network string,
			address string,
		) (net.Conn, error) {
			if sourceIP == "" {
				return dialer.DialContext(ctx, network, address)
			}

			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}

			if strings.EqualFold(host, target.Hostname()) {
				address = net.JoinHostPort(sourceIP, port)
			}

			return dialer.DialContext(ctx, network, address)
		},

		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	proxy := &httputil.ReverseProxy{
		Transport: transport,

		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			req.SetXForwarded()
		},

		ModifyResponse: func(resp *http.Response) error {
			if strings.Contains(
				strings.ToLower(resp.Header.Get("Content-Type")),
				"text/event-stream",
			) {
				resp.Header.Set("Cache-Control", "no-cache")
				resp.Header.Set("X-Accel-Buffering", "no")
			}

			return nil
		},

		ErrorHandler: func(
			w http.ResponseWriter,
			r *http.Request,
			err error,
		) {
			log.Printf("Proxy error: %v", err)
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
		},

		// Immediately flush streaming responses, including SSE.
		FlushInterval: -1,
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:               ":"+port,
		Handler:           proxy,
		ReadHeaderTimeout: 10 * time.Second,

		// Required for long-lived SSE connections.
		WriteTimeout: 0,

		IdleTimeout: 120 * time.Second,
	}

	log.Println("===================================")
	log.Println("          Go SSE Proxy")
	log.Println("===================================")
	log.Printf("Listening:  %s", server.Addr)
	log.Printf("Upstream:   %s", target.String())

	if sourceIP != "" {
		log.Printf("Upstream IP: %s", sourceIP)
	} else {
		log.Println("Upstream IP: DNS resolution")
	}

	log.Println("===================================")

	if err := server.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
