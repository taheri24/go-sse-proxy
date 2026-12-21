# Go SSE Proxy

A lightweight, zero-dependency HTTP reverse proxy written in Go, featuring native Server-Sent Events (SSE) streaming and simple environment-based configuration.

Designed to provide a simple `proxy_pass`-style experience without requiring Nginx or additional proxy infrastructure.

## Features

- **Lightweight:** Built entirely with Go standard library.
- **SSE Support:** Native streaming support for Server-Sent Events.
- **Reverse Proxy:** Forward HTTP and HTTPS requests to a configurable upstream.
- **Environment Configuration:** Configure the upstream using a single environment variable.
- **Header Forwarding:** Preserve request and response headers.
- **HTTP Compatibility:** Supports standard HTTP methods, query parameters, and request bodies.
- **Long-lived Connections:** Suitable for streaming and persistent HTTP connections.
- **Docker Ready:** Easy deployment in containerized environments.

## Requirements

- Go 1.22 or later
- An accessible HTTP or HTTPS upstream server

## Quick Start

### 1. Clone the repository

```bash
git clone https://github.com/YOUR_USERNAME/go-sse-proxy.git
cd go-sse-proxy
```

### 2. Configure the upstream

Set the `PROXY_SOURCE` environment variable:

```bash
export PROXY_SOURCE=http://localhost:3000
```

For an HTTPS upstream:

```bash
export PROXY_SOURCE=https://api.example.com
```

### 3. Run

```bash
go run main.go
```

The proxy starts listening on port `8080`.

Your upstream is now accessible through:

```text
http://localhost:8080
```

## Configuration

Only one environment variable is required.

| Variable | Required | Default | Description |
|---|---|---|---|
| `PROXY_SOURCE` | Yes | - | Target upstream HTTP/HTTPS URL |

Example:

```env
PROXY_SOURCE=https://api.example.com
```

The proxy listens on `:8080` by default.

## Usage

### HTTP Requests

All incoming requests are forwarded to the configured upstream while preserving their HTTP method, request path, query parameters, and body.

```bash
curl http://localhost:8080/api/users
```

POST example:

```bash
curl -X POST http://localhost:8080/api/users \
  -H "Content-Type: application/json" \
  -d '{"name":"John"}'
```

### Server-Sent Events (SSE)

SSE endpoints are streamed directly from the upstream to the client.

No additional configuration is required.

Example:

```bash
curl -N http://localhost:8080/events
```

JavaScript client:

```javascript
const events = new EventSource("http://localhost:8080/events");

events.onmessage = (event) => {
    console.log("Received:", event.data);
};

events.onerror = (error) => {
    console.error("SSE connection error:", error);
};
```

Named SSE events are also supported:

```javascript
events.addEventListener("trade-update", (event) => {
    console.log("Trade update:", event.data);
});
```

The proxy forwards the upstream SSE response without interpreting or modifying individual events.

### SSE Compatibility

The proxy is designed to preserve streaming behavior:

- No application-level response buffering.
- Automatic flushing of streaming responses.
- Supports long-lived connections.
- Preserves SSE response headers.
- Supports standard SSE event types and reconnect behavior.

For deployments behind Nginx, response buffering should also be disabled at the Nginx layer.

Example:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_buffering off;
    proxy_read_timeout 3600s;
}
```

## Docker

Build the image:

```bash
docker build -t go-sse-proxy .
```

Run the container:

```bash
docker run -d \
  --name go-sse-proxy \
  -p 8080:8080 \
  -e PROXY_SOURCE=http://host.docker.internal:3000 \
  go-sse-proxy
```

Note: On Linux, `host.docker.internal` may require an explicit host-gateway mapping.

```bash
docker run -d \
  --name go-sse-proxy \
  --add-host=host.docker.internal:host-gateway \
  -p 8080:8080 \
  -e PROXY_SOURCE=http://host.docker.internal:3000 \
  go-sse-proxy
```

## Architecture

```text
                   HTTP / HTTPS
                        |
                        v
                 +-------------+
                 |   Client    |
                 +-------------+
                        |
                        v
                 +-------------+
                 | Go SSE Proxy|
                 |   :8080     |
                 +-------------+
                        |
                        | Reverse Proxy
                        |
                        v
                 +-------------+
                 |   Upstream  |
                 | HTTP / HTTPS|
                 +-------------+
                        |
                        v
                 HTTP Response / SSE Stream
```

## Implementation

The project uses Go's standard library:

- `net/http` for HTTP server functionality.
- `net/http/httputil` for reverse proxy functionality.
- `net/url` for upstream URL parsing.
- `os` for environment-based configuration.

No third-party packages are required.

## Limitations

- A single upstream target is supported.
- The listening address is currently fixed to port `8080`.
- No authentication or access-control layer is included.
- No built-in rate limiting or request filtering.
- HTTPS certificate verification uses Go's standard TLS behavior.

## License

MIT License. See [LICENSE](LICENSE) for details.