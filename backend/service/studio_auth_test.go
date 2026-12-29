package service

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	studioTestVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	studioTestChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	studioTestRedirect  = "http://127.0.0.1:49152/studio/callback"
)

func TestStudioAuthorizationIsSingleUseAndRequiresVerifier(t *testing.T) {
	s := NewStudioAuthService(nil)
	state, err := s.StartAuthorization(studioTestRedirect, studioTestChallenge)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.FinishAuthorization(strings.Repeat("a", 64), 7, true); !errors.Is(err, ErrInvalidStudioAuthorization) {
		t.Fatalf("unregistered state: got %v", err)
	}
	redirect, code, err := s.FinishAuthorization(state, 7, true)
	if err != nil || redirect != studioTestRedirect || code == "" {
		t.Fatalf("expected authorization for the registered redirect: %s, %v", redirect, err)
	}
	if _, _, err := s.FinishAuthorization(state, 9, true); !errors.Is(err, ErrInvalidStudioAuthorization) {
		t.Fatalf("replayed state: got %v", err)
	}
	for _, verifier := range []string{"", state, studioTestChallenge, strings.Repeat("a", 43)} {
		if _, err := s.takeCode(code, verifier); !errors.Is(err, ErrInvalidStudioCode) {
			t.Fatalf("invalid verifier: got %v", err)
		}
	}
	if userID, err := s.takeCode(code, studioTestVerifier); err != nil || userID != 7 {
		t.Fatalf("valid verifier: got user %d, %v", userID, err)
	}
	if _, err := s.takeCode(code, studioTestVerifier); !errors.Is(err, ErrInvalidStudioCode) {
		t.Fatalf("replayed code: got %v", err)
	}
}

func TestStudioAuthorizationRejectsExpiredStateAndCode(t *testing.T) {
	s := NewStudioAuthService(nil)
	state, err := s.StartAuthorization(studioTestRedirect, studioTestChallenge)
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	pending := s.pending[state]
	pending.expiresAt = time.Now().Add(-time.Second)
	s.pending[state] = pending
	s.mu.Unlock()
	if _, ok := s.PendingRedirect(state); ok {
		t.Fatal("expired state is still pending")
	}
	if _, _, err := s.FinishAuthorization(state, 7, true); !errors.Is(err, ErrInvalidStudioAuthorization) {
		t.Fatalf("expired state: got %v", err)
	}

	state, err = s.StartAuthorization(studioTestRedirect, studioTestChallenge)
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := s.FinishAuthorization(state, 7, true)
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	entry := s.codes[code]
	entry.expiresAt = time.Now().Add(-time.Second)
	s.codes[code] = entry
	s.mu.Unlock()
	if _, err := s.takeCode(code, studioTestVerifier); !errors.Is(err, ErrInvalidStudioCode) {
		t.Fatalf("expired code: got %v", err)
	}
}
