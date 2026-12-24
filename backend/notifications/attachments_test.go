package notifications

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestAllEmbedFields(t *testing.T) {
	expected := map[string][]string{
		"direct_message": nil, "group_message": {"Group"}, "friend_request": nil, "follow": nil,
		"feed_reply": {"Feed"}, "forum_reply": {"Thread", "Board", "Thread ID"},
		"trade_offer": {"You give", "You receive"}, "trade_counteroffer": {"You give", "You receive"},
		"trade_complete": {"You give", "You receive"},
		"report_pending": {"User ID", "Report ID", "Reported content", "Target ID", "Reported author ID", "Reason"},
		"shop_pending":   {"User ID", "Item", "Item ID", "Category", "Price", "Stock"},
		"asset_pending":  {"User ID", "Asset", "Asset ID", "Type"},
		"banner_pending": {"User ID"}, "clan_media_pending": {"User ID", "Clan", "Clan ID"},
		"game_media_pending":  {"User ID", "Game", "Game ID"},
		"forum_image_pending": {"User ID", "Thread", "Thread ID", "Reply ID"},
		"feed_image_pending":  {"User ID", "Post ID"},
	}
	for _, event := range demoEvents() {
		t.Run(event.name, func(t *testing.T) {
			def, _ := definition(event.kind)
			payload := notificationPayload(def, "https://vertexia.xyz"+event.path, "https://vertexia.xyz", actorInfo{ID: 5}, event.details, 1, time.Now())
			embed := payload["embeds"].([]any)[0].(map[string]any)
			var got []string
			if fields, ok := embed["fields"].([]any); ok {
				for _, field := range fields {
					got = append(got, field.(map[string]any)["name"].(string))
				}
			}
			if !reflect.DeepEqual(got, expected[event.name]) {
				t.Fatalf("got %v, want %v", got, expected[event.name])
			}
			if def.SupportsPreview() && embed["description"] != escapeDiscord(event.details.Preview) {
				t.Error("not actual text")
			}
			if event.kind == "report_pending" && embed["description"] != escapeDiscord(event.details.ReportBody) {
				t.Error("missing reported body")
			}
			if def.supportsEvidence() && len(messageFiles(def, event.details)) == 0 {
				t.Error("missing dummy media")
			}
		})
	}
}

func TestLongReplyAttachmentAndPrivacy(t *testing.T) {
	d, _ := definition("forum_reply")
	text := strings.Repeat("dj", 2000)
	details := Info("Thread", "Test").WithPreview(text)
	payload := notificationPayload(d, "https://vertexia.xyz/forum", "https://vertexia.xyz", actorInfo{ID: 1}, details, 1, time.Now())
	desc := payload["embeds"].([]any)[0].(map[string]any)["description"].(string)
	if len(utf16.Encode([]rune(desc))) > 4096 || !strings.HasSuffix(desc, "…") {
		t.Fatal("bad embed limit")
	}
	files := messageFiles(d, details)
	if len(files) != 1 || string(files[0].Data) != text || files[0].Name != "full-reply.txt" {
		t.Fatal("full text missing")
	}
	details.Preview = ""
	if len(messageFiles(d, details)) != 0 {
		t.Fatal("privacy leak")
	}
}

func TestEvidenceBatchesAndImmutableBytes(t *testing.T) {
	a := demoImage("test")
	original := bytes.Clone(a.Data)
	copied := NewImage("proof", a.Data)
	a.Data[0] = 0
	if !bytes.Equal(copied.Data, original) || copied.Name != "SPOILER_proof.png" {
		t.Fatal("evidence was mutated")
	}
	large := Attachment{Name: "SPOILER_test.png", Data: make([]byte, maxEvidenceFile)}
	files := []Attachment{large, large, large, large, large, large}
	batches := evidenceBatches(files)
	if len(batches) != 3 || len(batches[0]) != 2 || len(batches[1]) != 2 || len(batches[2]) != 2 {
		t.Fatal("oversized batch")
	}
	d, _ := definition("report_pending")
	raw, err := json.Marshal(Details{}.WithImages(copied).WithReportBody("reported text").bounded(d))
	if err != nil || strings.Contains(string(raw), "SPOILER_") || !strings.Contains(string(raw), "reported text") {
		t.Fatal("media must be stored separately from metadata")
	}
	member, _ := definition("message")
	if len(messageFiles(member, Details{}.WithImages(copied).WithReportBody("secret"))) != 0 {
		t.Fatal("evidence leaked into member notification")
	}
}
