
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

type contextKey string

const incomingOriginKey contextKey = "incoming-origin"

// Response headers that should not be exposed to clients.
var STRIP_RESPONSE_HEADERS = []string{
	"CF-Ray",
	"CF-Cache-Status",
	"CF-Connecting-IP",
}

func main() {
	source := strings.TrimSpace(os.Getenv("PROXY_SOURCE"))
	sourceIP := strings.TrimSpace(os.Getenv("PROXY_SOURCE_IP"))

	if source == "" {
		log.Fatal("PROXY_SOURCE environment variable is required")
	}

	upstream, err := url.Parse(source)
	if err != nil ||
		upstream.Hostname() == "" ||
		(upstream.Scheme != "http" && upstream.Scheme != "https") {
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

			if strings.EqualFold(host, upstream.Hostname()) {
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

		// ---- Request transformation ----
		Rewrite: func(req *httputil.ProxyRequest) {
			incoming := req.In

			scheme := "http"
			if incoming.TLS != nil {
				scheme = "https"
			}

			incomingOrigin := scheme + "://" + incoming.Host
			upstreamOrigin := upstream.Scheme + "://" + upstream.Host

			// Store incoming origin for response transformations.
			req.Out = req.Out.WithContext(
				context.WithValue(
					req.Out.Context(),
					incomingOriginKey,
					incomingOrigin,
				),
			)

			// Replace upstream URL while preserving incoming path/query.
			req.Out.URL.Scheme = upstream.Scheme
			req.Out.URL.Host = upstream.Host
			req.Out.URL.Path = incoming.URL.Path
			req.Out.URL.RawPath = incoming.URL.RawPath
			req.Out.URL.RawQuery = incoming.URL.RawQuery
			req.Out.URL.ForceQuery = incoming.URL.ForceQuery
			req.Out.Host = upstream.Host

			headers := req.Out.Header

			// Rewrite Origin.
			if headers.Get("Origin") != "" {
				headers.Set("Origin", upstreamOrigin)
			}

			// Rewrite Referer.
			if referer := headers.Get("Referer"); referer != "" {
				headers.Set(
					"Referer",
					strings.Replace(
						referer,
						incomingOrigin,
						upstreamOrigin,
						1,
					),
				)
			}

			// Remove client/proxy infrastructure headers.
			for _, h := range []string{
				"CF-Connecting-IP",
				"CF-Ray",
				"X-Forwarded-For",
				"X-Real-IP",
			} {
				headers.Del(h)
			}
		},

		// ---- Response transformation ----
		ModifyResponse: func(resp *http.Response) error {
			headers := resp.Header

			// Remove unwanted response headers.
			for _, h := range STRIP_RESPONSE_HEADERS {
				headers.Del(h)
			}

			// Remove cookie Domain attributes.
			cookies := headers.Values("Set-Cookie")

			if len(cookies) > 0 {
				headers.Del("Set-Cookie")

				for _, cookie := range cookies {
					headers.Add(
						"Set-Cookie",
						removeCookieDomain(cookie),
					)
				}
			}

			// Rewrite redirects to keep clients on the proxy host.
			if location := headers.Get("Location"); location != "" {
				incomingOrigin, _ := resp.Request.Context().
					Value(incomingOriginKey).(string)

				if incomingOrigin != "" {
					headers.Set(
						"Location",
						strings.Replace(
							location,
							upstream.Scheme+"://"+upstream.Host,
							incomingOrigin,
							1,
						),
					)
				}
			}

			// SSE response handling.
			if strings.Contains(
				strings.ToLower(headers.Get("Content-Type")),
				"text/event-stream",
			) {
				headers.Set("Cache-Control", "no-cache")
				headers.Set("X-Accel-Buffering", "no")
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

		// Flush streaming responses immediately.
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
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
	}

	log.Println("===================================")
	log.Println("           Go SSE Proxy")
	log.Println("===================================")
	log.Printf("Listening:   %s", server.Addr)
	log.Printf("Upstream:    %s", upstream.String())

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

// Remove the Domain attribute from a Set-Cookie header.
// Preserve all other cookie attributes.
func removeCookieDomain(cookie string) string {
	parts := strings.Split(cookie, ";")
	result := make([]string, 0, len(parts))

	for i, part := range parts {
		trimmed := strings.TrimSpace(part)

		if i > 0 && strings.HasPrefix(
			strings.ToLower(trimmed),
			"domain=",
		) {
			continue
		}

		result = append(result, part)
	}

	return strings.Join(result, ";")
}
