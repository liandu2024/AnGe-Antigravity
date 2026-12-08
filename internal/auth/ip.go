package auth

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
)

// NetworkInterfaceInfo describes one local RFC 1918 LAN IPv4 candidate detected on the host.
type NetworkInterfaceInfo struct {
	Name       string `json:"name"`
	IP         string `json:"ip"`
	URL        string `json:"url"`
	IsPhysical bool   `json:"is_physical"`
	IsPrimary  bool   `json:"is_primary"`
}

func isVirtualLANInterfaceName(name string) bool {
	n := strings.ToLower(name)
	keywords := []string{
		"utun", "tun", "tap", "wintun", "bridge", "vmenet", "anpi", "awdl", "llw",
		"clash", "sing-box", "singbox", "tailscale", "zerotier", "vmware",
		"virtual", "vbox", "vethernet", "hyper-v", "bluetooth", "蓝牙", "藍牙",
		"docker", "wg", "wireguard", "npcap", "teredo",
	}
	for _, kw := range keywords {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return false
}

func isPhysicalLANInterfaceName(name string) bool {
	n := strings.ToLower(name)
	for _, kw := range []string{"wlan", "wi-fi", "wifi", "以太网", "乙太網路", "イーサネット", "ethernet", "en0", "en1", "eth0", "eth1"} {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return false
}

func isOverlayVPNInterfaceName(name string) bool {
	n := strings.ToLower(name)
	for _, kw := range []string{"tailscale", "zerotier", "wireguard"} {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return n == "wg0" || strings.HasPrefix(n, "wg") && len(n) <= 4
}

// IsTailscaleCGNATIP reports whether ip belongs to the RFC 6598 CGNAT range (100.64.0.0/10)
// commonly used by Tailscale and private overlay meshes.
func IsTailscaleCGNATIP(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func isPrivateRFC1918IPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	if ip4[0] == 127 {
		return false
	}
	if ip4[0] == 169 && ip4[1] == 254 {
		return false
	}
	if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return false
	}
	if ip4[0] == 10 {
		return true
	}
	if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
		return true
	}
	if ip4[0] == 192 && ip4[1] == 168 {
		return true
	}
	return false
}

// DetectAllLANInterfaces enumerates all non-virtual, non-loopback RFC 1918 LAN IPv4 interfaces
// ordered with physical NICs first and deduplicated by IPv4 address.
func DetectAllLANInterfaces(port int) []NetworkInterfaceInfo {
	if port <= 0 || port > 65535 {
		port = 58900
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var physical []NetworkInterfaceInfo
	var secondary []NetworkInterfaceInfo
	var overlay []NetworkInterfaceInfo
	seenIPs := make(map[string]bool)

	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		isVirtual := isVirtualLANInterfaceName(iface.Name)
		isOverlay := isOverlayVPNInterfaceName(iface.Name)
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		phys := !isVirtual && isPhysicalLANInterfaceName(iface.Name)
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			isCGNAT := IsTailscaleCGNATIP(ip4)
			isRFC1918 := isPrivateRFC1918IPv4(ip4)
			if isVirtual {
				// Allow Tailscale/WireGuard/ZeroTier private overlay IPs (100.64.0.0/10 on utun/tailscale,
				// or RFC 1918 on explicit overlay VPN adapters), while still skipping Clash/sing-box Fake-IPs.
				if !isCGNAT && !(isOverlay && isRFC1918) {
					continue
				}
			} else if !isRFC1918 && !isCGNAT {
				continue
			}
			ipStr := ip4.String()
			if seenIPs[ipStr] {
				continue
			}
			seenIPs[ipStr] = true
			displayName := iface.Name
			if isCGNAT && !strings.Contains(strings.ToLower(displayName), "tailscale") {
				displayName = displayName + " (Tailscale/Private)"
			}
			item := NetworkInterfaceInfo{
				Name:       displayName,
				IP:         ipStr,
				URL:        fmt.Sprintf("http://%s:%d", ipStr, port),
				IsPhysical: phys,
			}
			if isVirtual || isCGNAT {
				overlay = append(overlay, item)
			} else if phys {
				physical = append(physical, item)
			} else {
				secondary = append(secondary, item)
			}
		}
	}

	out := make([]NetworkInterfaceInfo, 0, len(physical)+len(secondary)+len(overlay))
	out = append(out, physical...)
	out = append(out, secondary...)
	out = append(out, overlay...)
	if len(out) > 0 {
		out[0].IsPrimary = true
	}
	return out
}

// NetworkAddresses holds detected network IPs suitable for pairing.
type NetworkAddresses struct {
	LANIPv4 string
}

