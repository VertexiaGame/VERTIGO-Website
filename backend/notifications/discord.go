package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

type discordClient struct {
	token, api string
	http       *http.Client
}
type discordError struct{ Status int }

func (e *discordError) Error() string { return fmt.Sprintf("Discord API HTTP %d", e.Status) }

func newDiscordClient(token string) *discordClient {
	return &discordClient{token: token, api: "https://discord.com/api/v10", http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func secondsDuration(s string) time.Duration {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}

	return time.Duration(math.Ceil(min(v, 3600)*1000)) * time.Millisecond
}
func (d *discordClient) post(ctx context.Context, path string, payload any, result any) (time.Duration, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	return d.postRequest(ctx, path, "application/json", bytes.NewReader(data), result)
}

func (d *discordClient) postRequest(ctx context.Context, path, contentType string, reader io.Reader, result any) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.api+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bot "+d.token)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "VertexiaNotifications (https://vertexia.xyz, 1.0)")
	resp, err := d.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode == 429 {
		var limit struct {
			RetryAfter float64 `json:"retry_after"`
		}
		_ = json.Unmarshal(body, &limit)
		retry := max(secondsDuration(resp.Header.Get("Retry-After")), secondsDuration(strconv.FormatFloat(limit.RetryAfter, 'f', -1, 64)))
		if retry == 0 {
			retry = 5 * time.Second
		}
		return retry, &discordError{Status: 429}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, &discordError{Status: resp.StatusCode}
	}
	wait := time.Duration(0)
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		wait = secondsDuration(resp.Header.Get("X-RateLimit-Reset-After"))
	}
	if result != nil {
		if err := json.Unmarshal(body, result); err != nil {
			return 0, err
		}
	}
	return wait, nil
}

func embedText(value string) (string, bool) {
	escaped := escapeDiscord(value)
	units, cut := 0, 0
	for i, r := range escaped {
		units += utf16.RuneLen(r)
		if units <= 4095 {
			cut = i + utf8.RuneLen(r)
		}
		if units > 4096 {
			return strings.TrimRight(escaped[:cut], "\\") + "…", true
		}
	}
	return escaped, false
}

func messageFiles(def Definition, details Details) []Attachment {
	details = details.bounded(def)
	var files []Attachment
	if def.supportsEvidence() {
		files = append(files, details.Images...)
	}
	text, name := details.Preview, "full-reply.txt"
	if def.Key == "report_pending" {
		text, name = details.ReportBody, "SPOILER_reported-content.txt"
	}
	if _, truncated := embedText(text); truncated {
		files = append(files, Attachment{Name: name, Data: []byte(text)})
	}
	return files
}

func attachmentMetadata(files []Attachment) []map[string]any {
	meta := make([]map[string]any, 0, len(files))
	for i, file := range files {
		meta = append(meta, map[string]any{"id": i, "filename": file.Name})
	}
	return meta
}

func (d *discordClient) postMessage(ctx context.Context, path string, payload map[string]any, files []Attachment) (time.Duration, error) {
	if len(files) == 0 {
		return d.post(ctx, path, payload, nil)
	}
	payload["attachments"] = attachmentMetadata(files)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	if err := writer.WriteField("payload_json", string(data)); err != nil {
		return 0, err
	}
	for i, file := range files {
		part, err := writer.CreateFormFile(fmt.Sprintf("files[%d]", i), file.Name)
		if err != nil {
			return 0, err
		}
		if _, err = part.Write(file.Data); err != nil {
			return 0, err
		}
	}
	if err := writer.Close(); err != nil {
		return 0, err
	}
	if body.Len() > 25<<20 {
		return 0, fmt.Errorf("Discord multipart payload exceeds limit")
	}
	return d.postRequest(ctx, path, writer.FormDataContentType(), &body, nil)
}

func visibleField(kind, name, value string) bool {
	var allowed []string
	switch kind {
	case "message":
		allowed = []string{"Group"}
	case "friend_request", "follow", "banner_pending":
		return false
	case "feed_reply":
		allowed = []string{"Feed"}
	case "forum_reply":
		allowed = []string{"Thread", "Board", "Thread ID"}
	case "trade_offer", "trade_complete":
		allowed = []string{"You give", "You receive"}
	case "report_pending":
		allowed = []string{"Report ID", "Reported content", "Target ID", "Reported author ID", "Reason"}
	case "shop_pending":
		if name == "Stock" {
			n, err := strconv.Atoi(value)
			return err == nil && n > 0
		}
		allowed = []string{"Item", "Item ID", "Category", "Price"}
	case "asset_pending":
		allowed = []string{"Asset", "Asset ID", "Type"}
	case "clan_media_pending":
		allowed = []string{"Clan", "Clan ID"}
	case "game_media_pending":
		allowed = []string{"Game", "Game ID"}
	case "forum_image_pending":
		allowed = []string{"Thread", "Thread ID", "Reply ID"}
	case "feed_image_pending":
		allowed = []string{"Post ID"}
	default:
		return true
	}
	for _, field := range allowed {
		if name == field {
			return true
		}
	}
	return false
}

