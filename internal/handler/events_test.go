package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOriginEventRequest(t *testing.T) {
	tests := []struct {
		name, target, origin, site string
		allowed                    bool
	}{
		{name: "same origin", target: "https://example.test/events", origin: "https://example.test", site: "same-origin", allowed: true},
		{name: "same host behind HTTPS proxy", target: "http://example.test/events", origin: "https://example.test", site: "same-origin", allowed: true},
		{name: "same port", target: "http://example.test:8080/events", origin: "http://example.test:8080", allowed: true},
		{name: "no browser headers", target: "https://example.test/events", allowed: true},
		{name: "different port", target: "http://example.test:8080/events", origin: "http://example.test:8081"},
		{name: "direct TLS rejects HTTP origin", target: "https://example.test/events", origin: "http://example.test"},
		{name: "different host", target: "https://example.test/events", origin: "https://other.test"},
		{name: "same site is not same origin", target: "https://example.test/events", site: "same-site"},
		{name: "cross site without origin", target: "https://example.test/events", site: "cross-site"},
		{name: "null origin", target: "https://example.test/events", origin: "null"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, test.target, nil)
			r.Header.Set("Origin", test.origin)
			r.Header.Set("Sec-Fetch-Site", test.site)
			if got := sameOriginEventRequest(r); got != test.allowed {
				t.Fatalf("sameOriginEventRequest returned %v, want %v", got, test.allowed)
			}
		})
	}
}
