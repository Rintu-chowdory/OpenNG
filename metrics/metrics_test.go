package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCountersAndHistogramAppearInExposition(t *testing.T) {
	Reset()
	IncHTTPRequest("example.com", "GET", 200)
	IncHTTPRequest("example.com", "GET", 200)
	IncHTTPRequest("example.com", "POST", 403)
	ObserveHTTPDuration("example.com", 12*time.Millisecond)
	AddHTTPResponseBytes("example.com", 1024)
	IncTCPConnection()
	AddTCPBytes(10, 20)
	IncAuthFailure("policy")
	IncDNSQuery("NOERROR")
	SetBuildInfo("v1.2.3", "2026-12-24")

	var b strings.Builder
	WriteTo(&b)
	out := b.String()

	for _, want := range []string{
		`netgate_http_requests_total{host="example.com",method="GET",code="200"} 2`,
		`netgate_http_requests_total{host="example.com",method="POST",code="403"} 1`,
		`netgate_http_response_bytes_total{host="example.com"} 1024`,
		`netgate_tcp_connections_total 1`,
		`netgate_tcp_traffic_bytes_total{direction="rx"} 10`,
		`netgate_tcp_traffic_bytes_total{direction="tx"} 20`,
		`netgate_auth_failures_total{reason="policy"} 1`,
		`netgate_dns_queries_total{rcode="NOERROR"} 1`,
		`netgate_http_request_duration_seconds_count{host="example.com"} 1`,
		`netgate_build_info{version="v1.2.3",buildstamp="2026-12-24"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("exposition is missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(out, `# TYPE netgate_http_requests_total counter`) {
		t.Error("missing TYPE line for the request counter")
	}
}

func TestLabelValuesAreEscaped(t *testing.T) {
	Reset()
	IncHTTPRequest(`we"ird\host`, "GET", 200)
	var b strings.Builder
	WriteTo(&b)
	if !strings.Contains(b.String(), `host="we\"ird\\host"`) {
		t.Errorf("label value not escaped: %s", b.String())
	}
}

func TestGaugeFuncAndToken(t *testing.T) {
	Reset()
	RegisterGauge("netgate_test_gauge", "a test gauge", func() float64 { return 42 })
	Configure(true, "/metrics", "s3cret")

	req := httptest.NewRequest("GET", "/metrics", nil)
	rec := httptest.NewRecorder()
	ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("without token: got %d, want 401", rec.Code)
	}

	req = httptest.NewRequest("GET", "/metrics", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	rec = httptest.NewRecorder()
	ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("with token: got %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "netgate_test_gauge 42") {
		t.Error("gauge function not rendered")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Errorf("content type = %q", ct)
	}
}

func TestConfigurePathNormalisation(t *testing.T) {
	Configure(true, "internal/metrics", "")
	if Path() != "/internal/metrics" {
		t.Errorf("path = %q", Path())
	}
	if !Enabled() {
		t.Error("expected enabled")
	}
}