func notificationPayload(def Definition, link, siteURL string, actor actorInfo, details Details, jobID uint64, created time.Time) map[string]any {
	action, button, color := eventDescription(def.Key)
	description := def.Description
	if action != "" && actor.ID > 0 {
		if def.Key == "message" {
			description = "**" + escapeDiscord(actor.label()) + "** sent you a message."
		} else {
			description = "**" + escapeDiscord(actor.label()) + "** " + strings.ToLower(action[:1]) + action[1:]
		}
	}
	if def.MinimumPower > 0 {
		if actor.ID > 0 && action == "" {
			description = "**" + escapeDiscord(actor.label()) + "** submitted content for moderation."
		}
		color = 0xF0A84B
		if def.Key == "report_pending" {
			color = 0xED4245
		}
	}
	if def.MinimumPower == 0 && action == "" {
		color = 0x5865F2
		button = "Open VERTEXIA"
	}
	details = details.bounded(def)
	title := def.Title
	groupMessage := def.Key == "message" && strings.Contains(link, "/messages/groups/")
	if def.Key == "message" {
		for _, field := range details.Fields {
			if field.Name == "Conversation" && field.Value == "Group message" {
				groupMessage = true
			}
		}
		title = "New direct message"
		if groupMessage {
			title = "New group message"
		}
	}
	if def.SupportsPreview() && details.Preview != "" {
		description, _ = embedText(details.Preview)
	}
	if def.Key == "report_pending" {
		if details.ReportBody != "" {
			description, _ = embedText(details.ReportBody)
		} else if len(details.Images) != 0 {
			description = "Reported content contains no text. See the attached images."
		}
	}
	if def.Key == "trade_offer" {
		for _, field := range details.Fields {
			if field.Name == "Type" && strings.HasPrefix(field.Value, "Counteroffer") {
				title = "New trade counteroffer"
				if actor.ID > 0 {
					description = "**" + escapeDiscord(actor.label()) + "** sent you a trade counteroffer."
				}
			}
		}
	}
	footer := map[string]string{"text": "VERTEXIA • " + def.Label}
	if def.Key == "message" || def.Key == "friend_request" {
		footer["text"] = "VERTEXIA"
	}
	if details.EvidencePart != "" {
		footer["text"] += " • " + details.EvidencePart
	}
	embed := map[string]any{
		"title": title, "url": link, "description": description, "color": color,
		"timestamp": created.UTC().Format(time.RFC3339),
		"footer":    footer,
	}
	if strings.HasPrefix(siteURL, "https://") {
		footer["icon_url"] = strings.TrimRight(siteURL, "/") + "/static/branding/VERTEXIA.png"
	}
	buttons := []any{map[string]any{"type": 2, "style": 5, "label": button, "url": link}}
	if actor.ID > 0 {
		profile := strings.TrimRight(siteURL, "/") + "/user/" + strconv.Itoa(actor.ID)
		avatar := strings.TrimRight(siteURL, "/") + "/api/v1/avatar/headshot/" + strconv.Itoa(actor.ID) + ".png"
		author := map[string]string{"name": actor.label(), "url": profile}
		if strings.HasPrefix(siteURL, "https://") {
			author["icon_url"] = avatar
			embed["thumbnail"] = map[string]string{"url": avatar}
		}
		embed["author"] = author
		if profile != link {
			buttons = append(buttons, map[string]any{"type": 2, "style": 5, "label": "View profile", "url": profile})
		}
	}
	fields := make([]any, 0, len(details.Fields)+2)
	if actor.ID > 0 && def.MinimumPower > 0 {
		fields = append(fields, map[string]any{"name": "User ID", "value": strconv.Itoa(actor.ID), "inline": true})
	}
	for _, field := range details.Fields {
		if !visibleField(def.Key, field.Name, field.Value) || (def.Key == "message" && !groupMessage) {
			continue
		}
		inline := strings.HasSuffix(field.Name, " ID") || field.Name == "Type" || field.Name == "Category" || field.Name == "Stock" || field.Name == "New images"
		fields = append(fields, map[string]any{"name": escapeDiscord(field.Name), "value": escapeDiscord(field.Value), "inline": inline})
	}
	if len(fields) > 0 {
		embed["fields"] = fields
	}
	return map[string]any{
		"nonce":            "vtx-" + strconv.FormatUint(jobID, 10),
		"enforce_nonce":    true,
		"allowed_mentions": map[string]any{"parse": []string{}},
		"embeds":           []any{embed},
		"components":       []any{map[string]any{"type": 1, "components": buttons}},
	}
}
func (d *discordClient) send(ctx context.Context, recipient string, def Definition, link, siteURL string, actor actorInfo, details *Details, jobID uint64, created time.Time, beforeSend func() error) (time.Duration, error) {
	var dm struct {
		ID string `json:"id"`
	}
	wait, err := d.post(ctx, "/users/@me/channels", map[string]string{"recipient_id": recipient}, &dm)
	if err != nil {
		return wait, err
	}
	n, err := strconv.ParseUint(dm.ID, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != dm.ID {
		return 0, fmt.Errorf("invalid DM channel response")
	}
	if beforeSend != nil {
		if err := beforeSend(); err != nil {
			return 0, err
		}
	}
	messageWait, err := d.postMessage(ctx, "/channels/"+dm.ID+"/messages", notificationPayload(def, link, siteURL, actor, *details, jobID, created), messageFiles(def, *details))
	if err != nil {
		return messageWait, err
	}
	return max(wait, messageWait), nil
}
