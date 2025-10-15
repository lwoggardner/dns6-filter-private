package main

import (
	"flag"
	"log"
	"net"
	"strings"

	"github.com/miekg/dns"
)

var (
	listenAddr      = flag.String("listen-addr", "", "Address to listen on (empty = all interfaces)")
	listenInterface = flag.String("listen-interface", "", "Interface to listen on (e.g. tailscale0)")
	listenPort      = flag.String("listen-port", "5354", "Port to listen on")
	upstreamDNS     = flag.String("upstream-dns", "127.0.0.1:53", "Upstream DNS server")
	internalDomains = flag.String("internal-domains", ".local,.home.arpa,.ts.net", "Comma or space separated domains to filter")
	logLevel        = flag.String("log-level", "info", "Logging verbosity")
)

func main() {
	flag.Parse()

	if !strings.Contains(*upstreamDNS, ":") {
		*upstreamDNS = *upstreamDNS + ":53"
	}

	var listenAddrs []string
	if *listenInterface != "" {
		addrs, err := getInterfaceAddrs(*listenInterface)
		if err != nil {
			log.Fatalf("Failed to get interface addresses: %v", err)
		}
		listenAddrs = addrs
	} else if *listenAddr != "" {
		listenAddrs = []string{*listenAddr}
	} else {
		listenAddrs = []string{""}
	}

	if *logLevel == "debug" {
		log.Printf("dns6-filter-private: listen=%v upstream=%s domains=%s", listenAddrs, *upstreamDNS, *internalDomains)
	}

	dns.HandleFunc(".", handleDNS)

	for _, addr := range listenAddrs {
		listenAddrPort := addr
		if addr != "" && strings.Contains(addr, ":") {
			listenAddrPort = "[" + addr + "]"
		}
		listenAddrPort += ":" + *listenPort
		go func(addrPort string) {
			srv := &dns.Server{Addr: addrPort, Net: "udp"}
			if err := srv.ListenAndServe(); err != nil {
				log.Fatalf("Failed to start UDP server on %s: %v", addrPort, err)
			}
		}(listenAddrPort)
		go func(addrPort string) {
			srv := &dns.Server{Addr: addrPort, Net: "tcp"}
			if err := srv.ListenAndServe(); err != nil {
				log.Fatalf("Failed to start TCP server on %s: %v", addrPort, err)
			}
		}(listenAddrPort)
	}

	// Block forever
	ch := make(chan struct{})
	<-ch
}

func handleDNS(w dns.ResponseWriter, r *dns.Msg) {
	network := "udp"
	if _, ok := w.LocalAddr().(*net.TCPAddr); ok {
		network = "tcp"
	}

	if *logLevel == "debug" && len(r.Question) > 0 {
		log.Printf("Query: %s %s", dns.TypeToString[r.Question[0].Qtype], r.Question[0].Name)
	}

	resp, err := queryUpstream(r, network)
	if err != nil {
		log.Printf("Upstream query failed: %v", err)
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeServerFailure)
		if err := w.WriteMsg(m); err != nil {
			log.Printf("Failed to write error response: %v", err)
		}
		return
	}

	if shouldFilter(r) {
		filterAAAARecords(resp)
	}

	if err := w.WriteMsg(resp); err != nil {
		log.Printf("Failed to write response: %v", err)
	}
}

func queryUpstream(r *dns.Msg, network string) (*dns.Msg, error) {
	c := new(dns.Client)
	c.Net = network
	resp, _, err := c.Exchange(r, *upstreamDNS)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func shouldFilter(r *dns.Msg) bool {
	if len(r.Question) == 0 {
		return false
	}
	qname := strings.ToLower(r.Question[0].Name)
	// Split by comma or space
	domainList := strings.FieldsFunc(*internalDomains, func(r rune) bool {
		return r == ',' || r == ' '
	})
	for _, domain := range domainList {
		domain = strings.TrimSpace(strings.ToLower(domain))
		if domain == "" {
			continue
		}
		if !strings.HasSuffix(domain, ".") {
			domain += "."
		}
		if qname == domain || strings.HasSuffix(qname, domain) {
			return true
		}
	}
	return false
}

func filterAAAARecords(resp *dns.Msg) {
	var filtered []dns.RR

	for _, rr := range resp.Answer {
		if aaaa, ok := rr.(*dns.AAAA); ok {
			if !isPrivateIPv6(aaaa.AAAA) {
				if *logLevel == "debug" {
					log.Printf("  Filtered: %s", aaaa.AAAA)
				}
				continue
			} else if *logLevel == "debug" {
				log.Printf("  Kept: %s", aaaa.AAAA)
			}
		}
		filtered = append(filtered, rr)
	}
	resp.Answer = filtered
}

func getInterfaceAddrs(ifaceName string) ([]string, error) {
	iface, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return nil, err
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return nil, err
	}
	var result []string
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok {
			// Skip link-local addresses (fe80::) - they need zone ID
			if ipnet.IP.IsLinkLocalUnicast() {
				continue
			}
			result = append(result, ipnet.IP.String())
		}
	}
	return result, nil
}

func isPrivateIPv6(ip net.IP) bool {
	ip = ip.To16()
	if ip == nil {
		return false
	}
	// ULA: fc00::/7 (includes fd00::/8 for Tailscale)
	if ip[0] == 0xfc || ip[0] == 0xfd {
		return true
	}
	// Link-local: fe80::/10
	if ip[0] == 0xfe && (ip[1]&0xc0) == 0x80 {
		return true
	}
	return false
}
