# DNS IPv6 Private Address Filter

A lightweight DNS proxy that filters out public IPv6 addresses (GUA) while preserving private IPv6 addresses (ULA, Tailscale, link-local) for internal domains. Designed for VPN exit nodes and subnet routers to prevent IPv6 connectivity issues.

## Problem Solved

When using VPN exit nodes (like Tailscale) with dual-stack networks, clients often receive both public (GUA) and private (ULA) IPv6 addresses for internal services. If the public IPv6 addresses are firewalled, clients experience connection timeouts. This proxy filters DNS responses to only return reachable private IPv6 addresses.

## Features

- Filters public IPv6 (GUA) addresses from DNS responses
- Preserves private IPv6 addresses (ULA fc00::/7, link-local fe80::/10)
- Domain-based filtering (only filters specified internal domains)
- Interface binding support (bind to specific VPN interfaces)
- Both UDP and TCP DNS support
- Minimal latency impact
- Concurrent request handling
- Debug logging for troubleshooting

## Build

```bash
# Local build
make build

# ARM64 build for OpenWrt/embedded devices
make build-arm64

# AMD64 build for x86_64 Linux
make build-amd64
```

## Usage

```bash
# Default settings
./dns6-filter-private

# Bind to VPN interface (recommended)
./dns6-filter-private \
  --listen-interface=tailscale0 \
  --listen-port=53 \
  --upstream-dns=127.0.0.1:53 \
  --internal-domains=".local .home.arpa .ts.net" \
  --log-level=info

# Or bind to specific address
./dns6-filter-private \
  --listen-addr=100.x.x.x \
  --listen-port=53 \
  --upstream-dns=127.0.0.1:53 \
  --internal-domains=".local .home.arpa .ts.net" \
  --log-level=info
```

## Configuration Options

- `--listen-addr` - Specific IP address to bind (overrides listen-interface)
- `--listen-interface` - Interface name (e.g., tailscale0) - binds to all IPs on that interface
- `--listen-port` - Port to listen on (default: 5354)
- `--upstream-dns` - Upstream DNS server (default: 127.0.0.1:53)
- `--internal-domains` - Space or comma separated domains to filter (default: .local,.home.arpa,.ts.net)
- `--log-level` - Logging verbosity: info or debug (default: info)

## Deployment

### For Tailscale Subnet Router / Exit Nodes

1. Build for your platform
2. Configure your main DNS server (e.g., dnsmasq) to listen on loopback
3. Run dns6-filter-private bound to your VPN interface
4. Configure VPN to advertise the VPN IP as DNS server

### Example: OpenWrt with Tailscale

See [openwrt/README.md](openwrt/README.md) for detailed OpenWrt installation instructions.

## Testing

```bash
# Query through proxy
dig @localhost -p 5354 server.home.arpa AAAA

# Should only return private IPv6 addresses (ULA, Tailscale, etc.)
# All other IPv6 addresses (GUA, etc.) will be filtered
```

## How It Works

1. Listens for DNS queries on specified interface/address
2. Checks if query is for an internal domain
3. Forwards query to upstream DNS server
4. For internal domains: filters out public IPv6 (GUA) addresses, keeps only private addresses
5. For external domains: passes through unchanged
6. Returns filtered response to client

## License

MIT
