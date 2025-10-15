package main

import (
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestEndToEnd(t *testing.T) {
	// Start mock upstream DNS server
	upstreamAddr := "127.0.0.1:15353"
	upstreamReady := make(chan bool)
	go startMockUpstream(upstreamAddr, upstreamReady)
	<-upstreamReady

	// Start dns6-filter-private
	oldUpstream := *upstreamDNS
	oldPort := *listenPort
	oldDomains := *internalDomains
	oldLogLevel := *logLevel
	*upstreamDNS = upstreamAddr
	*listenPort = "15354"
	*internalDomains = ".local"
	*logLevel = "error"
	defer func() {
		*upstreamDNS = oldUpstream
		*listenPort = oldPort
		*internalDomains = oldDomains
		*logLevel = oldLogLevel
	}()

	proxyReady := make(chan bool)
	mux := dns.NewServeMux()
	mux.HandleFunc(".", handleDNS)
	go func() {
		srv := &dns.Server{Addr: ":15354", Net: "udp", Handler: mux}
		go func() {
			time.Sleep(50 * time.Millisecond)
			proxyReady <- true
		}()
		srv.ListenAndServe()
	}()
	<-proxyReady

	// Test internal domain - should filter public IPv6
	c := new(dns.Client)
	m := new(dns.Msg)
	m.SetQuestion("test.local.", dns.TypeAAAA)
	r, _, err := c.Exchange(m, "127.0.0.1:15354")
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}

	if len(r.Answer) != 1 {
		t.Errorf("Expected 1 answer, got %d", len(r.Answer))
	}
	if aaaa, ok := r.Answer[0].(*dns.AAAA); ok {
		if aaaa.AAAA.String() != "fd00::1" {
			t.Errorf("Expected fd00::1, got %s", aaaa.AAAA)
		}
	} else {
		t.Error("Expected AAAA record")
	}

	// Test external domain - should pass through
	m.SetQuestion("external.com.", dns.TypeAAAA)
	r, _, err = c.Exchange(m, "127.0.0.1:15354")
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}

	if len(r.Answer) != 2 {
		t.Errorf("Expected 2 answers, got %d", len(r.Answer))
	}
}

func startMockUpstream(addr string, ready chan bool) {
	dns.HandleFunc(".", func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		
		if len(r.Question) > 0 && r.Question[0].Qtype == dns.TypeAAAA {
			// Return both private and public IPv6
			m.Answer = append(m.Answer, &dns.AAAA{
				Hdr:  dns.RR_Header{Name: r.Question[0].Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
				AAAA: net.ParseIP("2001:db8::1"), // Public
			})
			m.Answer = append(m.Answer, &dns.AAAA{
				Hdr:  dns.RR_Header{Name: r.Question[0].Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
				AAAA: net.ParseIP("fd00::1"), // Private
			})
		}
		w.WriteMsg(m)
	})
	
	srv := &dns.Server{Addr: addr, Net: "udp"}
	go func() {
		time.Sleep(50 * time.Millisecond)
		ready <- true
	}()
	srv.ListenAndServe()
}
