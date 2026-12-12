package api

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPDirectAndForwarded(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		realIP     string
		want       string
	}{
		{name: "direct public peer", remoteAddr: "192.0.2.10:4321", want: "192.0.2.10"},
		{name: "loopback forwarded first value", remoteAddr: "127.0.0.1:4321", forwarded: "203.0.113.9, 127.0.0.1", want: "203.0.113.9"},
		{name: "loopback malformed forwarded falls back to real ip", remoteAddr: "127.0.0.1:4321", forwarded: "not-an-ip", realIP: "198.51.100.7", want: "198.51.100.7"},
		{name: "loopback no headers stays loopback", remoteAddr: "127.0.0.1:4321", want: "127.0.0.1"},
		{name: "public peer cannot spoof forwarded", remoteAddr: "192.0.2.10:4321", forwarded: "203.0.113.9", want: "192.0.2.10"},
		{name: "ipv6 loopback forwarded", remoteAddr: "[::1]:4321", forwarded: "[2001:db8::5]", want: "2001:db8::5"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/healthz", nil)
			r.RemoteAddr = tc.remoteAddr
			if tc.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}
			if got := clientIP(r); got != tc.want {
				t.Fatalf("clientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}
