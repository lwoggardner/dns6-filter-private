package main

import (
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestRealUpstream(t *testing.T) {
	// Start dns6-filter-private with real upstream
	oldUpstream := *upstreamDNS
	oldPort := *listenPort
	oldDomains := *internalDomains
	oldLogLevel := *logLevel
	*upstreamDNS = "8.8.8.8:53"
	*listenPort = "15355"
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
	
	// Start UDP server
	go func() {
		srv := &dns.Server{Addr: ":15355", Net: "udp", Handler: mux}
		go func() {
			time.Sleep(50 * time.Millisecond)
			proxyReady <- true
		}()
		srv.ListenAndServe()
	}()
	
	// Start TCP server
	go func() {
		srv := &dns.Server{Addr: ":15355", Net: "tcp", Handler: mux}
		srv.ListenAndServe()
	}()
	
	<-proxyReady

	c := new(dns.Client)

	t.Run("A record", func(t *testing.T) {
		m := new(dns.Msg)
		m.SetQuestion("google.com.", dns.TypeA)
		r, _, err := c.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(r.Answer) == 0 {
			t.Error("Expected A records")
		}
		if _, ok := r.Answer[0].(*dns.A); !ok {
			t.Error("Expected A record type")
		}
	})

	t.Run("AAAA record external", func(t *testing.T) {
		m := new(dns.Msg)
		m.SetQuestion("google.com.", dns.TypeAAAA)
		r, _, err := c.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(r.Answer) == 0 {
			t.Error("Expected AAAA records")
		}
		// External domain should pass through
		if _, ok := r.Answer[0].(*dns.AAAA); !ok {
			t.Error("Expected AAAA record type")
		}
	})

	t.Run("MX record", func(t *testing.T) {
		m := new(dns.Msg)
		m.SetQuestion("google.com.", dns.TypeMX)
		r, _, err := c.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if len(r.Answer) == 0 {
			t.Error("Expected MX records")
		}
	})

	t.Run("TXT record", func(t *testing.T) {
		m := new(dns.Msg)
		m.SetQuestion("google.com.", dns.TypeTXT)
		r, _, err := c.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		// TXT query should succeed (even if no records)
		if r.Rcode != dns.RcodeSuccess && r.Rcode != dns.RcodeNameError {
			t.Errorf("Unexpected rcode: %d", r.Rcode)
		}
	})

	t.Run("TCP query", func(t *testing.T) {
		tcpClient := new(dns.Client)
		tcpClient.Net = "tcp"
		m := new(dns.Msg)
		m.SetQuestion("google.com.", dns.TypeA)
		r, _, err := tcpClient.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("TCP query failed: %v", err)
		}
		if len(r.Answer) == 0 {
			t.Error("Expected A records over TCP")
		}
	})

	t.Run("Recursion flag", func(t *testing.T) {
		m := new(dns.Msg)
		m.SetQuestion("google.com.", dns.TypeA)
		m.RecursionDesired = true
		r, _, err := c.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if !r.RecursionAvailable {
			t.Error("Expected recursion available flag")
		}
	})

	t.Run("NXDOMAIN", func(t *testing.T) {
		m := new(dns.Msg)
		m.SetQuestion("thisdoesnotexist12345.com.", dns.TypeA)
		r, _, err := c.Exchange(m, "127.0.0.1:15355")
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if r.Rcode != dns.RcodeNameError {
			t.Errorf("Expected NXDOMAIN, got %d", r.Rcode)
		}
	})
}
