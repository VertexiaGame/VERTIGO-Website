package notifications

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"vertexia-frontend/backend/models"
)

// made this struct for sending attachments to mods instead of linking media from the website users can delete in fear of moderation
type Attachment struct {
	Name string
	Data []byte
}

const (
	maxEvidenceFile  = 8 << 20
	maxEvidenceBatch = 22 << 20  // leave room for json below the discord 25mb request limit
	maxEvidenceFiles = 6         // 1 game icon + up to 5 thumbnails
	evidenceChunk    = 512 << 10 // keep individual sql packets small
)

// takes validated image bytes
func NewImage(label string, data []byte) Attachment {
	if len(data) == 0 || len(data) > maxEvidenceFile {
		return Attachment{}
	}
	ext := ""
	switch http.DetectContentType(data) {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	default:
		return Attachment{}
	}
	label = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, label)
	if label == "" {
		label = "image"
	}
	if len(label) > 60 {
		label = label[:60]
	}
	return Attachment{Name: "SPOILER_" + label + ext, Data: bytes.Clone(data)}
}

// copies the original upload after the website has accepted it
func UploadImage(label string, header *multipart.FileHeader) Attachment {
	if header == nil || header.Size <= 0 || header.Size > maxEvidenceFile {
		return Attachment{}
	}
	file, err := header.Open()
	if err != nil {
		return Attachment{}
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxEvidenceFile+1))
	if err != nil {
		return Attachment{}
	}
	return NewImage(label, data)
}

// captures newly uploaded (not previously saved) images
func NewCommunityImages(images []models.ForumImageUpload) []Attachment {
	var out []Attachment
	for i, image := range images {
		if image.SavedID == 0 {
			out = append(out, NewImage(fmt.Sprintf("image-%d", i+1), image.Content))
		}
	}
	return out
}

func (d Definition) supportsEvidence() bool {
	switch d.Key {
	case "report_pending", "banner_pending", "clan_media_pending", "game_media_pending", "forum_image_pending", "feed_image_pending":
		return d.MinimumPower > 0
	}
	return false
}

// batches keep the bytes and fit in separate discord messages, the same saved batch is shared between staff recipients
func evidenceBatches(files []Attachment) [][]Attachment {
	var batches [][]Attachment
	var current []Attachment
	size, count := 0, 0
	for _, file := range files {
		if len(file.Data) == 0 || len(file.Data) > maxEvidenceFile || !strings.HasPrefix(file.Name, "SPOILER_") {
			continue
		}
		if count >= maxEvidenceFiles {
			break
		}
		if size+len(file.Data) > maxEvidenceBatch {
			batches = append(batches, current)
			current, size = nil, 0
		}
		current = append(current, file)
		size += len(file.Data)
		count++
	}
	if len(current) > 0 {
		batches = append(batches, current)
	}
	return batches
}
