package handlers

import (
	"net"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/config"
)

func TestRegistrationClientIP(t *testing.T) {
	previous := config.Global
	t.Cleanup(func() { config.Global = previous })
	for _, test := range []struct {
		name       string
		trustProxy bool
		peer       string
		header     []string
		expected   string
	}{
		{"Cloudflare first visitor", false, "172.64.10.20", []string{"198.51.100.10"}, "198.51.100.10"},
		{"Cloudflare second visitor on same edge", false, "172.64.10.20", []string{"198.51.100.20"}, "198.51.100.20"},
		{"Cloudflare IPv6 edge", false, "2606:4700::1", []string{"2001:db8::5"}, "2001:db8::5"},
		{"Cloudflare missing header", false, "172.64.10.20", nil, ""},
		{"Cloudflare malformed header", false, "172.64.10.20", []string{"unknown"}, ""},
		{"Cloudflare header outside published range", false, "172.72.0.1", []string{"198.51.100.10"}, ""},
		{"direct connection", false, "172.72.0.1", nil, "172.72.0.1"},
		{"trusted CIDR", true, "192.0.2.10", []string{"2001:db8::5"}, "2001:db8::5"},
		{"trusted address", true, "127.0.0.1", []string{"::ffff:198.51.100.10"}, "198.51.100.10"},
		{"untrusted private peer carrying Cloudflare header", true, "10.0.0.5", []string{"198.51.100.10"}, ""},
		{"proxy disabled", false, "192.0.2.10", []string{"198.51.100.10"}, ""},
		{"missing header", true, "192.0.2.10", nil, ""},
		{"invalid header", true, "192.0.2.10", []string{"198.51.100.10, 198.51.100.20"}, ""},
		{"repeated header", true, "192.0.2.10", []string{"198.51.100.10", "198.51.100.20"}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			config.Global = &config.Config{TrustProxy: test.trustProxy, TrustedProxies: []string{"192.0.2.0/24", "127.0.0.1"}}
			app := fiber.New()
			app.Get("/", func(c fiber.Ctx) error {
				c.RequestCtx().SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP(test.peer)})
				if got := registrationClientIP(c); got != test.expected {
					t.Errorf("registration client IP = %q, want %q", got, test.expected)
				}
				return c.SendStatus(fiber.StatusNoContent)
			})
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set("X-Forwarded-For", "203.0.113.99")
			for _, value := range test.header {
				req.Header.Add("CF-Connecting-IP", value)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
		})
	}
}
