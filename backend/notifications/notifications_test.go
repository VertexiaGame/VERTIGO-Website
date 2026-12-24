package notifications

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vertexia-frontend/backend/models"
)

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestDailySchedule(t *testing.T) {
	p := DefaultPreference("message")
	p.Timezone = "Europe/Paris"
	p.Mode = "allow"
	p.Outside = "defer"
	p.Start = 8 * 60
	p.End = 22 * 60
	cases := []struct {
		name, event, now, want string
		keep                   bool
	}{
		{"allowed", "2026-12-23T09:00:00Z", "2026-12-23T09:01:00Z", "2026-12-23T09:01:00Z", true},
		{"wait overnight", "2026-12-23T22:00:00Z", "2026-12-23T22:00:00Z", "2026-12-24T07:00:00Z", true},
		{"summer offset", "2026-07-23T04:00:00Z", "2026-07-23T04:00:00Z", "2026-07-23T06:00:00Z", true},
		{"end exclusive", "2026-12-23T21:00:00Z", "2026-12-23T21:00:00Z", "2026-12-24T07:00:00Z", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			due, keep := p.Due(at(c.event), at(c.now))
			if keep != c.keep || !due.Equal(at(c.want)) {
				t.Fatalf("due=%v keep=%v", due, keep)
			}
		})
	}
	p.Outside = "skip"
	if _, keep := p.Due(at("2026-12-23T22:00:00Z"), at("2026-12-24T08:00:00Z")); keep {
		t.Fatal("quiet-hours event was not skipped")
	}
	p.Mode = "mute"
	p.Start = 22 * 60
	p.End = 8 * 60
	p.Outside = "defer"
	due, keep := p.Due(at("2026-12-23T23:00:00Z"), at("2026-12-23T23:00:00Z"))
	if !keep || !due.Equal(at("2026-12-24T07:00:00Z")) {
		t.Fatalf("overnight mute due=%v keep=%v", due, keep)
	}
	p.Mode = "allow"
	due, keep = p.Due(at("2026-12-23T23:00:00Z"), at("2026-12-23T23:00:00Z"))
	if !keep || !due.Equal(at("2026-12-23T23:00:00Z")) {
		t.Fatal("overnight allow failed")
	}
}

func TestDSTGapAndValidation(t *testing.T) {
	p := DefaultPreference("message")
	p.Mode = "allow"
	p.Outside = "defer"
	p.Timezone = "Europe/Paris"
	p.Start = 2 * 60
	p.End = 2*60 + 30

	due, keep := p.Due(at("2026-03-29T00:00:00Z"), at("2026-03-29T00:00:00Z"))
	if !keep || !due.Equal(at("2026-03-30T00:00:00Z")) {
		t.Fatalf("DST gap due=%v keep=%v", due, keep)
	}
	p.Start = p.End
	if p.Validate() == nil {
		t.Fatal("equal non-always endpoints accepted")
	}
	p.Start = 120
	p.Timezone = "Local"
	if p.Validate() == nil {
		t.Fatal("server-local timezone accepted")
	}
	for _, s := range []string{"24:00", "09:60", "9:00", "+1:00", "aa:bb"} {
		if _, err := ParseClock(s); err == nil {
			t.Errorf("bad clock accepted: %s", s)
		}
	}
}

func TestCatalogPermissionAndLink(t *testing.T) {
	for _, d := range Definitions(models.PowerAssetCreator) {
		if d.MinimumPower > 0 {
			t.Fatal("asset creator received a staff definition")
		}
	}
	if len(Definitions(models.PowerModerator)) != len(catalog) {
		t.Fatal("moderator cannot view all registered subscriptions")
	}
	if DiscordID(`{"discord":"legacy handle"}`) != "" {
		t.Fatal("legacy handle was accepted")
	}
	if DiscordID(`{"discord_id":"123456789012345678"}`) != "123456789012345678" {
		t.Fatal("verified ID not read")
	}
	for _, s := range []string{"//evil.example", "https://evil.example", "/\\evil.example"} {
		if safePath(s, "/friends") != "/friends" {
			t.Errorf("unsafe path allowed: %s", s)
		}
	}
}

