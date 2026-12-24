package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/url"
	"strings"
	"time"
)

type Service struct {
	db             *sql.DB
	bot            *discordClient
	siteURL        string
	accountAllowed func(int) bool
}

func New(db *sql.DB, token, siteURL string, accountAllowed func(int) bool) *Service {
	if db == nil {
		return nil
	}
	s := &Service{db: db, siteURL: siteURL, accountAllowed: accountAllowed}
	if token != "" {
		s.bot = newDiscordClient(token)
	}
	return s
}
func (s *Service) Enabled() bool { return s != nil && s.bot != nil }

func (s *Service) Preferences(ctx context.Context, userID int, discordID string) (map[string]Preference, error) {
	result := make(map[string]Preference)
	if s == nil {
		return result, errors.New("notifications unavailable")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT kind, mode, timezone, start_minute, end_minute, outside_hours, include_preview
        FROM discord_notification_preferences WHERE user_id = ? AND discord_id = ?`, userID, discordID)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Preference
		if err := rows.Scan(&p.Kind, &p.Mode, &p.Timezone, &p.Start, &p.End, &p.Outside, &p.IncludePreview); err != nil {
			return nil, err
		}
		result[p.Kind] = p
	}
	return result, rows.Err()
}

// checks the current linked account and power at the same time
// an absent preference means unsubscribed and removing it cascades to its queued dms
func (s *Service) Save(ctx context.Context, userID int, expectedDiscordID string, prefs []Preference) error {
	if s == nil {
		return errors.New("notifications unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var socials string
	var power int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(socials,''), power FROM users WHERE id=? FOR UPDATE`, userID).Scan(&socials, &power); err != nil {
		return err
	}
	id := DiscordID(socials)
	if id == "" || id != expectedDiscordID {
		return errors.New("Discord link changed; reload settings")
	}
	seen := make(map[string]bool)
	for _, p := range prefs {
		d, ok := definition(p.Kind)
		if !ok || !d.Available(power) || seen[p.Kind] {
			return errors.New("invalid or unauthorized notification")
		}
		if err := p.Validate(); err != nil {
			return err
		}
		seen[p.Kind] = true
		p.IncludePreview = p.IncludePreview && d.SupportsPreview()
		_, err = tx.ExecContext(ctx, `INSERT INTO discord_notification_preferences
            (user_id,kind,discord_id,mode,timezone,start_minute,end_minute,outside_hours,include_preview)
            VALUES (?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE discord_id=VALUES(discord_id),
            mode=VALUES(mode), timezone=VALUES(timezone),start_minute=VALUES(start_minute),
            end_minute=VALUES(end_minute),outside_hours=VALUES(outside_hours),include_preview=VALUES(include_preview)`, userID, p.Kind, id, p.Mode, p.Timezone, p.Start, p.End, p.Outside, p.IncludePreview)
		if err != nil {
			return err
		}
	}
	deleteQuery := `DELETE FROM discord_notification_preferences WHERE user_id=?`
	deleteArgs := []any{userID}
	if len(prefs) > 0 {
		marks := make([]string, 0, len(prefs))
		for _, p := range prefs {
			marks = append(marks, "?")
			deleteArgs = append(deleteArgs, p.Kind)
		}
		deleteQuery += " AND kind NOT IN (" + strings.Join(marks, ",") + ")"
	}
	if _, err = tx.ExecContext(ctx, deleteQuery, deleteArgs...); err != nil {
		return err
	}
	// do not retain previously queued stuff after consent is withdrawn
	if _, err = tx.ExecContext(ctx, `UPDATE discord_notification_outbox o JOIN discord_notification_preferences p
        ON p.user_id=o.user_id AND p.kind=o.kind SET o.preview_text=NULL
        WHERE o.user_id=? AND p.include_preview=FALSE`, userID); err != nil {
		return err
	}
	// reevaluate delayed messages under the new schedule
	if _, err = tx.ExecContext(ctx, `UPDATE discord_notification_outbox SET next_attempt=? WHERE user_id=? AND next_attempt>? AND attempts=0`, time.Now().Unix(), userID, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Notify(kind string, actorID int, path string, recipients ...int) {
	s.NotifyDetailed(kind, actorID, path, Details{}, recipients...)
}

// this preserves event context even when delivery is deferred
func (s *Service) NotifyDetailed(kind string, actorID int, path string, details Details, recipients ...int) {
	d, ok := definition(kind)
	if !s.Enabled() || !ok || d.MinimumPower > 0 || len(recipients) == 0 {
		return
	}
	s.enqueue(d, actorID, path, details, recipients)
}

// notify only to staff who opted into this specific kind of notifs
func (s *Service) NotifyModerators(kind string, actorID int, detail ...Details) {
	d, ok := definition(kind)
	if !s.Enabled() || !ok || d.MinimumPower <= 0 {
		return
	}
	var details Details
	if len(detail) > 0 {
		details = detail[0]
	}
	s.enqueue(d, actorID, d.DefaultPath, details, nil)
}

func safePath(path, fallback string) string {
	u, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") ||
		strings.Contains(path, "\\") || u.Host != "" || u.IsAbs() || len(path) > 400 {
		return fallback
	}
	return strings.Clone(path)
}

func (s *Service) enqueue(d Definition, actorID int, path string, details Details, recipients []int) {
	details = details.bounded(d)
	batches := evidenceBatches(details.Images)
	captured := 0
	for _, batch := range batches {
		captured += len(batch)
	}
	if captured < len(details.Images) {
		details.EvidencePart = "Some evidence unavailable"
	}

	if len(batches) == 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := s.insertJobs(ctx, s.db, d, actorID, path, details, recipients, nil); err != nil {
			log.Printf("Discord notification enqueue (%s): %v", d.Key, err)
		}
		return
	}

	// capture evidence once per event/batch
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.enqueueEvidence(ctx, d, actorID, path, details, recipients, batches); err != nil {
		log.Printf("Discord notification evidence enqueue (%s): %v", d.Key, err)
		// still alert staff if snapshot storage failed
		details.Images = nil
		details.EvidencePart = "Evidence capture failed"
		fallbackCtx, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		if _, err := s.insertJobs(fallbackCtx, s.db, d, actorID, path, details, recipients, nil); err != nil {
			log.Printf("Discord notification fallback enqueue (%s): %v", d.Key, err)
		}
	}
}

type jobInserter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *Service) insertJobs(ctx context.Context, db jobInserter, d Definition, actorID int, path string, details Details, recipients []int, evidenceID any) (int64, error) {
	data, err := json.Marshal(details)
	if err != nil {
		return 0, err
	}
	if !d.SupportsPreview() {
		details.Preview = ""
	}
	now := time.Now().Unix()
	query := `INSERT INTO discord_notification_outbox (user_id,kind,discord_id,path,created_at,next_attempt,actor_id,details_json,preview_text,evidence_id)
        SELECT p.user_id,p.kind,p.discord_id,?,?,?,?,?,CASE WHEN p.include_preview=TRUE THEN NULLIF(?,'') ELSE NULL END,? FROM discord_notification_preferences p
        JOIN users u ON u.id=p.user_id WHERE p.kind=? AND p.user_id<>?`
	args := []any{safePath(path, d.DefaultPath), now, now, actorID, string(data), details.Preview, evidenceID, d.Key, actorID}
	if d.MinimumPower > 0 {
		query += " AND u.power>=?"
		args = append(args, d.MinimumPower)
	} else {
		seen := map[int]bool{}
		var marks []string
		for _, id := range recipients {
			if id <= 0 || id == actorID || seen[id] {
				continue
			}
			seen[id] = true
			marks = append(marks, "?")
			args = append(args, id)
		}
		if len(marks) == 0 {
			return 0, nil
		}
		query += " AND p.user_id IN (" + strings.Join(marks, ",") + ")"
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Service) enqueueEvidence(ctx context.Context, d Definition, actorID int, path string, details Details, recipients []int, batches [][]Attachment) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, batch := range batches {
		result, err := tx.ExecContext(ctx, "INSERT INTO discord_notification_evidence (created_at) VALUES (?)", time.Now().Unix())
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		part := details
		if len(batches) > 1 {
			part.EvidencePart = fmt.Sprintf("Evidence %d/%d", i+1, len(batches))
			if details.EvidencePart != "" {
				part.EvidencePart += " • " + details.EvidencePart
			}
		}
		count, err := s.insertJobs(ctx, tx, d, actorID, path, part, recipients, id)
		if err != nil {
			return err
		}
		if count == 0 {
			if _, err := tx.ExecContext(ctx, "DELETE FROM discord_notification_evidence WHERE id=?", id); err != nil {
				return err
			}
			continue
		}
		for fileIndex, file := range batch {
			for start, chunkIndex := 0, 0; start < len(file.Data); start, chunkIndex = start+evidenceChunk, chunkIndex+1 {
				end := min(start+evidenceChunk, len(file.Data))
				if _, err := tx.ExecContext(ctx, `INSERT INTO discord_notification_evidence_chunks
				  (evidence_id,file_index,chunk_index,filename,content) VALUES (?,?,?,?,?)`,
					id, fileIndex, chunkIndex, file.Name, file.Data[start:end]); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}

func (s *Service) loadEvidence(ctx context.Context, id uint64) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT file_index,filename,content FROM discord_notification_evidence_chunks
		WHERE evidence_id=? ORDER BY file_index,chunk_index`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []Attachment
	total := 0
	for rows.Next() {
		var index int
		var name string
		var data []byte
		if err := rows.Scan(&index, &name, &data); err != nil {
			return nil, err
		}
		if index < 0 || index >= maxEvidenceFiles || index > len(files) || len(data) > evidenceChunk ||
			!strings.HasPrefix(name, "SPOILER_") {
			return nil, errors.New("invalid evidence snapshot")
		}
		if index == len(files) {
			files = append(files, Attachment{Name: name})
		}
		total += len(data)
		if total > maxEvidenceBatch || len(files[index].Data)+len(data) > maxEvidenceFile || files[index].Name != name {
			return nil, errors.New("evidence snapshot exceeded limits")
		}
		files[index].Data = append(files[index].Data, data...)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("missing evidence snapshot")
	}
	return files, nil
}

func (s *Service) cleanupEvidence(ctx context.Context) error {
	// old stuff may be left by cascades on unlink/unsubscribe/account deletion
	_, err := s.db.ExecContext(ctx, `DELETE e FROM discord_notification_evidence e
		LEFT JOIN discord_notification_outbox o ON o.evidence_id=e.id
		WHERE o.id IS NULL AND e.created_at<?`, time.Now().Add(-time.Hour).Unix())
	return err
}

type job struct {
	ID                    uint64
	EvidenceID            uint64
	UserID                int
	Kind, DiscordID, Path string
	Created               int64
	Attempts              int
	ActorID               int
	DetailsJSON, Preview  string
}

// briefly leases a row, a crashed worker's lease expires in two minutes
func (s *Service) claim(ctx context.Context) (*job, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var j job
	now := time.Now().Unix()
	err = tx.QueryRowContext(ctx, `SELECT id,user_id,kind,discord_id,path,created_at,attempts,COALESCE(actor_id,0),COALESCE(details_json,''),COALESCE(preview_text,''),COALESCE(evidence_id,0)
        FROM discord_notification_outbox WHERE next_attempt<=? AND lease_until<=? ORDER BY next_attempt,id LIMIT 1 FOR UPDATE`, now, now).
		Scan(&j.ID, &j.UserID, &j.Kind, &j.DiscordID, &j.Path, &j.Created, &j.Attempts, &j.ActorID, &j.DetailsJSON, &j.Preview, &j.EvidenceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE discord_notification_outbox SET lease_until=? WHERE id=?`, now+120, j.ID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &j, nil
}
func (s *Service) remove(ctx context.Context, j *job) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM discord_notification_outbox WHERE id=?`, j.ID)
	if err == nil && j.EvidenceID != 0 {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM discord_notification_evidence WHERE id=?
			AND NOT EXISTS (SELECT 1 FROM discord_notification_outbox WHERE evidence_id=?)`, j.EvidenceID, j.EvidenceID)
	}
	return err
}
func (s *Service) reschedule(ctx context.Context, j *job, due time.Time, attempt bool) error {
	increment := 0
	if attempt {
		increment = 1
	}
	_, err := s.db.ExecContext(ctx, `UPDATE discord_notification_outbox SET next_attempt=?,lease_until=0,attempts=attempts+? WHERE id=?`, due.Unix(), increment, j.ID)
	return err
}
func (s *Service) current(ctx context.Context, j *job) (Preference, bool, error) {
	d, ok := definition(j.Kind)
	if !ok {
		return Preference{}, false, nil
	}
	var p Preference
	var socials, id string
	var power int
	p.Kind = j.Kind
	err := s.db.QueryRowContext(ctx, `SELECT p.discord_id,p.mode,p.timezone,p.start_minute,p.end_minute,p.outside_hours,p.include_preview,
        COALESCE(u.socials,''),u.power,COALESCE(o.preview_text,'') FROM discord_notification_preferences p JOIN users u ON u.id=p.user_id
        JOIN discord_notification_outbox o ON o.user_id=p.user_id AND o.kind=p.kind AND o.discord_id=p.discord_id
        WHERE p.user_id=? AND p.kind=? AND o.id=?`, j.UserID, j.Kind, j.ID).Scan(&id, &p.Mode, &p.Timezone, &p.Start, &p.End, &p.Outside, &p.IncludePreview, &socials, &power, &j.Preview)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	return p, id == j.DiscordID && id == DiscordID(socials) && d.Available(power) && (s.accountAllowed == nil || s.accountAllowed(j.UserID)), nil
}

