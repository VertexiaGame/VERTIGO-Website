package repository

import (
	"encoding/json"
	"html"
	"html/template"
	"strings"
	"testing"
)

func TestStoredTextRendersWithSingleEscape(t *testing.T) {
	const original = `Sam's "outfit" & <b> &#34; &copy; é`
	var decoded escapedText
	if err := decoded.Scan([]byte(html.EscapeString(original))); err != nil {
		t.Fatal(err)
	}
	if string(decoded) != original {
		t.Fatalf("decoded text = %q, want %q", decoded, original)
	}

	page := template.Must(template.New("profile").Parse(`<p>{{.}}</p>`))
	var output strings.Builder
	if err := page.Execute(&output, string(decoded)); err != nil {
		t.Fatal(err)
	}
	if want := "<p>" + html.EscapeString(original) + "</p>"; output.String() != want {
		t.Fatalf("rendered text = %q, want %q", output.String(), want)
	}
}

func TestStoredSocialLinkDecodesQuerySeparators(t *testing.T) {
	const original = "https://example.com/?a=1&b=2&label=&#39;"
	encoded, err := json.Marshal(map[string]string{"github": html.EscapeString(original)})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]string
	if err := json.Unmarshal([]byte(decodeStoredSocials(string(encoded))), &decoded); err != nil {
		t.Fatal(err)
	}
	if got := decoded["github"]; got != original {
		t.Fatalf("decoded link = %q, want %q", got, original)
	}
}
