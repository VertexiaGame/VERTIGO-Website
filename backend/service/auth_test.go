package service

import (
	"strings"
	"testing"

	"vertexia-frontend/backend/models"
)

func TestUsernameValidation(t *testing.T) {
	for _, username := range []string{"aB0", strings.Repeat("Z", 25), "123"} {
		if err := models.ValidateUsername(username); err != nil {
			t.Errorf("valid username %q: %v", username, err)
		}
	}

	auth := NewAuthService(nil)
	users := NewUserService(nil, nil)
	for _, username := range []string{"", "ab", strings.Repeat("a", 26), "a_b", "a-b", "a b", " abc", "abc ", "abc\n", "ábc", "Ａbc"} {
		want := models.ValidateUsername(username)
		if want == nil {
			t.Errorf("invalid username %q passed validation", username)
			continue
		}
		if _, err := auth.RegisterUser(username, "", "test@example.com", "password", "password", ""); err == nil || err.Error() != want.Error() {
			t.Errorf("registration with %q: got %v, want %v", username, err, want)
		}
		if err := users.ChangeUsername(1, "current", username); err == nil || err.Error() != want.Error() {
			t.Errorf("username change to %q: got %v, want %v", username, err, want)
		}
	}
}

func TestHashRegistrationIP(t *testing.T) {
	const salt = "test-salt"
	const ip = "203.0.113.7"
	hash := hashRegistrationIP(ip, salt)

	if len(hash) != 64 {
		t.Fatalf("expected a 64-character hash, got %d", len(hash))
	}
	if strings.Contains(hash, ip) {
		t.Fatal("hash must not contain the raw IP")
	}
	if got := hashRegistrationIP(ip, salt); got != hash {
		t.Fatal("hash must be deterministic for the same IP and salt")
	}
	if got := hashRegistrationIP(ip, "other-salt"); got == hash {
		t.Fatal("hash must depend on the salt")
	}
	if got := hashRegistrationIP("::ffff:"+ip, salt); got != hash {
		t.Fatal("IPv4-mapped IPv6 addresses must normalize to the same hash")
	}
	if got := hashRegistrationIP("  "+ip+"  ", salt); got != hash {
		t.Fatal("surrounding whitespace must be ignored")
	}
}

func TestRegistrationEmail(t *testing.T) {
	for _, test := range []struct {
		raw   string
		email string
		gmail string
	}{
		{" First.Last+test@GOOGLEMAIL.COM ", "First.Last+test@googlemail.com", "firstlast"},
		{"firstlast@gmail.com", "firstlast@gmail.com", "firstlast"},
		{"First.Last+test@example.com", "First.Last+test@example.com", ""},
		{"user@bücher.de", "user@xn--bcher-kva.de", ""},
	} {
		email, gmail, err := registrationEmail(test.raw)
		if err != nil || email != test.email || gmail != test.gmail {
			t.Errorf("registrationEmail(%q) = %q, %q, %v", test.raw, email, gmail, err)
		}
	}

	for _, raw := range []string{"User <user@example.com>", "a..b@example.com", "user@localhost", "user@sub.mailinator.com", "user@yopmail.com"} {
		if _, _, err := registrationEmail(raw); err == nil {
			t.Errorf("registrationEmail(%q) accepted invalid or disposable address", raw)
		}
	}
}
