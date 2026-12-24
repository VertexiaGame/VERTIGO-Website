package handlers

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gofiber/template/html/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/notifications"
)

func TestDiscordNotificationSettingsTemplate(t *testing.T) {
	engine := html.New("../../views", ".html")
	if err := engine.Load(); err != nil {
		t.Fatal(err)
	}
	render := func(power int) string {
		page := discordNotificationPage{Available: true, BotAvailable: true, DiscordID: "123", CSRF: "test"}
		for _, d := range notifications.Definitions(power) {
			row := discordNotificationRow{Definition: d, Preference: notifications.DefaultPreference(d.Key), Subscribed: d.Key == "message"}
			if d.MinimumPower > 0 {
				page.Moderation = append(page.Moderation, row)
			} else {
				page.Personal = append(page.Personal, row)
			}
		}
		var buf bytes.Buffer
		if err := engine.Render(&buf, "components/settings/discord_notifications", page); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	member := render(models.PowerMember)
	if !strings.Contains(member, `name="message_enabled" value="1" checked`) || !strings.Contains(member, `name="message_timezone"`) || !strings.Contains(member, `value="defer"`) {
		t.Fatal("member preferences did not render")
	}
	if !strings.Contains(member, `name="message_preview"`) || strings.Contains(member, `name="friend_request_preview"`) || strings.Contains(member, `class="setin"`) {
		t.Fatal("invalid preview controls or absolute-positioned input class")
	}
	if strings.Contains(member, `name="report_pending_enabled"`) {
		t.Fatal("moderation option shown to member")
	}
	staff := render(models.PowerTrainee)
	if !strings.Contains(staff, "Moderation notifications") || !strings.Contains(staff, `name="report_pending_enabled"`) {
		t.Fatal("moderation options missing")
	}
}
