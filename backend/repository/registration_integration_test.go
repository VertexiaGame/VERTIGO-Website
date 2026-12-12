package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"vertexia-frontend/backend/models"
)

func TestRegistrationAbuseControlsMySQL(t *testing.T) {
	dsn := os.Getenv("VERTEXIA_ACCOUNT_TEST_DSN")
	if dsn == "" {
		t.Skip("set VERTEXIA_ACCOUNT_TEST_DSN to use a disposable MySQL or MariaDB server")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("vertexia_registration_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec("DROP DATABASE " + name); err != nil {
			t.Errorf("remove test database: %v", err)
		}
	}()
	cfg.DBName = name
	cfg.MultiStatements = true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.Exec(statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	migrate := func(path string) {
		t.Helper()
		source, err := os.ReadFile("../database/migrations/" + path)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(source))
	}
	migrate("legacy/000_new_schema.sql")
	exec(`INSERT INTO users (username, displayname, mail, password, description, unikey, last_online, creation_date)
		VALUES ('legacy', 'Legacy', 'First.Last+legacy@googlemail.com', 'hash', '', 'legacy-key', NOW(), NOW())`)
	network := strings.Repeat("a", 64)
	exec("INSERT INTO registration_ips (ip_hash, user_id) SELECT ?, id FROM users WHERE username = 'legacy'", network)
	migrate("020_registration_abuse.sql")

	repo := NewUserRepository(db)
	other := NewUserRepository(db)
	ctx := context.Background()

	if err := repo.CheckRegistration(ctx, "firstlast@gmail.com", RegistrationIdentity{Gmail: "firstlast"}); !errors.Is(err, ErrRegistrationEmailUsed) {
		t.Fatalf("legacy alias: got %v, want duplicate email", err)
	}
	for _, worker := range []*UserRepository{repo, other} {
		accepted, err := worker.ConsumeRegistrationProof(ctx, "test-signature", time.Now().Add(time.Minute).Unix())
		if err != nil || accepted != (worker == repo) {
			t.Fatalf("consume proof: accepted %t, error %v", accepted, err)
		}
	}

	var limit *RegistrationLimitError
	for i := range 12 {
		worker := []*UserRepository{repo, other}[i%2]
		if err := worker.RecordRegistrationAttempt(ctx, network); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if err := other.RecordRegistrationAttempt(ctx, network); !errors.As(err, &limit) || limit.RetryAfter < 1 || limit.RetryAfter > 600 {
		t.Fatalf("short attempt limit: %v", err)
	}
	exec("UPDATE registration_throttles SET expires_at = UNIX_TIMESTAMP() - 1 WHERE scope = ?", "attempt-short:"+network)
	exec("UPDATE registration_throttles SET attempts = 30 WHERE scope = ?", "attempt-day:"+network)
	if err := repo.RecordRegistrationAttempt(ctx, network); !errors.As(err, &limit) || limit.RetryAfter <= 600 || limit.RetryAfter > 86400 {
		t.Fatalf("daily attempt limit: %v", err)
	}
	exec("UPDATE registration_throttles SET expires_at = UNIX_TIMESTAMP() - 1 WHERE scope = ?", "attempt-day:"+network)
	if err := other.RecordRegistrationAttempt(ctx, network); err != nil {
		t.Fatalf("expired attempt limits: %v", err)
	}

	create := func(r *UserRepository, id int, email string, identity RegistrationIdentity) error {
		name := "testuser" + strconv.Itoa(id)
		user := &models.User{Username: name, DisplayName: name, Mail: email, Unikey: name, LastOnline: time.Now(), CreationDate: time.Now()}
		return r.CreateUser(ctx, user, "ffffff", "ffffff", identity)
	}

	results := make(chan error, 6)
	for i := range cap(results) {
		go func() {
			email := fmt.Sprintf("user%d@example.com", i)
			results <- create([]*UserRepository{repo, other}[i%2], i, email, RegistrationIdentity{IPHash: network, NetworkHash: network})
		}()
	}
	successes := 0
	for range cap(results) {
		err := <-results
		if err == nil {
			successes++
		} else if !errors.As(err, &limit) || limit.RetryAfter < 1 || limit.RetryAfter > 86400 {
			t.Fatalf("concurrent network registration: %v", err)
		}
	}
	if successes != 2 {
		t.Fatalf("successful registrations = %d, want 2 alongside the legacy registration", successes)
	}
	exec("UPDATE registration_ips SET created_at = NOW() - INTERVAL 25 HOUR")
	if err := create(other, 7, "later@example.com", RegistrationIdentity{IPHash: network, NetworkHash: network}); err != nil {
		t.Fatalf("expired network limit: %v", err)
	}

	for i, email := range []string{"con.current@gmail.com", "concurrent+other@googlemail.com"} {
		go func() {
			ip := strings.Repeat(strconv.Itoa(i+1), 64)
			results <- create([]*UserRepository{repo, other}[i], i+8, email, RegistrationIdentity{
				IPHash: ip, NetworkHash: ip, Gmail: "concurrent", MailboxHash: strings.Repeat("b", 64),
			})
		}()
	}
	first, second := <-results, <-results
	if !(first == nil && errors.Is(second, ErrRegistrationEmailUsed)) && !(second == nil && errors.Is(first, ErrRegistrationEmailUsed)) {
		t.Fatalf("concurrent mailbox registration: got %v and %v, want one duplicate", first, second)
	}
}
