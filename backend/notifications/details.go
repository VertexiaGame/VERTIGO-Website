package notifications

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// snapshot captured when the website event succeeds
type Details struct {
	Fields       []Field      `json:"fields,omitempty"`
	Preview      string       `json:"-"`
	ReportBody   string       `json:"report_body,omitempty"`
	Images       []Attachment `json:"-"`
	EvidencePart string       `json:"evidence_part,omitempty"`
}
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// accepts alternating field names and values
func Info(pairs ...string) Details {
	var d Details
	for i := 0; i+1 < len(pairs); i += 2 {
		d.Fields = append(d.Fields, Field{pairs[i], pairs[i+1]})
	}
	return d
}
func (d Details) WithPreview(text string) Details { d.Preview = text; return d }

func (d Details) WithImages(files ...Attachment) Details {
	d.Images = append(d.Images, files...)
	return d
}
func (d Details) WithReportBody(body string) Details { d.ReportBody = body; return d }

func (d Definition) SupportsPreview() bool {
	return d.Key == "message" || d.Key == "forum_reply" || d.Key == "feed_reply"
}

func cleanText(value string, limit int) string {
	value = strings.ToValidUTF8(value, "�")
	value = strings.Map(func(r rune) rune {
		// keep ordinary line breaks but strip control and formatting
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, value)
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > limit {
		value = string([]rune(value)[:limit-1]) + "…"
	}
	return value
}

// preserve full content
func (d Definition) contentText(value string) string {
	if !d.SupportsPreview() {
		return ""
	}
	limit := 5000
	if d.Key == "message" {
		limit = 2000
	}
	return cleanContent(value, limit)
}

func cleanContent(value string, limit int) string {
	value = strings.ToValidUTF8(value, "�")
	value = strings.Map(func(r rune) rune {
		// preserve line breaks, tabs and emojis but remove formatting and other invisible characters
		if r == '\n' || r == '\t' || r == '\u200d' || r == '\u200c' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, value)
	if runes := []rune(value); len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return value
}

func (d Details) bounded(def Definition) Details {
	var out Details
	for _, field := range d.Fields {
		name, value := cleanText(field.Name, 64), cleanText(field.Value, 250)
		if name != "" && value != "" {
			out.Fields = append(out.Fields, Field{name, value})
		}
		if len(out.Fields) >= 6 {
			break
		}
	}
	out.Preview = def.contentText(d.Preview)
	if def.Key == "report_pending" && def.MinimumPower > 0 {
		out.ReportBody = cleanContent(d.ReportBody, 12000)
	}
	if def.supportsEvidence() {
		out.Images = d.Images
		out.EvidencePart = cleanText(d.EvidencePart, 80)
	}
	return out
}

// discord markdown escaping prevents text from becoming a link, heading, mention or code block
func escapeDiscord(value string) string {
	return strings.NewReplacer(
		"\\", "\\\\", "*", "\\*", "_", "\\_", "~", "\\~", "`", "\\`", "|", "\\|",
		">", "\\>", "<", "\\<", "[", "\\[", "]", "\\]", "(", "\\(", ")", "\\)",
		"#", "\\#", "@", "@\u200b",
	).Replace(value)
}

type actorInfo struct {
	ID                    int
	Username, DisplayName string
}

func (a actorInfo) label() string {
	username, display := cleanText(a.Username, 64), cleanText(a.DisplayName, 80)
	if username == "" {
		if a.ID > 0 {
			return fmt.Sprintf("User #%d", a.ID)
		}
		return "VERTEXIA"
	}
	if display == "" || display == username {
		return "@" + username
	}
	return display + " (@" + username + ")"
}

func eventDescription(kind string) (string, string, int) {
	switch kind {
	case "message":
		return "You received a new message.", "Open conversation", 0x5865F2
	case "friend_request":
		return "Sent you a friend request.", "View friend requests", 0x57F287
	case "follow":
		return "Started following your profile.", "View followers", 0x57F287
	case "feed_reply":
		return "Replied to your feed post or comment.", "View reply", 0x9B59B6
	case "forum_reply":
		return "Replied to your forum thread.", "Read forum reply", 0x9B59B6
	case "trade_offer":
		return "Sent you a trade offer.", "Review trade", 0x3498DB
	case "trade_complete":
		return "Accepted your trade offer.", "View completed trade", 0x57F287
	case "report_pending":
		return "Submitted a report for staff review.", "Review reports", 0xED4245
	case "shop_pending":
		return "Submitted a shop item for approval.", "Review shop queue", 0xF0A84B
	case "asset_pending":
		return "Submitted an asset for approval.", "Review asset queue", 0xF0A84B
	case "banner_pending":
		return "Submitted a profile banner for approval.", "Review banner queue", 0xF0A84B
	case "clan_media_pending":
		return "Submitted clan media for approval.", "Review clan media", 0xF0A84B
	case "game_media_pending":
		return "Submitted game media for approval.", "Review game media", 0xF0A84B
	case "forum_image_pending":
		return "Submitted forum images for approval.", "Review forum images", 0xF0A84B
	case "feed_image_pending":
		return "Submitted feed images for approval.", "Review feed images", 0xF0A84B
	default:
		return "", "Open review queue", 0xF0A84B
	}
}
