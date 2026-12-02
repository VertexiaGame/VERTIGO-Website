package service

import (
	"testing"
	"time"

	"vertexia-frontend/backend/repository"
)

func newTestAvatarService() *AvatarService {
	return NewAvatarService(repository.NewAvatarRepository(nil), nil)
}

func TestAvatarRenderCacheStoresCopiesAndInvalidates(t *testing.T) {
	s := newTestAvatarService()
	first, _, err := s.GetAvatarForRender(7)
	if err != nil {
		t.Fatal(err)
	}
	first.Hat1 = 99

	second, _, err := s.GetAvatarForRender(7)
	if err != nil {
		t.Fatal(err)
	}
	if second.Hat1 == 99 {
		t.Fatal("cached avatar shares state with an earlier caller")
	}
	if len(s.renders) != 1 {
		t.Fatalf("cached entries = %d, want 1", len(s.renders))
	}

	s.InvalidateRenderCache(7)
	if len(s.renders) != 0 {
		t.Fatalf("cached entries after invalidation = %d, want 0", len(s.renders))
	}
}

func TestAvatarRenderCacheRefreshesExpiredEntries(t *testing.T) {
	s := newTestAvatarService()
	if _, _, err := s.GetAvatarForRender(7); err != nil {
		t.Fatal(err)
	}
	entry := s.renders[7]
	entry.expires = time.Now().Add(-time.Second)
	s.renders[7] = entry

	if _, _, err := s.GetAvatarForRender(7); err != nil {
		t.Fatal(err)
	}
	if !s.renders[7].expires.After(time.Now()) {
		t.Fatal("expired entry was not refreshed")
	}
}
