# OpenWrt Installation

## Install

```bash
# Copy binary
scp dns6-filter-private-arm64 router:/usr/local/bin/dns6-filter-private

# Copy init script
scp openwrt/dns6-filter-private.init router:/etc/init.d/dns6-filter-private
ssh router "chmod +x /etc/init.d/dns6-filter-private"

# Copy config
scp openwrt/dns6-filter-private.config router:/etc/config/dns6-filter-private

# Enable and start service
ssh router "/etc/init.d/dns6-filter-private enable"
ssh router "/etc/init.d/dns6-filter-private start"
```

## Configuration

Edit `/etc/config/dns6filter`:

```
config dns6-filter-private 'config'
	option enabled '1'
	option listen_addr ''              # Specific IP (overrides listen_interface), or '0.0.0.0' for all
	option listen_interface ''         # Interface name (e.g. tailscale0) - binds to all IPs on interface
	option listen_port '53'            # Use 5354 if using port forward approach
	option upstream_dns '127.0.0.1'    # Upstream DNS server
	option internal_domains '.local .home.arpa .ts.net'  # Space or comma separated
	option log_level 'info'            # info or debug
```

Filters out all public IPv6 addresses (GUA) and keeps only private addresses:
- ULA (fc00::/7) - includes your local ULA and Tailscale (fd7a:115c:a1e0::/48)
- Link-local (fe80::/10)

## Deployment Options

### Option 1: Bind to VPN Interface (Simple)

Bind directly to the VPN interface on port 53:
Make sure the router's DNS Server is not listening on that address.

```
option listen_interface 'tailscale0'
option listen_port '53'
```

Then configure Tailscale to advertise the Tailscale IP as DNS server.

### Option 2: Port Forward from Tailscale Zone (Recommended)

This approach handles the case where Tailscale clients try to use the LAN subnet route address (e.g., 192.168.1.1) 
as DNS server, which would bypass the filter.

1. **Configure dns6-filter-private to listen on a different port:**
   ```
   option listen_addr '0.0.0.0'
   option listen_port '5354'
   ```

2. **Add firewall DNAT rule to redirect DNS from Tailscale zone:**
   
   Via UCI:
   ```bash
   uci add firewall redirect
   uci set firewall.@redirect[-1].name='DNS IPv6 Filter'
   uci set firewall.@redirect[-1].src='tailscale'
   uci set firewall.@redirect[-1].src_dport='53'
   uci set firewall.@redirect[-1].dest_port='5354'
   uci set firewall.@redirect[-1].target='DNAT'
   uci set firewall.@redirect[-1].proto='tcp udp'
   uci commit firewall
   /etc/init.d/firewall reload
   ```
   
   Or via LuCI: Network → Firewall → Port Forwards → Add
   - Name: DNS IPv6 Filter
   - Protocol: TCP+UDP
   - Source zone: tailscale
   - Source port: 53
   - Destination port: 5354

**Result:**
- LAN clients → dnsmasq directly (unfiltered)
- Tailscale clients → port forward → dns6-filter-private → dnsmasq (filtered)

## Service Management

```bash
/etc/init.d/dns6-filter-private start
/etc/init.d/dns6-filter-private stop
/etc/init.d/dns6-filter-private restart
/etc/init.d/dns6-filter-private status
/etc/init.d/dns6-filter-private enable   # Start on boot
/etc/init.d/dns6-filter-private disable  # Don't start on boot
```

## Logs

```bash
logread | grep dns6-filter-private
```
