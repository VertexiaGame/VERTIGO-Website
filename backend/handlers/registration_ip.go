package handlers

import (
	"net/netip"
	"strings"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/config"
)

func registrationClientIP(c fiber.Ctx) string {
	peer, ok := netip.AddrFromSlice(c.RequestCtx().RemoteIP())
	if !ok {
		return ""
	}
	peer = peer.Unmap()
	cfg := config.Global
	if cfg == nil || !cfg.TrustProxy {
		return peer.String()
	}
	for _, proxy := range cfg.TrustedProxies {
		addr, ipErr := netip.ParseAddr(proxy)
		prefix, prefixErr := netip.ParsePrefix(proxy)
		if !(ipErr == nil && addr.Unmap() == peer) && !(prefixErr == nil && prefix.Contains(peer)) {
			continue
		}
		headers := c.Request().Header.PeekAll("CF-Connecting-IP")
		if len(headers) != 1 {
			return ""
		}
		visitor, err := netip.ParseAddr(strings.TrimSpace(string(headers[0])))
		if err != nil || visitor.Zone() != "" || visitor.IsUnspecified() || visitor.IsMulticast() {
			return ""
		}
		return visitor.Unmap().String()
	}
	return peer.String()
}
