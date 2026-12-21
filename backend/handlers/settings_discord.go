package handlers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/gob"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"vertexia-frontend/backend/config"
	"vertexia-frontend/backend/service"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	"golang.org/x/oauth2"
)

const (
	discordCallbackPath   = "/discord/callback"
	discordOAuthIssuer    = "https://discord.com"
	discordOAuthStateKey  = "discord_oauth_attempt"
	discordOAuthNoticeKey = "discord_oauth_notice"
)

type discordOAuthAttempt struct {
	State     string
	Verifier  string
	Callback  string
	UserID    int
	ExpiresAt time.Time
}

func init() {
	gob.Register(discordOAuthAttempt{})
}

var discordOAuthHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func discordOAuthOrigin(host string) string {
	switch strings.ToLower(host) {
	case "vertexia.xyz", "vertexia.xyz:443":
		return "https://vertexia.xyz"
	case "www.vertexia.xyz", "www.vertexia.xyz:443":
		return "https://www.vertexia.xyz"
	case "127.0.0.1:3000":
		return "http://127.0.0.1:3000"
	default:
		return ""
	}
}

func settingsDiscordOAuthConfig(c fiber.Ctx) *oauth2.Config {
	origin := discordOAuthOrigin(string(c.Request().Header.Host()))
	cfg := config.Global
	if origin == "" || cfg == nil || cfg.DiscordAppID == "" || cfg.DiscordAppSecret == "" {
		return nil
	}
	return &oauth2.Config{
		ClientID:     cfg.DiscordAppID,
		ClientSecret: cfg.DiscordAppSecret,
		RedirectURL:  origin + discordCallbackPath,
		Scopes:       []string{"identify"},
		Endpoint: oauth2.Endpoint{
			AuthURL:   discordOAuthIssuer + "/oauth2/authorize",
			TokenURL:  discordOAuthIssuer + "/api/oauth2/token",
			AuthStyle: oauth2.AuthStyleInHeader,
		},
	}
}

func sameDiscordSettingsOrigin(c fiber.Ctx) bool {
	origin := discordOAuthOrigin(string(c.Request().Header.Host()))
	return origin != "" && c.Get("Origin") == origin
}

func redirectDiscordSettings(c fiber.Ctx, message string) error {
	session.FromContext(c).Set(discordOAuthNoticeKey, message)
	return c.Redirect().Status(fiber.StatusSeeOther).To("/settings?tab=profile#discordSocialSettings")
}

func SettingsDiscordConnect(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, err := getSettingsUser(c)
	if err != nil {
		return c.Redirect().To("/login")
	}
	oauth := settingsDiscordOAuthConfig(c)
	if oauth == nil {
		return redirectDiscordSettings(c, "Discord linking is unavailable.")
	}
	if !sameDiscordSettingsOrigin(c) {
		return fiber.ErrForbidden
	}

	attempt := discordOAuthAttempt{
		State:     rand.Text(),
		Verifier:  oauth2.GenerateVerifier(),
		Callback:  oauth.RedirectURL,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	session.FromContext(c).Set(discordOAuthStateKey, attempt)
	return c.Redirect().Status(fiber.StatusSeeOther).To(oauth.AuthCodeURL(attempt.State, oauth2.S256ChallengeOption(attempt.Verifier)))
}

func SettingsDiscordCallback(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	user, err := getSettingsUser(c)
	if err != nil {
		return c.Redirect().To("/login")
	}

	sess := session.FromContext(c)
	attempt, ok := sess.Get(discordOAuthStateKey).(discordOAuthAttempt)
	oauth := settingsDiscordOAuthConfig(c)
	if !ok || oauth == nil || attempt.Callback != oauth.RedirectURL || attempt.UserID != user.ID ||
		!time.Now().Before(attempt.ExpiresAt) ||
		subtle.ConstantTimeCompare([]byte(c.Query("state")), []byte(attempt.State)) != 1 {
		return redirectDiscordSettings(c, "This Discord link request is invalid or expired. Please try again.")
	}
	sess.Delete(discordOAuthStateKey)

	if c.Query("error") == "access_denied" {
		return redirectDiscordSettings(c, "Discord linking was canceled.")
	}
	code, issuer := c.Query("code"), c.Query("iss")
	if code == "" || (issuer != "" && issuer != discordOAuthIssuer) {
		return redirectDiscordSettings(c, "Discord authorization failed. Please try again.")
	}

	ctx := context.WithValue(c.Context(), oauth2.HTTPClient, discordOAuthHTTPClient)
	token, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(attempt.Verifier))
	if err != nil {
		return redirectDiscordSettings(c, "Discord authorization failed. Please try again.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discordOAuthIssuer+"/api/v10/users/@me", nil)
	if err != nil {
		return fiber.ErrInternalServerError
	}
	response, err := oauth.Client(ctx, token).Do(req)
	if err != nil {
		return redirectDiscordSettings(c, "Could not read your Discord profile. Please try again.")
	}
	defer response.Body.Close()

	var profile struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	if response.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&profile) != nil ||
		profile.Username == "" {
		return redirectDiscordSettings(c, "Could not read your Discord profile. Please try again.")
	}
	id, err := strconv.ParseUint(profile.ID, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != profile.ID {
		return redirectDiscordSettings(c, "Could not read your Discord profile. Please try again.")
	}
	if err := service.CheckSubmissionText(c.Context(), profile.Username); err != nil {
		return redirectDiscordSettings(c, err.Error())
	}
	if err := service.User.UpdateDiscordSocial(c.Context(), user.ID, profile.ID, profile.Username); err != nil {
		return redirectDiscordSettings(c, "Could not save your Discord link. Please try again.")
	}
	return redirectDiscordSettings(c, "Discord account linked successfully !")
}

func SettingsDiscordUnlink(c fiber.Ctx) error {
	user, err := getSettingsUser(c)
	if err != nil {
		return c.Redirect().To("/login")
	}
	if !sameDiscordSettingsOrigin(c) {
		return fiber.ErrForbidden
	}
	session.FromContext(c).Delete(discordOAuthStateKey)
	if err := service.User.UpdateDiscordSocial(c.Context(), user.ID, "", ""); err != nil {
		return redirectDiscordSettings(c, "Could not remove your Discord link. Please try again.")
	}
	return redirectDiscordSettings(c, "Discord link removed successfully !")
}
