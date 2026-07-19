package observability

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type metricKey struct {
	method string
	path   string
	status int
}

type metricValue struct {
	count    uint64
	duration float64
}

// Registry stores low-cardinality HTTP metrics for the internal Prometheus endpoint.
type Registry struct {
	mu       sync.Mutex
	requests map[metricKey]metricValue
}

func NewRegistry() *Registry {
	return &Registry{requests: make(map[metricKey]metricValue)}
}

func (r *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		writer := &statusWriter{ResponseWriter: response, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(writer, request)
		r.observe(request.Method, request.URL.Path, writer.status, time.Since(start))
	})
}

func (r *Registry) observe(method, path string, status int, duration time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := metricKey{method: method, path: path, status: status}
	value := r.requests[key]
	value.count++
	value.duration += duration.Seconds()
	r.requests[key] = value
}

func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		r.mu.Lock()
		keys := make([]metricKey, 0, len(r.requests))
		for key := range r.requests {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			left, right := keys[i], keys[j]
			return fmt.Sprintf("%s\x00%s\x00%d", left.method, left.path, left.status) <
				fmt.Sprintf("%s\x00%s\x00%d", right.method, right.path, right.status)
		})
		values := make(map[metricKey]metricValue, len(r.requests))
		for _, key := range keys {
			values[key] = r.requests[key]
		}
		r.mu.Unlock()

		response.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = fmt.Fprint(response, "# TYPE aura_http_requests_total counter\n")
		for _, key := range keys {
			value := values[key]
			labels := fmt.Sprintf(`method="%s",path="%s",status="%d"`, escapeLabel(key.method), escapeLabel(key.path), key.status)
			_, _ = fmt.Fprintf(response, "aura_http_requests_total{%s} %d\n", labels, value.count)
			_, _ = fmt.Fprintf(response, "aura_http_request_duration_seconds_sum{%s} %f\n", labels, value.duration)
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	return w.ResponseWriter.Write(body)
}

func escapeLabel(value string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(value)
}
