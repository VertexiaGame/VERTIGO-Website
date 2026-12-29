package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	"github.com/gofiber/template/html/v3"
)

func TestSettingsUsernamePostCSRF(t *testing.T) {
	const token = "session-token"
	app := fiber.New()
	app.Use(session.New(), func(c fiber.Ctx) error {
		session.FromContext(c).Set("csrf", token)
		return c.Next()
	})
	app.Post("/settings/username", SettingsUsernamePost)

	for _, tc := range []struct {
		name, field, query string
		status             int
	}{
		{name: "missing token", status: fiber.StatusForbidden},
		{name: "wrong token", field: "different-token", status: fiber.StatusForbidden},
		{name: "query token", query: "?csrf=" + token, status: fiber.StatusForbidden},
		{name: "matching token reaches authentication", field: token, status: fiber.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			if tc.field != "" {
				if err := form.WriteField("csrf", tc.field); err != nil {
					t.Fatal(err)
				}
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(fiber.MethodPost, "/settings/username"+tc.query, &body)
			req.Header.Set(fiber.HeaderContentType, form.FormDataContentType())
			req.Header.Set(fiber.HeaderAccept, fiber.MIMEApplicationJSON)
			res, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Errorf("status = %d, want %d", res.StatusCode, tc.status)
			}
		})
	}
}

func TestSettingsUsernameFormIncludesCSRF(t *testing.T) {
	engine := html.New("../../views", ".html")
	var output bytes.Buffer
	if err := engine.Render(&output, "components/settings/account", fiber.Map{"CSRF": "session-token"}); err != nil {
		t.Fatal(err)
	}
	_, afterAction, found := strings.Cut(output.String(), `<form action="/settings/username"`)
	usernameForm, _, closed := strings.Cut(afterAction, "</form>")
	if !found || !closed || !strings.Contains(usernameForm, `<input type="hidden" name="csrf" value="session-token">`) {
		t.Fatal("username form is missing its CSRF token")
	}
}