// DetectNetworkAddresses discovers local network IPv4 address.
func DetectNetworkAddresses() NetworkAddresses {
	var result NetworkAddresses

	if v := strings.TrimSpace(os.Getenv("MULTIGRAVITY_LAN_IPV4")); v != "" {
		result.LANIPv4 = v
	} else if v := strings.TrimSpace(os.Getenv("LAN_IPV4")); v != "" {
		result.LANIPv4 = v
	}

	if result.LANIPv4 != "" {
		return result
	}

	interfaces, err := net.Interfaces()
	if err != nil {
		return result
	}

	// isVirtualNetworkInterface checks whether an interface is a virtual adapter
	// (e.g. TUN/TAP, Clash, FlClash, sing-box, Tailscale, ZeroTier, VM, Docker, etc.).
	isVirtualNetworkInterface := func(name string) bool {
		n := strings.ToLower(name)
		keywords := []string{
			"utun", "tun", "tap", "wintun", "bridge", "vmenet", "anpi", "awdl", "llw",
			"clash", "sing-box", "singbox", "tailscale", "zerotier", "vmware",
			"virtual", "vbox", "vethernet", "hyper-v", "bluetooth", "蓝牙", "藍牙",
			"docker", "wg", "wireguard", "npcap", "teredo",
		}
		for _, kw := range keywords {
			if strings.Contains(n, kw) {
				return true
			}
		}
		return false
	}

	// isPhysicalNICName checks whether an interface looks like a primary physical network card.
	isPhysicalNICName := func(name string) bool {
		n := strings.ToLower(name)
		for _, kw := range []string{"wlan", "wi-fi", "wifi", "以太网", "乙太網路", "イーサネット", "ethernet", "en0", "en1", "eth0", "eth1"} {
			if strings.Contains(n, kw) {
				return true
			}
		}
		return false
	}

	// isPrivateOrLANIPv4 verifies that an IPv4 is a valid RFC 1918 private address:
	// - 10.0.0.0/8
	// - 172.16.0.0/12
	// - 192.168.0.0/16
	// Explicitly rejects APIPA (169.254.x.x) and Fake-IP / Benchmark (198.18.0.0/15).
	isPrivateOrLANIPv4 := func(ip net.IP) bool {
		ip4 := ip.To4()
		if ip4 == nil {
			return false
		}
		// Reject Loopback (127.0.0.0/8)
		if ip4[0] == 127 {
			return false
		}
		// Reject APIPA link-local (169.254.0.0/16)
		if ip4[0] == 169 && ip4[1] == 254 {
			return false
		}
		// Reject Benchmark / Proxy Fake-IP (198.18.0.0/15)
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return false
		}
		// 10.0.0.0/8
		if ip4[0] == 10 {
			return true
		}
		// 172.16.0.0/12
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		// 192.168.0.0/16
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
		return false
	}

	type ifaceInfo struct {
		iface net.Interface
		addrs []net.Addr
	}

	var physicalNICs []ifaceInfo
	var otherNICs []ifaceInfo

	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualNetworkInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		info := ifaceInfo{iface: iface, addrs: addrs}
		if isPhysicalNICName(iface.Name) {
			physicalNICs = append(physicalNICs, info)
		} else {
			otherNICs = append(otherNICs, info)
		}
	}

	// Priority 1: Scan physical NICs (Wi-Fi, Ethernet, en0, eth0)
	// Priority 2: Scan other non-virtual NICs
	candidateGroups := [][]ifaceInfo{physicalNICs, otherNICs}

	for _, group := range candidateGroups {
		for _, item := range group {
			for _, addr := range item.addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}

				if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
					continue
				}

				// IPv4
				if ip4 := ip.To4(); ip4 != nil {
					if result.LANIPv4 == "" && isPrivateOrLANIPv4(ip4) {
						result.LANIPv4 = ip4.String()
					}
					continue
				}
			}
		}
	}

	return result
}

// IsLoopbackAddr checks whether a remote address (host:port or bare IP) is from localhost.
func IsLoopbackAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// IsPrivateLANAddr checks whether a remote address belongs to an RFC 1918 private IPv4,
// RFC 6598 CGNAT/Tailscale (100.64.0.0/10), or private IPv6 (ULA / link-local) subnet.
func IsPrivateLANAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	// IPv4 RFC 1918 + RFC 6598 CGNAT (Tailscale / private mesh VPNs)
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 10 {
			return true
		}
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
		if IsTailscaleCGNATIP(ip4) {
			return true
		}
		return false
	}
	// IPv6 Private (ULA or link-local)
	return ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// IsCloudflareRequest reports whether the request originated through a Cloudflare Tunnel.
func IsCloudflareRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.TrimSpace(r.Header.Get("CF-Connecting-IP")) != "" ||
		strings.TrimSpace(r.Header.Get("CF-Ray")) != ""
}

// IsProxiedRequest reports whether the request carries any reverse-proxy or tunnel forwarding header.
// Address-based implicit trust (loopback / TrustLAN) must always reject proxied requests so local
// reverse proxies (Nginx, Caddy, Traefik, FRP, NAS reverse proxy, Tailscale Serve) cannot grant
// unauthenticated access to external callers (CRIT-01).
func IsProxiedRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if IsCloudflareRequest(r) {
		return true
	}
	for _, hdr := range []string{
		"X-Forwarded-For",
		"X-Real-IP",
		"Forwarded",
		"X-Forwarded-Proto",
		"X-Forwarded-Host",
	} {
		if strings.TrimSpace(r.Header.Get(hdr)) != "" {
			return true
		}
	}
	return false
}

// IsListenAddrLoopback reports whether the gateway listen host is loopback-only.
// Empty host, 0.0.0.0, :: and [::] bind all interfaces and are not loopback.
func IsListenAddrLoopback(host string) bool {
	h := strings.TrimSpace(host)
	h = strings.Trim(h, "[]")
	if h == "" || h == "0.0.0.0" || h == "::" {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// IsTrustedProxyPeer reports whether remoteAddr is a trusted reverse proxy hop
// permitted to supply forwarding headers (X-Forwarded-For, X-Real-IP, Forwarded, X-Forwarded-Host)
// or PROXY protocol headers. Loopback peers are always trusted; additional IPs or CIDRs
// can be configured via MULTIGRAVITY_TRUSTED_PROXIES / MGY_TRUSTED_PROXIES / TRUSTED_PROXIES.
func IsTrustedProxyPeer(remoteAddr string) bool {
	ipStr := CleanIP(remoteAddr)
	if IsLoopbackAddr(ipStr) || strings.EqualFold(ipStr, "localhost") || ipStr == "" {
		return true
	}
	peerIP := net.ParseIP(ipStr)
	if peerIP == nil {
		return false
	}
	for _, key := range []string{"MULTIGRAVITY_TRUSTED_PROXIES", "MGY_TRUSTED_PROXIES", "TRUSTED_PROXIES"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		for _, entry := range strings.Split(raw, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if strings.Contains(entry, "/") {
				if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(peerIP) {
					return true
				}
			} else if targetIP := net.ParseIP(strings.Trim(entry, "[]")); targetIP != nil && targetIP.Equal(peerIP) {
				return true
			}
		}
	}
	return false
}

// IsHTTPSRequest reports whether the client reached the gateway over HTTPS, either directly
// via native TLS or behind a TLS-terminating reverse proxy (X-Forwarded-Proto, RFC 7239 Forwarded,
// or CF-Visitor).
func IsHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if xfp := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xfp != "" {
		first := strings.TrimSpace(strings.Split(xfp, ",")[0])
		if strings.EqualFold(first, "https") {
			return true
		}
	}
	if fwd := strings.TrimSpace(r.Header.Get("Forwarded")); fwd != "" {
		for _, part := range strings.Split(fwd, ",") {
			for _, kv := range strings.Split(part, ";") {
				kv = strings.TrimSpace(kv)
				if len(kv) > 6 && strings.EqualFold(kv[:6], "proto=") {
					val := strings.Trim(strings.TrimSpace(kv[6:]), `"`)
					if strings.EqualFold(val, "https") {
						return true
					}
				}
			}
		}
	}
	return strings.Contains(strings.ToLower(r.Header.Get("CF-Visitor")), `"scheme":"https"`)
}

// EffectiveRequestHost resolves the external Host[:Port] seen by the client when behind a
// trusted reverse proxy (honoring X-Forwarded-Host, RFC 7239 Forwarded host=, and X-Forwarded-Port),
// falling back to r.Host for direct connections.
func EffectiveRequestHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := strings.TrimSpace(r.Host)
	if !IsTrustedProxyPeer(r.RemoteAddr) {
		return host
	}
	if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
		if first := strings.TrimSpace(strings.Split(xfh, ",")[0]); first != "" {
			host = first
		}
	} else if fwd := strings.TrimSpace(r.Header.Get("Forwarded")); fwd != "" {
		for _, kv := range strings.Split(strings.Split(fwd, ",")[0], ";") {
			kv = strings.TrimSpace(kv)
			if len(kv) > 5 && strings.EqualFold(kv[:5], "host=") {
				val := strings.Trim(strings.TrimSpace(kv[5:]), `"`)
				if val != "" {
					host = val
					break
				}
			}
		}
	}
	if host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		if xfp := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Port"), ",")[0]); xfp != "" && xfp != "80" && xfp != "443" {
			if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
				host = "[" + host + "]"
			}
			host = host + ":" + xfp
		}
	}
	return host
}