func (s *Service) deliver(ctx context.Context, j *job) (time.Duration, error) {
	if time.Since(time.Unix(j.Created, 0)) > 7*24*time.Hour || j.Attempts >= 8 {
		return 0, s.remove(ctx, j)
	}
	p, ok, err := s.current(ctx, j)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, s.remove(ctx, j)
	}
	now := time.Now()
	due, keep := p.Due(time.Unix(j.Created, 0), now)
	if !keep {
		return 0, s.remove(ctx, j)
	}
	if due.After(now) {
		return 0, s.reschedule(ctx, j, due, false)
	}
	d, _ := definition(j.Kind)
	link := strings.TrimRight(s.siteURL, "/") + safePath(j.Path, d.DefaultPath)
	if u, e := url.Parse(link); e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || len(link) > 512 {
		return 0, s.remove(ctx, j)
	}

	var details Details
	_ = json.Unmarshal([]byte(j.DetailsJSON), &details)
	details.Preview = j.Preview
	details = details.bounded(d)
	if !p.IncludePreview || !d.SupportsPreview() {
		details.Preview = ""
	}
	if j.EvidenceID != 0 && d.supportsEvidence() {
		details.Images, err = s.loadEvidence(ctx, j.EvidenceID)
		if err != nil {
			log.Printf("Discord notification %d evidence load: %v", j.ID, err)
			return 0, s.reschedule(ctx, j, time.Now().Add(time.Minute), true)
		}
	}
	actor := actorInfo{ID: j.ActorID}
	if j.ActorID > 0 {
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(username,''),COALESCE(displayname,'') FROM users WHERE id=?`, j.ActorID).Scan(&actor.Username, &actor.DisplayName)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		actor.DisplayName = html.UnescapeString(actor.DisplayName)
	}
	changed := errors.New("notification eligibility changed")
	retry, err := s.bot.send(ctx, j.DiscordID, d, link, s.siteURL, actor, &details, j.ID, time.Unix(j.Created, 0), func() error {
		p, ok, err := s.current(ctx, j)
		if err != nil {
			return err
		}
		if !ok {
			keep = false
			return changed
		}
		if p.IncludePreview && d.SupportsPreview() {
			details.Preview = d.contentText(j.Preview)
		} else {
			details.Preview = ""
		}
		now = time.Now()
		due, keep = p.Due(time.Unix(j.Created, 0), now)
		if !keep || due.After(now) {
			return changed
		}
		return nil
	})
	if errors.Is(err, changed) {
		if !keep {
			return 0, s.remove(ctx, j)
		}
		return 0, s.reschedule(ctx, j, due, false)
	}
	if err == nil {
		return retry, s.remove(ctx, j)
	}
	if retry > 0 {
		return retry, s.reschedule(ctx, j, time.Now().Add(retry+time.Second), true)
	}
	var apiErr *discordError
	if errors.As(err, &apiErr) && apiErr.Status == 401 {
		log.Printf("Discord bot authentication failed; check DISCORD_BOT_TOKEN")
		return time.Minute, s.reschedule(ctx, j, time.Now().Add(time.Minute), true)
	}
	if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 {
		// forbidden/unknown dms and malformed requests are permanent errors
		log.Printf("Discord notification %d rejected (HTTP %d)", j.ID, apiErr.Status)
		return 0, s.remove(ctx, j)
	}
	log.Printf("Discord notification %d delivery failed: %v", j.ID, err)
	backoff := time.Duration(1<<min(j.Attempts, 6)) * 30 * time.Second
	return 0, s.reschedule(ctx, j, time.Now().Add(backoff), true)
}

func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *Service) Run(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	log.Println("Discord notification worker started")
	var nextCleanup time.Time
	for ctx.Err() == nil {
		if time.Now().After(nextCleanup) {
			cleanupCtx, stop := context.WithTimeout(ctx, 10*time.Second)
			if err := s.cleanupEvidence(cleanupCtx); err != nil {
				log.Printf("Discord evidence cleanup: %v", err)
			}
			stop()
			nextCleanup = time.Now().Add(time.Hour)
		}
		dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		j, err := s.claim(dbCtx)
		cancel()
		if err != nil {
			log.Printf("Discord notification worker: %v", err)
			if !pause(ctx, 10*time.Second) {
				return
			}
			continue
		}
		if j == nil {
			if !pause(ctx, 2*time.Second) {
				return
			}
			continue
		}
		jobCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
		wait, err := s.deliver(jobCtx, j)
		cancel()
		if err != nil {
			log.Printf("Discord notification job %d: %v", j.ID, err)
		}
		if !pause(ctx, max(250*time.Millisecond, wait)) {
			return
		}
	}
}
