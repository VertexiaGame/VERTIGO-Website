package handlers

import (
	"strings"

	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/notifications"
	"vertexia-frontend/backend/service"

	"github.com/gofiber/fiber/v3"
)

type discordNotificationRow struct {
	notifications.Definition
	notifications.Preference
	Subscribed bool
}
type discordNotificationPage struct {
	Available, BotAvailable bool
	DiscordID, CSRF         string
	Personal, Moderation    []discordNotificationRow
}

func discordNotificationSettings(c fiber.Ctx, user *models.User) discordNotificationPage {
	result := discordNotificationPage{DiscordID: notifications.DiscordID(user.Socials), BotAvailable: service.DiscordNotifications.Enabled()}
	if result.DiscordID == "" || service.DiscordNotifications == nil {
		return result
	}
	prefs, err := service.DiscordNotifications.Preferences(c.Context(), user.ID, result.DiscordID)
	if err != nil {
		return result
	}
	result.Available = true
	result.CSRF = getCSRFToken(c)
	for _, d := range notifications.Definitions(user.Power) {
		p, subscribed := prefs[d.Key]
		if !subscribed {
			p = notifications.DefaultPreference(d.Key)
		}
		row := discordNotificationRow{Definition: d, Preference: p, Subscribed: subscribed}
		if d.MinimumPower > 0 {
			result.Moderation = append(result.Moderation, row)
		} else {
			result.Personal = append(result.Personal, row)
		}
	}
	return result
}

func SettingsDiscordNotificationsPost(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, err := getSettingsUser(c)
	if err != nil {
		return c.Redirect().To("/login")
	}
	if !sameDiscordSettingsOrigin(c) || !csrfValid(c) {
		return fiber.ErrForbidden
	}
	if service.DiscordNotifications == nil {
		return redirectDiscordSettings(c, "Discord notifications are unavailable.")
	}
	if notifications.DiscordID(user.Socials) == "" || c.FormValue("discord_id") != notifications.DiscordID(user.Socials) {
		return redirectDiscordSettings(c, "Discord link changed. Reload settings and try again.")
	}
	var prefs []notifications.Preference
	for _, d := range notifications.Definitions(user.Power) {
		if c.FormValue(d.Key+"_enabled") != "1" {
			continue
		}
		p := notifications.DefaultPreference(d.Key)
		p.Mode = c.FormValue(d.Key + "_mode")
		p.Timezone = strings.TrimSpace(c.FormValue(d.Key + "_timezone"))
		p.Outside = c.FormValue(d.Key + "_outside")
		p.IncludePreview = d.SupportsPreview() && c.FormValue(d.Key+"_preview") == "1"
		p.Start, err = notifications.ParseClock(c.FormValue(d.Key + "_start"))
		if err == nil {
			p.End, err = notifications.ParseClock(c.FormValue(d.Key + "_end"))
		}
		if err == nil {
			err = p.Validate()
		}
		if err != nil {
			return redirectDiscordSettings(c, d.Label+": "+err.Error())
		}
		prefs = append(prefs, p)
	}
	if err := service.DiscordNotifications.Save(c.Context(), user.ID, c.FormValue("discord_id"), prefs); err != nil {
		return redirectDiscordSettings(c, "Could not save Discord notifications. Reload and try again.")
	}
	return redirectDiscordSettings(c, "Discord notification preferences saved !")
}
