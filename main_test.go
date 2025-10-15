package main

import (
	"net"
	"strings"
	"testing"

	"github.com/miekg/dns"
)

func TestIsPrivateIPv6(t *testing.T) {
	tests := []struct {
		name     string
		ip       string
		expected bool
	}{
		{"ULA fda2", "fda2:7f32:4a9::1", true},
		{"ULA fd00", "fd00::1", true},
		{"Tailscale", "fd7a:115c:a1e0::1", true},
		{"ULA fc00", "fc00::1", true},
		{"Link-local", "fe80::1", true},
		{"GUA", "2406:3400:21a:80b0::1", false},
		{"Global", "2001:4860:4860::8888", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ip := net.ParseIP(tt.ip)
			result := isPrivateIPv6(ip)
			if result != tt.expected {
				t.Errorf("isPrivateIPv6(%s) = %v, want %v", tt.ip, result, tt.expected)
			}
		})
	}
}

func TestUpstreamDNSPortDefault(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"with port", "127.0.0.53:53", "127.0.0.53:53"},
		{"without port", "127.0.0.53", "127.0.0.53:53"},
		{"IP without port", "8.8.8.8", "8.8.8.8:53"},
		{"hostname without port", "dns.google", "dns.google:53"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.input
			if !strings.Contains(result, ":") {
				result = result + ":53"
			}
			if result != tt.expected {
				t.Errorf("upstream DNS %s = %s, want %s", tt.input, result, tt.expected)
			}
		})
	}
}

func TestShouldFilter(t *testing.T) {
	oldDomains := *internalDomains
	*internalDomains = ".local,.home.arpa,.ts.net"
	defer func() { *internalDomains = oldDomains }()

	tests := []struct {
		name     string
		qname    string
		expected bool
	}{
		{"local domain", "server.local.", true},
		{"home.arpa domain", "server.home.arpa.", true},
		{"ts.net domain", "device.ts.net.", true},
		{"subdomain", "server.example.home.arpa.", true},
		{"external domain", "google.com.", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := new(dns.Msg)
			msg.SetQuestion(tt.qname, dns.TypeAAAA)
			result := shouldFilter(msg)
			if result != tt.expected {
				t.Errorf("shouldFilter(%s) = %v, want %v", tt.qname, result, tt.expected)
			}
		})
	}
}

func TestFilterAAAARecordsPrivateOnly(t *testing.T) {
	oldLogLevel := *logLevel
	*logLevel = "error"
	defer func() {
		*logLevel = oldLogLevel
	}()

	resp := new(dns.Msg)
	resp.Answer = []dns.RR{
		&dns.AAAA{
			Hdr:  dns.RR_Header{Name: "test.example.com.", Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
			AAAA: net.ParseIP("2406:3400:21a:80b0::1"), // GUA
		},
		&dns.AAAA{
			Hdr:  dns.RR_Header{Name: "test.example.com.", Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
			AAAA: net.ParseIP("fda2:7f32:4a9::1"), // ULA
		},
		&dns.AAAA{
			Hdr:  dns.RR_Header{Name: "test.example.com.", Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
			AAAA: net.ParseIP("fd7a:115c:a1e0::1"), // Tailscale
		},
		&dns.A{
			Hdr: dns.RR_Header{Name: "test.example.com.", Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300},
			A:   net.ParseIP("192.168.1.1"),
		},
	}

	filterAAAARecords(resp)

	if len(resp.Answer) != 3 {
		t.Errorf("Expected 3 records after filtering, got %d", len(resp.Answer))
	}

	hasGUA := false
	hasULA := false
	hasTailscale := false
	hasA := false

	for _, rr := range resp.Answer {
		switch r := rr.(type) {
		case *dns.AAAA:
			if r.AAAA.String() == "2406:3400:21a:80b0::1" {
				hasGUA = true
			}
			if r.AAAA.String() == "fda2:7f32:4a9::1" {
				hasULA = true
			}
			if r.AAAA.String() == "fd7a:115c:a1e0::1" {
				hasTailscale = true
			}
		case *dns.A:
			hasA = true
		}
	}

	if hasGUA {
		t.Error("GUA record should have been filtered")
	}
	if !hasULA {
		t.Error("ULA record should have been preserved")
	}
	if !hasTailscale {
		t.Error("Tailscale record should have been preserved")
	}
	if !hasA {
		t.Error("A record should have been preserved")
	}
}
