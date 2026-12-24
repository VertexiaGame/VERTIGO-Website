package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
)

type watchdogClient struct {
	endpoint string
	http     *http.Client
}

type watchdogPrediction struct {
	Label           string  `json:"label"`
	Score           float64 `json:"score"`
	Threshold       float64 `json:"threshold"`
	RawMatch        bool    `json:"raw_match"`
	Match           bool    `json:"match"`
	ThresholdStatus string  `json:"threshold_status"`
}

func (p watchdogPrediction) DisplayLabel() string {
	return strings.ReplaceAll(strings.ReplaceAll(p.Label, "_", " "), "lgbtq", "LGBTQ")
}

type watchdogResult struct {
	Predictions []watchdogPrediction `json:"predictions"`
	Moderation  struct {
		Action  string   `json:"action"`
		Reasons []string `json:"reasons"`
	} `json:"moderation"`
	Profile     string  `json:"profile"`
	Threads     int     `json:"threads"`
	InferenceMS float64 `json:"inference_ms"`
	Error       string  `json:"error"`
}

func newWatchdogClient(address, timeout string) (*watchdogClient, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("invalid WATCHDOG_URL")
	}
	ip := net.ParseIP(u.Hostname())
	port, portErr := strconv.Atoi(u.Port())
	if u.Scheme != "http" || ip == nil || !ip.IsLoopback() || portErr != nil || port < 1 || port > 65535 ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("WATCHDOG_URL must be an HTTP loopback origin with a port")
	}
	deadline := 15 * time.Second
	if timeout != "" {
		deadline, err = time.ParseDuration(timeout)
		if err != nil || deadline <= 0 {
			return nil, fmt.Errorf("WATCHDOG_TIMEOUT must be a positive duration")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxConnsPerHost = 1
	return &watchdogClient{
		endpoint: u.JoinPath("predict").String(),
		http: &http.Client{Timeout: deadline, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (client *watchdogClient) predict(ctx context.Context, message string) (watchdogResult, int) {
	unavailable := watchdogResult{Error: "The Watchdog worker is unavailable. Try again after checking its status."}
	body, err := json.Marshal(struct {
		Text string `json:"text"`
	}{Text: message})
	if err != nil {
		return unavailable, fiber.StatusServiceUnavailable
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint, bytes.NewReader(body))
	if err != nil {
		return unavailable, fiber.StatusServiceUnavailable
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.http.Do(request)
	if err != nil {
		return unavailable, fiber.StatusServiceUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusBadRequest {
		return unavailable, fiber.StatusServiceUnavailable
	}
	var result watchdogResult
	if err := json.NewDecoder(io.LimitReader(response.Body, smallBodyMax)).Decode(&result); err != nil {
		return unavailable, fiber.StatusServiceUnavailable
	}
	if response.StatusCode == http.StatusBadRequest && result.Error != "" {
		return watchdogResult{Error: result.Error}, fiber.StatusBadRequest
	}
	if len(result.Predictions) == 0 || (result.Moderation.Action != "allow" && result.Moderation.Action != "review") {
		return unavailable, fiber.StatusServiceUnavailable
	}
	return result, fiber.StatusOK
}

func watchdogConfigured() bool {
	return strings.TrimSpace(os.Getenv("WATCHDOG_URL")) != ""
}

func RegisterWatchdog(app *fiber.App) error {
	address := strings.TrimSpace(os.Getenv("WATCHDOG_URL"))
	if address == "" {
		return nil
	}
	client, err := newWatchdogClient(address, strings.TrimSpace(os.Getenv("WATCHDOG_TIMEOUT")))
	if err != nil {
		return err
	}
	handler := func(c fiber.Ctx) error {
		c.Set(fiber.HeaderCacheControl, "private, no-store")
		if _, err := getAdminUser(c); err != nil {
			return adminAuthError(c, err)
		}
		page := fiber.Map{"Title": "Watchdog", "CSRF": getCSRFToken(c), "WatchdogTest": true}
		if c.Method() == fiber.MethodPost {
			if !csrfValid(c) {
				return c.SendStatus(fiber.StatusForbidden)
			}
			raw := c.FormValue("content")
			page["Content"] = raw
			content := strings.Join(strings.Fields(raw), " ")
			if content == "" {
				page["Error"] = "Enter a text message."
				c.Status(fiber.StatusBadRequest)
			} else {
				result, status := client.predict(c.Context(), content)
				if status == fiber.StatusOK {
					page["Result"] = result
				} else {
					page["Error"] = result.Error
				}
				c.Status(status)
			}
			if c.Get("HX-Request") == "true" {
				return c.Render("components/admin/filter_tester", page)
			}
		}
		return Render(c, "pages/watchdog", page)
	}
	app.Get("/tests/watchdog", handler)
	app.Post("/tests/watchdog", handler)
	return nil
}
