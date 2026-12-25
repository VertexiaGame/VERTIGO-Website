package handlers

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/template/html/v3"
	"vertexia-frontend/backend/models"
)

func TestUsernameColorIDs(t *testing.T) {
	if ids, ok := usernameColorIDs("12,5,12"); !ok || !reflect.DeepEqual(ids, []int{12, 5}) {
		t.Fatalf("got %v, %t; want [12 5], true", ids, ok)
	}
	for _, invalid := range []string{"", "1,0", "-1", "1,abc", "1,", strings.Repeat("1,", usernameColorBatchSize) + "1"} {
		if _, ok := usernameColorIDs(invalid); ok {
			t.Errorf("accepted invalid username color batch %q", invalid)
		}
	}
}

func TestUsernameColorProfileTemplate(t *testing.T) {
	engine := html.New("../../views", ".html")
	var out bytes.Buffer
	data := fiber.Map{
		"ActiveTab": "profile", "UserID": 42, "CurUsername": "Builder", "UsernameColor": "#7423cb",
		"ProfileUser": &models.User{ID: 42, Username: "Builder"}, "FriendsCount": 0,
	}
	if err := engine.Render(&out, "components/settings/profile", data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`action="/settings/username-color"`, `data-user-id="42"`,
		`class="bnrstop" id="usernameColorTrigger"`, `class="bnrclrpick" id="usernameColorPicker"`,
		`id="usernameColor" class="setin" value="#7423cb"`, `style="--username-color: #7423cb">@Builder`, "Use Default",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("profile missing %q", want)
		}
	}
	out.Reset()
	if err := engine.Render(&out, "components/settings/personalization", data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "usernameColorForm") {
		t.Error("username color form still appears under Personalization")
	}
}
