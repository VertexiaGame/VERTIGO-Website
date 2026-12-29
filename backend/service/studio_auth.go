package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/repository"
)

type studioCodeEntry struct {
	userID    int
	challenge [sha256.Size]byte
	expiresAt time.Time
}

type pendingStudioAuth struct {
	redirectURI string
	challenge   [sha256.Size]byte
	expiresAt   time.Time
}

type StudioAuthService struct {
	mu       sync.Mutex
	codes    map[string]studioCodeEntry
	pending  map[string]pendingStudioAuth
	userRepo *repository.UserRepository
}

const (
	studioAuthTTL          = 5 * time.Minute
	studioMaxPendingStates = 10000
	studioMaxCodes         = 10000
)

var (
	ErrInvalidStudioAuthorization = errors.New("invalid or expired Studio authorization")
	ErrInvalidStudioChallenge     = errors.New("invalid Studio code challenge")
	ErrInvalidStudioCode          = errors.New("invalid or expired Studio code")
)

func NewStudioAuthService(userRepo *repository.UserRepository) *StudioAuthService {
	s := &StudioAuthService{
		codes:    make(map[string]studioCodeEntry),
		pending:  make(map[string]pendingStudioAuth),
		userRepo: userRepo,
	}
	go s.cleanupLoop()
	return s
}

func (s *StudioAuthService) cleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		s.mu.Lock()
		s.prunePendingLocked(now)
		s.pruneCodesLocked(now)
		s.mu.Unlock()
	}
}

func studioRandomToken() (string, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(token[:]), nil
}

func (s *StudioAuthService) StartAuthorization(redirectURI, challenge string) (string, error) {
	if len(challenge) != base64.RawURLEncoding.EncodedLen(sha256.Size) {
		return "", ErrInvalidStudioChallenge
	}
	digest, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if err != nil || len(digest) != sha256.Size {
		return "", ErrInvalidStudioChallenge
	}
	state, err := studioRandomToken()
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.pending) >= studioMaxPendingStates {
		s.prunePendingLocked(now)
		if len(s.pending) >= studioMaxPendingStates {
			return "", errors.New("too many pending Studio authorizations")
		}
	}
	s.pending[state] = pendingStudioAuth{
		redirectURI: redirectURI,
		challenge:   [sha256.Size]byte(digest),
		expiresAt:   now.Add(studioAuthTTL),
	}
	return state, nil
}

func (s *StudioAuthService) PendingRedirect(state string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.pending[state]
	if !ok || !time.Now().Before(entry.expiresAt) {
		return "", false
	}
	return entry.redirectURI, true
}

func (s *StudioAuthService) FinishAuthorization(state string, userID int, allow bool) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	entry, ok := s.pending[state]
	if !ok || !now.Before(entry.expiresAt) {
		return "", "", ErrInvalidStudioAuthorization
	}
	if !allow {
		delete(s.pending, state)
		return entry.redirectURI, "", nil
	}
	if len(s.codes) >= studioMaxCodes {
		s.pruneCodesLocked(now)
		if len(s.codes) >= studioMaxCodes {
			return "", "", errors.New("too many pending Studio codes")
		}
	}
	code, err := studioRandomToken()
	if err != nil {
		return "", "", err
	}
	s.codes[code] = studioCodeEntry{
		userID:    userID,
		challenge: entry.challenge,
		expiresAt: now.Add(studioAuthTTL),
	}
	delete(s.pending, state)
	return entry.redirectURI, code, nil
}

func (s *StudioAuthService) prunePendingLocked(now time.Time) {
	for state, entry := range s.pending {
		if !now.Before(entry.expiresAt) {
			delete(s.pending, state)
		}
	}
}

func (s *StudioAuthService) pruneCodesLocked(now time.Time) {
	for code, entry := range s.codes {
		if !now.Before(entry.expiresAt) {
			delete(s.codes, code)
		}
	}
}

func (s *StudioAuthService) takeCode(code, verifier string) (int, error) {
	if len(verifier) < 43 || len(verifier) > 128 ||
		strings.IndexFunc(verifier, func(c rune) bool {
			return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
				c >= '0' && c <= '9' || strings.ContainsRune("-._~", c))
		}) >= 0 {
		return 0, ErrInvalidStudioCode
	}
	digest := sha256.Sum256([]byte(verifier))
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.codes[code]
	if !ok || !time.Now().Before(entry.expiresAt) || subtle.ConstantTimeCompare(digest[:], entry.challenge[:]) != 1 {
		return 0, ErrInvalidStudioCode
	}
	delete(s.codes, code)
	return entry.userID, nil
}

func (s *StudioAuthService) ConsumeCode(code, verifier string) (*models.User, error) {
	userID, err := s.takeCode(code, verifier)
	if err != nil {
		return nil, err
	}
	if s.userRepo == nil {
		return nil, errors.New("user repository not initialized")
	}
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, err
	}
	if user == nil || !AccountAccessAllowed(user.ID) {
		return nil, ErrInvalidStudioCode
	}
	return user, nil
}
