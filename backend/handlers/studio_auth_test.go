package handlers

import "testing"

func TestStudioRedirectRequiresCanonicalLoopbackCallback(t *testing.T) {
	if !isValidStudioRedirectURI("http://127.0.0.1:49152/studio/callback") {
		t.Fatal("Studio loopback redirect rejected")
	}
	for _, redirect := range []string{
		"",
		"vertexia-studio://auth",
		"https://example.test/studio/callback",
		"http://localhost:49152/studio/callback",
		"http://127.0.0.1:0/studio/callback",
		"http://127.0.0.1:49152/other",
		"http://127.0.0.1:49152/studio/callback?other=1",
		"http://127.0.0.1:49152/studio/callback#fragment",
		"http://user@127.0.0.1:49152/studio/callback",
	} {
		if isValidStudioRedirectURI(redirect) {
			t.Errorf("unexpected redirect accepted: %s", redirect)
		}
	}
}
