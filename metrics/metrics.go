// Package metrics exposes NetGATE's runtime counters in the Prometheus text
// exposition format.
//
// The registry, the histogram buckets and the writer live here instead of
// pulling in prometheus/client_golang, so the gateway keeps its small
// dependency set. Everything is safe for concurrent use: counters are atomic,
// label sets are created on first use behind a mutex.
package metrics

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const contentType = "text/plain; version=0.0.4; charset=utf-8"

var (
	started = time.Now()

	cfgMu     sync.RWMutex
	enabled   bool
	path      = "/metrics"
	token     string
	buildInfo = []string{"dev", "dev"}
)

// ---------------------------------------------------------------- label sets

func encodeLabels(values []string) string {
	var b strings.Builder
	for i, v := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(v)
	}
	return b.String()
}

func escape(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return strings.ReplaceAll(v, `"`, `\"`)
}

// ---------------------------------------------------------------- counters

type counterVec struct {
	name, help string
	labels     []string
	mu         sync.RWMutex
	series     map[string]*atomic.Uint64
	order      []string
}

func newCounterVec(name, help string, labels ...string) *counterVec {
	return &counterVec{name: name, help: help, labels: labels, series: map[string]*atomic.Uint64{}}
}

func (c *counterVec) Inc(lv ...string) { c.Add(1, lv...) }

func (c *counterVec) Add(n uint64, lv ...string) {
	key := encodeLabels(lv)
	c.mu.RLock()
	v, ok := c.series[key]
	c.mu.RUnlock()
	if !ok {
		c.mu.Lock()
		if v, ok = c.series[key]; !ok {
			v = new(atomic.Uint64)
			c.series[key] = v
			c.order = append(c.order, key)
		}
		c.mu.Unlock()
	}
	v.Add(n)
}

func (c *counterVec) write(w io.Writer) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", c.name, c.help, c.name)
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, key := range c.order {
		fmt.Fprintf(w, "%s%s %d\n", c.name, renderLabels(c.labels, key), c.series[key].Load())
	}
}

func renderLabels(labels []string, key string) string {
	if len(labels) == 0 {
		return ""
	}
	values := strings.Split(key, ",")
	parts := make([]string, 0, len(labels))
	for i, name := range labels {
		v := ""
		if i < len(values) {
			v = values[i]
		}
		parts = append(parts, fmt.Sprintf(`%s="%s"`, name, escape(v)))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// ---------------------------------------------------------------- histograms

type histSeries struct {
	mu     sync.Mutex
	counts []uint64
	sum    float64
	total  uint64
}

type histogramVec struct {
	name, help string
	labels     []string
	buckets    []float64
	mu         sync.RWMutex
	series     map[string]*histSeries
	order      []string
}

func newHistogramVec(name, help string, buckets []float64, labels ...string) *histogramVec {
	return &histogramVec{name: name, help: help, buckets: buckets, labels: labels, series: map[string]*histSeries{}}
}

func (h *histogramVec) Observe(v float64, lv ...string) {
	key := encodeLabels(lv)
	h.mu.RLock()
	s, ok := h.series[key]
	h.mu.RUnlock()
	if !ok {
		h.mu.Lock()
		if s, ok = h.series[key]; !ok {
			s = &histSeries{counts: make([]uint64, len(h.buckets))}
			h.series[key] = s
			h.order = append(h.order, key)
		}
		h.mu.Unlock()
	}
	s.mu.Lock()
	for i, ub := range h.buckets {
		if v <= ub {
			s.counts[i]++
		}
	}
	s.sum += v
	s.total++
	s.mu.Unlock()
}

func (h *histogramVec) write(w io.Writer) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s histogram\n", h.name, h.help, h.name)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, key := range h.order {
		s := h.series[key]
		s.mu.Lock()
		values := strings.Split(key, ",")
		for i, ub := range h.buckets {
			lv := append([]string{}, values...)
			lv = append(lv, formatFloat(ub))
			fmt.Fprintf(w, "%s_bucket%s %d\n", h.name, renderLabels(append(append([]string{}, h.labels...), "le"), encodeLabels(lv)), s.counts[i])
		}
		lv := append([]string{}, values...)
		lv = append(lv, "+Inf")
		fmt.Fprintf(w, "%s_bucket%s %d\n", h.name, renderLabels(append(append([]string{}, h.labels...), "le"), encodeLabels(lv)), s.total)
		fmt.Fprintf(w, "%s_sum%s %s\n", h.name, renderLabels(h.labels, key), formatFloat(s.sum))
		fmt.Fprintf(w, "%s_count%s %d\n", h.name, renderLabels(h.labels, key), s.total)
		s.mu.Unlock()
	}
}

func formatFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

// ---------------------------------------------------------------- gauges

type gaugeFunc struct {
	name, help string
	fn         func() float64
}

var gaugeFuncs []gaugeFunc

// RegisterGauge adds a gauge whose value is computed at scrape time.
func RegisterGauge(name, help string, fn func() float64) {
	gaugeFuncs = append(gaugeFuncs, gaugeFunc{name: name, help: help, fn: fn})
}

