package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// configures an explicitly invoked local notification test
type DemoOptions struct {
	Recipient      string
	ActorID        int // optional existing website user ID for avatar/profile
	SiteURL        string
	Only           string // empty sends every sample
	DryRun         bool
	WithoutContent bool
}

type demoEvent struct {
	name, kind, path string
	details          Details
}

const demoActorID = 2147483000

func demoEvents() []demoEvent {
	events := []demoEvent{
		{"direct_message", "message", "/messages/2147483000",
			Info("Conversation", "Direct message").WithPreview("royale shart clash")},
		{"group_message", "message", "/messages/groups/2147483001",
			Info("Conversation", "Group message", "Group", "Je sais pas moi", "Group ID", "2147483001").WithPreview("meow meow meow")},
		{"friend_request", "friend_request", "/friends", Details{}},
		{"follow", "follow", "/follows/2147483002", Details{}},
		{"feed_reply", "feed_reply", "/feed/2147483003?type=worldwide#feed-comment-2147483004",
			Info("Feed", "Worldwide feed", "Post ID", "2147483003", "Reply to", "Post", "Comment ID", "2147483004").WithPreview("Those new screenshots look amazing! Better than BH Next !1!1!1!1!1!")},
		{"forum_reply", "forum_reply", "/forum/t/2147483005?page=2#reply-2147483006",
			Info("Thread", "Show off your latest builds", "Board", "General discussion", "Thread ID", "2147483005", "Reply ID", "2147483006").WithPreview("skibi toielt")},
		{"trade_offer", "trade_offer", "/trades/2147483007",
			Info("Trade ID", "2147483007", "Type", "New offer", "You give", "Skibi Crown (#12)\n150 Vertices", "You receive", "Simulation Item (#7)\n500 Vertices")},
		{"trade_counteroffer", "trade_offer", "/trades/2147483008",
			Info("Trade ID", "2147483008", "Type", "Counteroffer to #2147483007", "You give", "Skibi Crown (#12)\n200 Vertices", "You receive", "Simulation Item (#7)")},
		{"trade_complete", "trade_complete", "/trades/2147483009",
			Info("Trade ID", "2147483009", "Type", "Accepted", "You give", "Skibi Crown (#12)", "You receive", "Simulation Item (#7)\n500 Vertices")},
		{"report_pending", "report_pending", "",
			Info("Report ID", "2147483010", "Reported content", "Forum reply", "Target ID", "2147483011", "Reported author ID", "2147483012", "Reason", "Inappropriate content").WithReportBody("imagine this text is bad ooo ooo")},
		{"shop_pending", "shop_pending", "",
			Info("Item", "Skibi Crown but 2", "Item ID", "2147483013", "Category", "hat", "Owner", "DemoPlayer", "Price", "250 Vertices / 50 Tickets", "Stock", "100")},
		{"asset_pending", "asset_pending", "",
			Info("Asset", "Idk some random mesh ig", "Asset ID", "2147483014", "Type", "Mesh", "Action", "New upload")},
		{"banner_pending", "banner_pending", "",
			Info("Banner ID", "2147483015", "Type", "image", "Location", "Profile header")},
		{"clan_media_pending", "clan_media_pending", "",
			Info("Clan", "Je sais pas moi", "Clan ID", "2147483016", "Media", "Icon, Banner")},
		{"game_media_pending", "game_media_pending", "",
			Info("Game", "Skibidiwars the Skyflusher Saga", "Game ID", "2147483017", "Media", "Icon, 2 thumbnails")},
		{"forum_image_pending", "forum_image_pending", "",
			Info("Thread", "Show off your latest builds", "Thread ID", "2147483005", "Reply ID", "2147483006", "New images", "2")},
		{"feed_image_pending", "feed_image_pending", "",
			Info("Feed", "Friends feed", "Post ID", "2147483018", "New images", "3")},
	}
	for i := range events {
		var labels []string
		switch events[i].kind {
		case "report_pending":
			labels = []string{"reported-image"}
		case "banner_pending":
			labels = []string{"profile-banner"}
		case "clan_media_pending":
			labels = []string{"clan-icon", "clan-banner"}
		case "game_media_pending":
			labels = []string{"game-icon", "game-thumbnail-1", "game-thumbnail-2"}
		case "forum_image_pending":
			labels = []string{"forum-image-1", "forum-image-2"}
		case "feed_image_pending":
			labels = []string{"feed-image-1", "feed-image-2", "feed-image-3"}
		}
		for _, label := range labels {
			events[i].details = events[i].details.WithImages(demoImage(label))
		}
	}
	return events
}

