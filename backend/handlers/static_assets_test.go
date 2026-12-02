package handlers

import "testing"

func TestIsPlainStaticAsset(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/static/css/gen.css", true},
		{"/static/js/elements/search.js", true},
		{"/static/branding/favicon.ico", true},
		{"/static/useful/pages/land/g21art.webp", true},
		{"/static/renders/avatars/headshots/1", false},
		{"/static/uploads/banners/1.png", false},
		{"/static/uploads/shop/hats/1.png", false},
		{"/assets/uploads/shop/hats/1.png", false},
		{"/static/css/../uploads/banners/1.png", false},
		{"/static/css/%2e%2e/uploads/banners/1.png", false},
		{`/static/css/..\uploads\banners\1.png`, false},
		{"/api/v1/avatar/headshot/1", false},
		{"/", false},
	}
	for _, tc := range cases {
		if got := IsPlainStaticAsset(tc.path); got != tc.want {
			t.Errorf("IsPlainStaticAsset(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