// ---------------------------------------------------------------- the metrics

var (
	httpRequests = newCounterVec("netgate_http_requests_total",
		"HTTP requests handled, by host, method and response code.", "host", "method", "code")
	httpDuration = newHistogramVec("netgate_http_request_duration_seconds",
		"Time spent handling an HTTP request, by host.",
		[]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}, "host")
	httpBytes = newCounterVec("netgate_http_response_bytes_total",
		"Bytes written to HTTP clients, by host.", "host")
	tcpConnections = newCounterVec("netgate_tcp_connections_total",
		"TCP connections accepted.")
	tcpBytes = newCounterVec("netgate_tcp_traffic_bytes_total",
		"Bytes transferred over TCP connections, by direction.", "direction")
	authFailures = newCounterVec("netgate_auth_failures_total",
		"Rejected authentication attempts, by reason.", "reason")
	dnsQueries = newCounterVec("netgate_dns_queries_total",
		"DNS queries answered, by response code.", "rcode")
)

// IncHTTPRequest records one handled HTTP request.
func IncHTTPRequest(host, method string, code int) {
	if host == "" {
		host = "~"
	}
	httpRequests.Inc(host, method, strconv.Itoa(code))
}

// ObserveHTTPDuration records how long one HTTP request took.
func ObserveHTTPDuration(host string, d time.Duration) {
	if host == "" {
		host = "~"
	}
	httpDuration.Observe(d.Seconds(), host)
}

// AddHTTPResponseBytes records the response body size of one HTTP request.
func AddHTTPResponseBytes(host string, n uint64) {
	if n == 0 {
		return
	}
	if host == "" {
		host = "~"
	}
	httpBytes.Add(n, host)
}

// IncTCPConnection records one accepted TCP connection.
func IncTCPConnection() { tcpConnections.Inc() }

// AddTCPBytes records traffic of a closed TCP connection.
func AddTCPBytes(rx, tx uint64) {
	tcpBytes.Add(rx, "rx")
	tcpBytes.Add(tx, "tx")
}

// IncAuthFailure records a rejected login or a denied policy.
func IncAuthFailure(reason string) { authFailures.Inc(reason) }

// IncDNSQuery records one answered DNS query.
func IncDNSQuery(rcode string) {
	if rcode == "" {
		rcode = "unknown"
	}
	dnsQueries.Inc(rcode)
}

// SetBuildInfo publishes the version labels of this binary.
func SetBuildInfo(version, stamp string) {
	cfgMu.Lock()
	buildInfo = []string{version, stamp}
	cfgMu.Unlock()
}

// ---------------------------------------------------------------- configuration

// Configure applies the Metrics section of the configuration file.
func Configure(enable bool, p, t string) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	enabled = enable
	if strings.HasPrefix(p, "/") {
		path = p
	} else if p != "" {
		path = "/" + p
	}
	token = t
}

// Enabled reports whether the endpoint is served at all.
func Enabled() bool {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return enabled
}

// Path returns the configured endpoint path.
func Path() string {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return path
}

// ServeHTTP writes the exposition, enforcing the optional bearer token.
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cfgMu.RLock()
	want := token
	cfgMu.RUnlock()

	if want != "" {
		got := r.Header.Get("Authorization")
		got = strings.TrimPrefix(got, "Bearer ")
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if got != want {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	WriteTo(w)
}

// WriteTo renders every registered metric.
func WriteTo(w io.Writer) {
	cfgMu.RLock()
	version, stamp := buildInfo[0], buildInfo[1]
	cfgMu.RUnlock()

	fmt.Fprintf(w, "# HELP netgate_build_info Build information of this NetGATE binary.\n")
	fmt.Fprintf(w, "# TYPE netgate_build_info gauge\n")
	fmt.Fprintf(w, "netgate_build_info{version=\"%s\",buildstamp=\"%s\"} 1\n", escape(version), escape(stamp))

	fmt.Fprintf(w, "# HELP netgate_uptime_seconds Seconds since the process started.\n")
	fmt.Fprintf(w, "# TYPE netgate_uptime_seconds gauge\n")
	fmt.Fprintf(w, "netgate_uptime_seconds %s\n", formatFloat(time.Since(started).Seconds()))

	for _, g := range gaugeFuncs {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", g.name, g.help, g.name)
		fmt.Fprintf(w, "%s %s\n", g.name, formatFloat(g.fn()))
	}

	for _, c := range []*counterVec{httpRequests, httpBytes, tcpConnections, tcpBytes, authFailures, dnsQueries} {
		c.write(w)
	}
	httpDuration.write(w)
}

// Reset clears every counter. It exists for tests.
func Reset() {
	for _, c := range []*counterVec{httpRequests, httpBytes, tcpConnections, tcpBytes, authFailures, dnsQueries} {
		c.mu.Lock()
		c.series = map[string]*atomic.Uint64{}
		c.order = nil
		c.mu.Unlock()
	}
	httpDuration.mu.Lock()
	httpDuration.series = map[string]*histSeries{}
	httpDuration.order = nil
	httpDuration.mu.Unlock()
}

// sortedKeys is used by tests that compare exposition output.
func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