func extractForwardedForIP(header string) string {
	if header == "" {
		return ""
	}
	entries := strings.Split(header, ",")
	for i := len(entries) - 1; i >= 0; i-- {
		for _, kv := range strings.Split(entries[i], ";") {
			kv = strings.TrimSpace(kv)
			if len(kv) > 4 && strings.EqualFold(kv[:4], "for=") {
				val := strings.Trim(strings.TrimSpace(kv[4:]), `"`)
				if val == "" || strings.EqualFold(val, "unknown") || strings.HasPrefix(val, "_") {
					continue
				}
				candidate := CleanIP(val)
				if candidate != "" && net.ParseIP(candidate) != nil && !IsTrustedProxyPeer(candidate) {
					return candidate
				}
			}
		}
	}
	return ""
}

// ExtractClientIP resolves the real client IP address from an incoming HTTP request.
// It prioritizes CleanIP(r.RemoteAddr) (which carries the true client IP
// when using AdaptiveListener with PROXY protocol or direct socket connections).
// If r.RemoteAddr is a trusted reverse proxy (loopback or listed in MULTIGRAVITY_TRUSTED_PROXIES),
// it extracts the client IP from reverse-proxy forwarding headers.
func ExtractClientIP(r *http.Request) string {
	ip := CleanIP(r.RemoteAddr)

	// Forwarded-for headers are client-controlled unless a trusted proxy wrote them, so they are only
	// honoured when the socket peer is loopback or explicitly listed in MULTIGRAVITY_TRUSTED_PROXIES.
	if IsTrustedProxyPeer(ip) {
		cfIP := CleanIP(strings.TrimSpace(r.Header.Get("CF-Connecting-IP")))
		hasCFRay := strings.TrimSpace(r.Header.Get("CF-Ray")) != ""
		fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
		realIP := strings.TrimSpace(r.Header.Get("X-Real-IP"))

		// Authoritative Cloudflare CDN requests carry CF-Ray (or have no competing local proxy XFF/X-Real-IP).
		// Behind a non-CF reverse proxy (which appends X-Forwarded-For without CF-Ray), ignore client-forged CF-Connecting-IP.
		if hasCFRay {
			if cfIP != "" && net.ParseIP(cfIP) != nil {
				return cfIP
			}
			return ip
		}
		if cfIP != "" && net.ParseIP(cfIP) != nil && fwd == "" && realIP == "" {
			return cfIP
		}

		// Prefer the rightmost untrusted X-Forwarded-For entry (appended by our nearest reverse proxy)
		// before X-Real-IP (which proxies such as Caddy/Traefik pass through untouched from clients).
		if fwd != "" {
			parts := strings.Split(fwd, ",")
			fallback := ""
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := CleanIP(strings.TrimSpace(parts[i]))
				if candidate == "" || net.ParseIP(candidate) == nil {
					continue
				}
				if fallback == "" {
					fallback = candidate
				}
				if !IsTrustedProxyPeer(candidate) {
					return candidate
				}
			}
			if fallback != "" {
				return fallback
			}
		}
		if realIP != "" {
			c := CleanIP(realIP)
			if net.ParseIP(c) != nil {
				return c
			}
		}
		if stdFwd := extractForwardedForIP(strings.TrimSpace(r.Header.Get("Forwarded"))); stdFwd != "" {
			return stdFwd
		}
	}

	return ip
}

// RateLimitKeyIP normalizes an IP for rate-limiting.
// For IPv6 addresses, it aggregates by the /64 subnet (standard ISP subscriber allocation)
// to prevent rate-limit evasion via SLAAC/privacy address rotation (M-4).
// Loopback and IPv4 addresses are returned as single IPs.
func RateLimitKeyIP(addr string) string {
	ipStr := CleanIP(addr)
	parsed := net.ParseIP(ipStr)
	if parsed == nil {
		return ipStr
	}
	if parsed.IsLoopback() {
		return "loopback"
	}
	if ip4 := parsed.To4(); ip4 != nil {
		return ip4.String()
	}
	// IPv6: aggregate by /64 prefix
	mask64 := net.CIDRMask(64, 128)
	masked := parsed.Mask(mask64)
	return masked.String() + "/64"
}