func TestDiscordClient(t *testing.T) {
	var count int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if r.Header.Get("Authorization") != "Bot test-token" {
			t.Error("missing bot auth")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if count == 1 {
			if r.URL.Path != "/users/@me/channels" || body["recipient_id"] != "123" {
				t.Error("wrong Create DM request")
			}
			io.WriteString(w, `{"id":"456"}`)
			return
		}
		if r.URL.Path != "/channels/456/messages" {
			t.Error("wrong channel endpoint")
		}
		if body["flags"] != nil || body["enforce_nonce"] != true || body["nonce"] != "vtx-7" {
			t.Errorf("wrong payload: %v", body)
		}
		if _, present := body["embeds"]; !present {
			t.Error("rich embed missing")
		}
		raw, _ := json.Marshal(body)
		if !strings.Contains(string(raw), "https://vertexia.xyz/messages/1") {
			t.Error("missing site link")
		}
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"retry_after":1.25}`)
	}))
	defer server.Close()
	client := newDiscordClient("test-token")
	client.api = server.URL
	client.http = server.Client()
	d, _ := definition("message")
	wait, err := client.send(context.Background(), "123", d, "https://vertexia.xyz/messages/1", "https://vertexia.xyz", actorInfo{ID: 1, Username: "Alice"}, &Details{}, 7, time.Now(), nil)
	if err == nil || wait != 1250*time.Millisecond || count != 2 {
		t.Fatalf("429 wait=%v err=%v requests=%d", wait, err, count)
	}
}

func TestRichEmbed(t *testing.T) {
	d, _ := definition("message")
	details := Info("Conversation", "Group message", "Group", "__Fake__ [link](https://bad.example)").WithPreview("Hello @everyone <@123>!")
	payload := notificationPayload(d, "https://vertexia.xyz/messages/groups/2", "https://vertexia.xyz", actorInfo{ID: 5, Username: "alice", DisplayName: "Alice"}, details, 1, at("2026-12-23T12:00:00Z"))
	if payload["flags"] != nil {
		t.Fatal("Components V2 flag prevents embeds")
	}
	embeds := payload["embeds"].([]any)
	embed := embeds[0].(map[string]any)
	if embed["timestamp"] != "2026-12-23T12:00:00Z" || embed["title"] != "New group message" || embed["description"] != escapeDiscord(details.Preview) {
		t.Fatalf("missing timestamp, title, or full message: %v", embed)
	}
	author := embed["author"].(map[string]string)
	if author["url"] != "https://vertexia.xyz/user/5" || !strings.Contains(author["icon_url"], "/avatar/headshot/5.png") {
		t.Fatal("missing profile/avatar")
	}
	fields := embed["fields"].([]any)
	if strings.Contains(embed["description"].(string), "@everyone") {
		t.Fatal("unsafe message mention")
	}
	for _, f := range fields {
		if f.(map[string]any)["name"] == "Preview" {
			t.Fatal("message must not have a preview field")
		}
	}
	if strings.Contains(fields[0].(map[string]any)["value"].(string), "[link](") {
		t.Fatal("unescaped user-authored link")
	}
	staff, _ := definition("report_pending")
	body, _ := json.Marshal(notificationPayload(staff, "https://vertexia.xyz/admin?tab=reports", "https://vertexia.xyz", actorInfo{}, details, 2, time.Now()))
	if strings.Contains(string(body), "Hello") {
		t.Fatal("moderation preview leaked")
	}
	large := Details{}
	for i := 0; i < 20; i++ {
		large.Fields = append(large.Fields, Field{strings.Repeat("*", 200), strings.Repeat("*", 1000)})
	}
	large.Preview = strings.Repeat("*", 1000)
	feed, _ := definition("feed_reply")
	bounded := large.bounded(feed)
	if len(bounded.Fields) != 6 || len([]rune(bounded.Preview)) != 1000 {
		t.Fatalf("unexpected limits %+v", bounded)
	}
}

func TestSimplifiedDirectMessageAndFriendRequest(t *testing.T) {
	actor := actorInfo{ID: 5, Username: "alice", DisplayName: "Alice"}
	const site = "https://vertexia.xyz"
	dm, _ := definition("message")
	friend, _ := definition("friend_request")

	body := strings.Repeat("*", 1900) + strings.Repeat("v", 90) + "vro"
	details := Info("Conversation", "Direct message").WithPreview(body)
	if dm.contentText(body) != body {
		t.Fatal("a valid full-length message was truncated or modified")
	}
	for _, tc := range []struct {
		def                      Definition
		details                  Details
		title, path, description string
	}{
		{dm, details, "New direct message", "/messages/5", escapeDiscord(body)},
		{dm, Info("Conversation", "Direct message"), "New direct message", "/messages/5", "**" + escapeDiscord(actor.label()) + "** sent you a message."},
		{friend, Details{}, "New friend request", "/friends", "**" + escapeDiscord(actor.label()) + "** sent you a friend request."},
	} {
		payload := notificationPayload(tc.def, site+tc.path, site, actor, tc.details, 1, time.Now())
		embed := payload["embeds"].([]any)[0].(map[string]any)
		if embed["title"] != tc.title || embed["description"] != tc.description || embed["fields"] != nil {
			t.Fatalf("unexpected simplified embed for %s", tc.title)
		}
		if embed["footer"].(map[string]string)["text"] != "VERTEXIA" {
			t.Fatal("redundant footer label")
		}
		buttons := payload["components"].([]any)[0].(map[string]any)["components"].([]any)
		if len(buttons) != 2 || buttons[0].(map[string]any)["url"] != site+tc.path {
			t.Fatal("missing action/profile buttons")
		}
	}
	feed, _ := definition("feed_reply")
	embed := notificationPayload(feed, site+"/", site, actor, Details{}.WithPreview(strings.Repeat("a", 2000)), 1, time.Now())["embeds"].([]any)[0].(map[string]any)
	if embed["fields"] != nil || embed["description"] != strings.Repeat("a", 2000) {
		t.Fatal("reply content must be the full description")
	}
}
