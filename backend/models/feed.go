package models

import (
	"database/sql"
	"time"
)

type FeedPost struct {
	ID           int
	UserID       int
	Username     string
	DisplayName  string
	Images       []int
	Content      string
	Removed      string
	Edited       string
	EditDate     sql.NullTime
	CreationDate time.Time
	Reactions    int
	HasReacted   bool
}

type FeedCursor struct {
	ID      int
	Created string
}

type FeedComment struct {
	ID           int            `json:"id"`
	FeedID       int            `json:"feed_id"`
	UserID       int            `json:"user_id"`
	ParentID     sql.NullInt64  `json:"parent_id"`
	FeedType     string         `json:"feed_type"`
	Username     string         `json:"username"`
	DisplayName  string         `json:"display_name"`
	Comment      string         `json:"comment"`
	Removed      string         `json:"removed"`
	Edited       string         `json:"edited"`
	CreationDate time.Time      `json:"creation_date"`
	TimeAgo      string         `json:"time_ago"`
	FullDate     string         `json:"full_date"`
	Reactions    int            `json:"reactions"`
	HasReacted   bool           `json:"has_reacted"`
	Tag          *ClanTag       `json:"tag,omitempty"`
	Replies      []*FeedComment `json:"replies,omitempty"`
}

type PendingFeedImage struct {
	ID       int
	FeedID   int
	FeedType string
	Author   string
	AuthorID int
	Body     string
}
