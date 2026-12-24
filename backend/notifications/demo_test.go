package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDemoCoversCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, event := range demoEvents() {
		if _, ok := definition(event.kind); !ok {
			t.Errorf("unknown fixture kind: %s", event.kind)
		}
		seen[event.kind] = true
	}
	for _, d := range catalog {
		if !seen[d.Key] {
			t.Errorf("add a demo fixture for %s", d.Key)
		}
	}
}

func TestDemoDryRunPrivacy(t *testing.T) {
	const eventName = "direct_message"
	var preview string
	for _, event := range demoEvents() {
		if event.name == eventName {
			preview = event.details.Preview
			break
		}
	}
	if preview == "" {
		t.Fatal("direct message demo needs preview text")
	}

	for _, hide := range []bool{false, true} {
		var out bytes.Buffer
		err := RunDemo(context.Background(), "", DemoOptions{
			SiteURL: "https://vertexia.xyz", Only: eventName, DryRun: true, WithoutContent: hide,
		}, &out)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Content string
			Embeds  []struct {
				Description string
			}
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(payload.Content, "TEST 1/1") || len(payload.Embeds) != 1 {
			t.Fatalf("wrong demo label or embed count: %s", out.String())
		}
		if strings.Contains(payload.Embeds[0].Description, escapeDiscord(preview)) == hide {
			t.Fatalf("unexpected demo description with WithoutContent=%t: %q", hide, payload.Embeds[0].Description)
		}
	}
}

func TestDemoSendsAllToOneDM(t *testing.T) {
	var opened, messages, retries, mediaMessages int
	seen := map[string]bool{}
	retryNonce := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		var reader io.Reader = r.Body
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			mediaMessages++
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			reader = strings.NewReader(r.FormValue("payload_json"))
			for _, files := range r.MultipartForm.File {
				for _, file := range files {
					if !strings.HasPrefix(file.Filename, "SPOILER_") {
						t.Error("missing spoiler filename")
					}
					f, err := file.Open()
					if err != nil {
						t.Error(err)
						continue
					}
					data, err := io.ReadAll(f)
					f.Close()
					if err != nil || http.DetectContentType(data) != "image/png" {
						t.Error("invalid evidence bytes")
					}
				}
			}
		}
		if err := json.NewDecoder(reader).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Authorization") != "Bot demo-token" {
			t.Error("missing bot auth")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/users/@me/channels":
			opened++
			if body["recipient_id"] != "123" {
				t.Error("incorrect recipient")
			}
			io.WriteString(w, `{"id":"456"}`)
		case "/channels/456/messages":
			nonce, _ := body["nonce"].(string)
			if retries == 0 {
				retries++
				retryNonce = nonce
				w.WriteHeader(429)
				io.WriteString(w, `{"retry_after":0.001}`)
				return
			}
			if messages == 0 && retryNonce != nonce {
				t.Error("retry changed nonce")
			}
			if len(nonce) > 25 || seen[nonce] || body["enforce_nonce"] != true {
				t.Error("incorrect nonce")
			}
			seen[nonce] = true
			messages++
			if body["embeds"] == nil || !strings.Contains(body["content"].(string), "fictional data") {
				t.Error("incorrect demo payload")
			}
			io.WriteString(w, `{}`)
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client := newDiscordClient("demo-token")
	client.api, client.http = server.URL, server.Client()
	err := runDemo(context.Background(), client, DemoOptions{Recipient: "123", SiteURL: "https://vertexia.xyz"}, io.Discard, 0)
	if err != nil || opened != 1 || messages != len(demoEvents()) || retries != 1 || mediaMessages != 6 {
		t.Fatalf("err=%v opened=%d sent=%d retries=%d media=%d", err, opened, messages, retries, mediaMessages)
	}
}
