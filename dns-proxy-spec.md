# DNS IPv6 Filtering Proxy Specification

## Overview
Create a DNS proxy in Go that filters out Global Unicast Address (GUA) IPv6 records from DNS responses while preserving Unique Local Address (ULA) IPv6 records. This solves the problem where Tailscale clients receive unreachable GUA IPv6 addresses for internal services.

## Problem Statement
- Home router (nanopix) advertises both ULA (`fda2:7f32:4a9::/60`) and GUA (`2406:3400:21a:80b0::/60`) IPv6 addresses
- Tailscale clients query DNS for internal services and receive both IPv6 addresses
- GUA addresses are blocked by firewall, causing connection timeouts
- Need to filter DNS responses to only return ULA addresses for internal domains

## Requirements

### Functional Requirements
1. **DNS Proxy**: Listen on specified port and forward queries to upstream DNS
2. **IPv6 Filtering**: Remove AAAA records containing GUA prefix `2406:3400:21a:80b0::/64`
3. **Domain Filtering**: Only filter internal domain `gardnerfamily.home.arpa` and subdomains
4. **Protocol Support**: Handle both UDP and TCP DNS queries
5. **Preserve Other Records**: Keep A records and ULA AAAA records unchanged

### Technical Requirements
1. **Language**: Go with `github.com/miekg/dns` library
2. **Concurrency**: Handle multiple concurrent requests
3. **Performance**: Minimal latency impact
4. **Logging**: Log filtered records for debugging
5. **Configuration**: Command-line flags for key parameters

## Configuration Parameters
- `--listen-port`: Port to listen on (default: 5353)
- `--upstream-dns`: Upstream DNS server (default: 127.0.0.1:53)
- `--filter-prefix`: IPv6 prefix to filter (default: 2406:3400:21a:80b0)
- `--internal-domain`: Domain to filter (default: gardnerfamily.home.arpa)
- `--log-level`: Logging verbosity (default: info)

## Implementation Details

### DNS Processing Logic
1. Receive DNS query
2. Check if query is for internal domain
3. Forward query to upstream DNS
4. Parse response for AAAA records
5. If internal domain: remove AAAA records matching GUA prefix
6. If external domain: pass through unchanged
7. Send filtered response to client

### Record Filtering Algorithm
```
For each AAAA record in DNS response:
  If domain matches internal domain pattern:
    If IPv6 address starts with GUA prefix:
      Remove this AAAA record
      Decrement answer count in DNS header
    Else:
      Keep record (ULA addresses, etc.)
  Else:
    Keep all records (external domains)
```

### Deployment Architecture
- **nanopix router**: Configure dnsmasq with `bind-interfaces` to exclude Tailscale interface
- **DNS proxy**: Bind to Tailscale interface on port 53
- **Flow**: Tailscale clients → DNS proxy → dnsmasq → filtered response

## Test Cases
1. **Internal domain AAAA query**: Should return only ULA address
2. **Internal domain A query**: Should return IPv4 address unchanged  
3. **External domain query**: Should pass through all records unchanged
4. **Mixed A+AAAA query**: Should filter only GUA AAAA records
5. **TCP fallback**: Large responses should work over TCP

## Expected Behavior
```bash
# Direct query (before filtering)
dig @192.168.2.1 nanopix.gardnerfamily.home.arpa AAAA
# Returns: fda2:7f32:4a9::1, 2406:3400:21a:80b0::1

# Filtered query (after proxy)  
dig @100.x.x.x nanopix.gardnerfamily.home.arpa AAAA
# Returns: fda2:7f32:4a9::1 (GUA filtered out)
```

## Cross-Compilation Target
- **OS**: Linux
- **Architecture**: ARM64 (for nanopix OpenWrt router)
- **Build command**: `GOOS=linux GOARCH=arm64 go build`

## Error Handling
- Log and continue on DNS parsing errors
- Timeout handling for upstream queries
- Graceful degradation if filtering fails (pass through unmodified)

## Success Criteria
- Tailscale clients can resolve internal services without IPv6 timeout delays
- External DNS queries work normally
- No impact on local network clients
- Reliable operation as a system service
