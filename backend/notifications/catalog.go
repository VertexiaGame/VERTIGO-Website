package notifications

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // time zones even on hosts without zoneinfo installed

	"vertexia-frontend/backend/models"
)

type Definition struct {
	Key, Label, Description, Title string
	MinimumPower                   int
	DefaultPath                    string
}

// add new notification types here
var catalog = []Definition{
	{"message", "Private messages", "New direct or group messages.", "New message", 0, "/messages"},
	{"friend_request", "Friend requests", "Someone sends you a friend request.", "New friend request", 0, "/friends"},
	{"follow", "New followers", "Someone follows your profile.", "New follower", 0, "/friends"},
	{"feed_reply", "Feed replies", "Someone replies to your feed post or comment.", "New feed reply", 0, "/"},
	{"forum_reply", "Forum replies", "Someone replies to your forum thread.", "New forum reply", 0, "/forum"},
	{"trade_offer", "Trade offers", "Someone sends you a trade offer.", "New trade offer", 0, "/trades"},
	{"trade_complete", "Completed trades", "Someone accepts your trade offer.", "Trade completed", 0, "/trades"},
	{"report_pending", "New reports", "A new report was submitted for review.", "New moderation report", models.PowerTrainee, "/admin?tab=reports"},
	{"shop_pending", "Shop item approvals", "A shop item was submitted for approval.", "New shop item submission", models.PowerTrainee, "/admin?tab=shop"},
	{"asset_pending", "Asset approvals", "An asset was submitted for approval.", "New asset submission", models.PowerTrainee, "/admin?tab=assets"},
	{"banner_pending", "Profile banner approvals", "A profile banner was submitted for approval.", "New banner submission", models.PowerTrainee, "/admin?tab=banners"},
	{"clan_media_pending", "Clan media approvals", "A clan icon or banner was submitted for approval.", "New clan media submission", models.PowerTrainee, "/admin?tab=clanmedia"},
	{"game_media_pending", "Game media approvals", "A game icon or thumbnails were submitted for approval.", "New game media submission", models.PowerTrainee, "/admin?tab=gamemedia"},
	{"forum_image_pending", "Forum image approvals", "A forum image was submitted for approval.", "New forum image submission", models.PowerTrainee, "/admin?tab=forumimages"},
	{"feed_image_pending", "Feed image approvals", "A feed image was submitted for approval.", "New feed image submission", models.PowerTrainee, "/admin?tab=feedimages"},
}

func (d Definition) Available(power int) bool { return d.MinimumPower == 0 || power >= d.MinimumPower }

func Definitions(power int) []Definition {
	var defs []Definition
	for _, d := range catalog {
		if d.Available(power) {
			defs = append(defs, d)
		}
	}
	return defs
}

func definition(key string) (Definition, bool) {
	for _, d := range catalog {
		if d.Key == key {
			return d, true
		}
	}
	return Definition{}, false
}

func DiscordID(socials string) string {
	var data map[string]string
	if json.Unmarshal([]byte(socials), &data) != nil {
		return ""
	}
	id := data["discord_id"]
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != id {
		return ""
	}
	return id
}

type Preference struct {
	Kind           string
	Mode           string // always, allow (only inside window), mute (outside window)
	Timezone       string
	Start, End     int    // minutes since local midnight
	Outside        string // skip or defer
	IncludePreview bool
}

func DefaultPreference(key string) Preference {
	return Preference{Kind: key, Mode: "always", Timezone: "UTC", Start: 480, End: 1320, Outside: "skip"}
}

func ParseClock(value string) (int, error) {
	if len(value) != 5 || value[2] != ':' {
		return 0, errors.New("use HH:MM")
	}
	for _, i := range []int{0, 1, 3, 4} {
		if value[i] < '0' || value[i] > '9' {
			return 0, errors.New("use HH:MM")
		}
	}
	h, _ := strconv.Atoi(value[:2])
	m, _ := strconv.Atoi(value[3:])
	if h > 23 || m > 59 {
		return 0, errors.New("invalid time")
	}
	return h*60 + m, nil
}
func (p Preference) StartClock() string { return fmt.Sprintf("%02d:%02d", p.Start/60, p.Start%60) }
func (p Preference) EndClock() string   { return fmt.Sprintf("%02d:%02d", p.End/60, p.End%60) }

func (p Preference) Validate() error {
	if p.Mode != "always" && p.Mode != "allow" && p.Mode != "mute" {
		return errors.New("invalid schedule mode")
	}
	if p.Outside != "skip" && p.Outside != "defer" {
		return errors.New("invalid outside-hours behavior")
	}
	if p.Start < 0 || p.Start >= 1440 || p.End < 0 || p.End >= 1440 || (p.Mode != "always" && p.Start == p.End) {
		return errors.New("choose two different valid times")
	}
	if p.Timezone == "" || len(p.Timezone) > 128 || p.Timezone == "Local" || strings.HasPrefix(p.Timezone, "/") || strings.Contains(p.Timezone, "..") {
		return errors.New("invalid timezone")
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return errors.New("invalid timezone (use an IANA name such as Europe/Paris)")
	}
	return nil
}

func (p Preference) allowedAt(t time.Time, loc *time.Location) bool {
	if p.Mode == "always" {
		return true
	}
	local := t.In(loc)
	minute := local.Hour()*60 + local.Minute()
	inside := minute >= p.Start && minute < p.End
	if p.Start > p.End {
		inside = minute >= p.Start || minute < p.End
	}
	if p.Mode == "mute" {
		return !inside
	}
	return inside
}

// this function decides if this event can be sent now, should be delayed, or dropped
func (p Preference) Due(event, now time.Time) (time.Time, bool) {
	if p.Validate() != nil {
		return time.Time{}, false
	}
	loc, _ := time.LoadLocation(p.Timezone)
	if p.Outside == "skip" && !p.allowedAt(event, loc) {
		return time.Time{}, false
	}
	if p.allowedAt(now, loc) {
		return now, true
	}
	if p.Outside == "skip" {
		return time.Time{}, false
	}
	next := now.Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 3*24*60; i++ {
		if p.allowedAt(next, loc) {
			return next, true
		}
		next = next.Add(time.Minute)
	}
	return time.Time{}, false
}
