package handlers

import (
	"errors"
	"net"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/service"
)

func isValidStudioRedirectURI(uri string) bool {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Hostname() != "127.0.0.1" {
		return false
	}
	port, err := strconv.ParseUint(parsed.Port(), 10, 16)
	if err != nil || port == 0 {
		return false
	}
	return uri == "http://"+net.JoinHostPort("127.0.0.1", strconv.FormatUint(port, 10))+"/studio/callback"
}

func studioAuthHeaders(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "no-referrer")
}

func studioAuthPageURL(state string) string {
	return "/studio/auth?state=" + url.QueryEscape(state)
}

func StudioAuthStart(c fiber.Ctx) error {
	studioAuthHeaders(c)
	var body struct {
		RedirectURI string `json:"redirect_uri"`
		Challenge   string `json:"code_challenge"`
	}
	if err := c.Bind().JSON(&body); err != nil || !isValidStudioRedirectURI(body.RedirectURI) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid Studio authorization request"})
	}
	if service.StudioAuth == nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	state, err := service.StudioAuth.StartAuthorization(body.RedirectURI, body.Challenge)
	if errors.Is(err, service.ErrInvalidStudioChallenge) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		recordInternalError(c, err)
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	return c.JSON(fiber.Map{"state": state})
}

func StudioAuthGet(c fiber.Ctx) error {
	studioAuthHeaders(c)
	state := c.Query("state")
	if service.User == nil || service.StudioAuth == nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	redirectURI, ok := service.StudioAuth.PendingRedirect(state)
	if !ok {
		return c.Status(fiber.StatusBadRequest).SendString("Start a new sign-in from Studio.")
	}

	username := GetActiveUser(c)
	if username == "" {
		return c.Redirect().To("/login?next=" + url.QueryEscape(studioAuthPageURL(state)))
	}
	user, err := service.User.GetUserByUsername(username)
	if err != nil || user == nil {
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	displayName := user.DisplayName
	if displayName == "" {
		displayName = user.Username
	}
	return Render(c, "pages/studio_auth", fiber.Map{
		"Title":       "Authorize VERTEXIA Studio - VERTEXIA",
		"State":       state,
		"RedirectURI": redirectURI,
		"Username":    username,
		"DisplayName": displayName,
		"UserID":      user.ID,
		"CSRFToken":   getCSRFToken(c),
	}, "layouts/main")
}

func StudioAuthAllow(c fiber.Ctx) error {
	return finishStudioAuth(c, true)
}

func StudioAuthDeny(c fiber.Ctx) error {
	return finishStudioAuth(c, false)
}

func finishStudioAuth(c fiber.Ctx, allow bool) error {
	studioAuthHeaders(c)
	username := GetActiveUser(c)
	if username == "" {
		return c.Redirect().To("/login")
	}
	if c.Request().URI().QueryArgs().Has("csrf") || !csrfValid(c) {
		return c.SendStatus(fiber.StatusForbidden)
	}
	if service.User == nil || service.StudioAuth == nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	user, err := service.User.GetUserByUsername(username)
	if err != nil || user == nil {
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	state := string(c.Request().PostArgs().Peek("state"))
	redirectURI, code, err := service.StudioAuth.FinishAuthorization(state, user.ID, allow)
	if errors.Is(err, service.ErrInvalidStudioAuthorization) {
		return c.Status(fiber.StatusBadRequest).SendString("Start a new sign-in from Studio.")
	}
	if err != nil {
		recordInternalError(c, err)
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	query := url.Values{"state": {state}}
	if allow {
		query.Set("code", code)
	} else {
		query.Set("error", "access_denied")
	}
	return c.Redirect().Status(fiber.StatusSeeOther).To(redirectURI + "?" + query.Encode())
}

func StudioAuthExchange(c fiber.Ctx) error {
	studioAuthHeaders(c)
	var body struct {
		Code     string `json:"code"`
		Verifier string `json:"code_verifier"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.Code == "" || body.Verifier == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Missing or invalid code or verifier"})
	}
	if service.StudioAuth == nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	user, err := service.StudioAuth.ConsumeCode(body.Code, body.Verifier)
	if errors.Is(err, service.ErrInvalidStudioCode) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		recordInternalError(c, err)
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	return c.JSON(fiber.Map{
		"uid":         user.ID,
		"username":    user.Username,
		"displayname": user.DisplayName,
		"ukey":        user.Unikey,
	})
}