// its really just a pink image
func demoImage(label string) Attachment {
	w, h := 360, 200
	if strings.Contains(label, "icon") {
		w, h = 200, 200
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c := color.RGBA{255, 218, 249, 255}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}

	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return NewImage(label, out.Bytes())
}

func RunDemo(ctx context.Context, token string, opts DemoOptions, output io.Writer) error {
	return runDemo(ctx, newDiscordClient(token), opts, output, time.Second)
}

func runDemo(ctx context.Context, bot *discordClient, opts DemoOptions, output io.Writer, spacing time.Duration) error {
	site := strings.TrimRight(opts.SiteURL, "/")
	u, err := url.Parse(site)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" || len(site) > 400 {
		return errors.New("invalid public site URL")
	}
	if !opts.DryRun {
		n, err := strconv.ParseUint(opts.Recipient, 10, 64)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != opts.Recipient {
			return errors.New("provide a valid Discord user ID with -user")
		}
		if strings.TrimSpace(bot.token) == "" {
			return errors.New("DISCORD_BOT_TOKEN must be configured")
		}
	}
	var selected []demoEvent
	var names []string
	for _, event := range demoEvents() {
		names = append(names, event.name)
		if opts.Only == "" || opts.Only == event.name {
			selected = append(selected, event)
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("unknown -only value %q; choose %s", opts.Only, strings.Join(names, ", "))
	}
	actorID := opts.ActorID
	if actorID == 0 {
		actorID = demoActorID
	}
	if actorID < 1 {
		return errors.New("-actor-id must be a positive website user ID")
	}
	actor := actorInfo{ID: actorID, Username: "DemoPlayer", DisplayName: "Demo Player"}
	now := time.Now()
	// Use a single DM channel for the run, then obey the returned rate limits.
	var dm struct {
		ID string `json:"id"`
	}
	if !opts.DryRun {
		wait, err := demoPost(ctx, bot, "/users/@me/channels", map[string]string{"recipient_id": opts.Recipient}, &dm)
		if err != nil {
			return fmt.Errorf("open test DM: %w", err)
		}
		n, err := strconv.ParseUint(dm.ID, 10, 64)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != dm.ID {
			return errors.New("invalid DM channel response")
		}
		if !pause(ctx, wait) {
			return ctx.Err()
		}
	}
	for i, event := range selected {
		if err := ctx.Err(); err != nil {
			return err
		}
		def, ok := definition(event.kind)
		if !ok {
			return fmt.Errorf("unknown fixture notification kind %q", event.kind)
		}
		details := event.details
		if opts.WithoutContent {
			details.Preview = ""
		}
		path := event.path
		if event.name == "direct_message" {
			path = "/messages/" + strconv.Itoa(actor.ID)
		}
		link := site + safePath(path, def.DefaultPath)

		payload := notificationPayload(def, link, site, actor, details, uint64(now.UnixNano())+uint64(i), now)
		payload["content"] = fmt.Sprintf("**TEST %d/%d — %s** (fictional data)", i+1, len(selected), event.name)
		files := messageFiles(def, details)
		if opts.DryRun {
			if len(files) > 0 {
				payload["attachments"] = attachmentMetadata(files)
			}
			data, err := json.MarshalIndent(payload, "", "  ")
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(output, string(data)); err != nil {
				return err
			}
			continue
		}
		wait, err := demoPost(ctx, bot, "/channels/"+dm.ID+"/messages", payload, nil, files...)
		if err != nil {
			return fmt.Errorf("%s (%d/%d, %d sent): %w", event.name, i+1, len(selected), i, err)
		}
		fmt.Fprintf(output, "Sent %d/%d: %s\n", i+1, len(selected), event.name)
		if i+1 < len(selected) && !pause(ctx, max(wait, spacing)) {
			return ctx.Err()
		}
	}
	return nil
}

func demoPost(ctx context.Context, bot *discordClient, path string, payload, result any, files ...Attachment) (time.Duration, error) {
	for attempt := 0; ; attempt++ {
		var wait time.Duration
		var err error
		if len(files) > 0 {
			wait, err = bot.postMessage(ctx, path, payload.(map[string]any), files)
		} else {
			wait, err = bot.post(ctx, path, payload, result)
		}
		var apiErr *discordError
		if !errors.As(err, &apiErr) || apiErr.Status != 429 || attempt >= 3 {
			return wait, err
		}
		if !pause(ctx, wait) {
			return 0, ctx.Err()
		}
	}
}
