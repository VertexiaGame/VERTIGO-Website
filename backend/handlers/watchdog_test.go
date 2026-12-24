package handlers

import (
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestWatchdogRequiresAdmin(t *testing.T) {
	t.Setenv("WATCHDOG_URL", "http://127.0.0.1:8123")
	app := fiber.New()
	if err := RegisterWatchdog(app); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response, err := app.Test(httptest.NewRequest(method, "/tests/watchdog", nil))
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.Header.Get("Location") != "/login" || !strings.Contains(response.Header.Get("Cache-Control"), "no-store") {
			t.Fatalf("%s exposed Watchdog without an admin session: %d", method, response.StatusCode)
		}
	}
}

func TestWatchdogRendersScoresAndPolicyDecisions(t *testing.T) {
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || r.URL.Path != "/predict" || request.Text != "test message" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"predictions":[{"label":"first","score":0.83,"threshold":0.75,"match":true},{"label":"second","score":0.06,"threshold":0.52}],"moderation":{"action":"allow"},"profile":"embedding","threads":4}`))
	}))
	defer worker.Close()
	client, err := newWatchdogClient(worker.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	result, status := client.predict(context.Background(), "test message")
	if status != http.StatusOK || len(result.Predictions) != 2 {
		t.Fatalf("unexpected worker response: %d %+v", status, result)
	}
	page, err := template.New("watchdog.html").ParseFiles("../../views/pages/watchdog.html")
	if err != nil {
		t.Fatal(err)
	}
	partial, err := os.ReadFile("../../views/components/admin/filter_tester.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := page.New("components/admin/filter_tester").Parse(string(partial)); err != nil {
		t.Fatal(err)
	}
	var html strings.Builder
	if err := page.Execute(&html, fiber.Map{"Result": result, "Content": "<script>alert(1)</script>", "WatchdogTest": true}); err != nil {
		t.Fatal(err)
	}
	for _, phrase := range []string{"0.8300 / 0.7500", "0.0600 / 0.5200", "Matched by rule", "Below threshold", "adm-filter-cat", "&lt;script&gt;"} {
		if !strings.Contains(html.String(), phrase) {
			t.Fatalf("missing rendered output %q", phrase)
		}
	}

	for _, state := range []struct {
		name string
		data fiber.Map
		want string
	}{
		{"TypeSafe", fiber.Map{"FilterReady": true, "WatchdogConfigured": true, "MaxContent": 500}, `id="filterRun"`},
		{"Watchdog", fiber.Map{"WatchdogTest": true, "CSRF": "token"}, `hx-target="#watchdogTester"`},
		{"Watchdog error", fiber.Map{"WatchdogTest": true, "Error": "Please try again."}, "Please try again."},
	} {
		t.Run(state.name, func(t *testing.T) {
			var output strings.Builder
			if err := page.ExecuteTemplate(&output, "components/admin/filter_tester", state.data); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), state.want) || !strings.Contains(output.String(), `aria-labelledby="filterResultTitle" hidden`) {
				t.Fatalf("unexpected empty tester markup: %s", output.String())
			}
		})
	}
}
