package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/template/html/v3"
	"vertexia-frontend/backend/models"
)

func TestAvatarWithShopItem(t *testing.T) {
	const itemID = 20
	for _, tt := range []struct {
		name     string
		category string
		current  models.Avatar
		want     models.Avatar
	}{
		{"empty hat slot", "hat", models.Avatar{Hat1: 1, Hat3: 3}, models.Avatar{Hat1: 1, Hat2: itemID, Hat3: 3}},
		{"full hat slots", "hat", models.Avatar{Hat1: 1, Hat2: 2, Hat3: 3, Hat4: 4, Hat5: 5}, models.Avatar{Hat1: itemID, Hat2: 2, Hat3: 3, Hat4: 4, Hat5: 5}},
		{"already wearing hat", "hat", models.Avatar{Hat3: itemID}, models.Avatar{Hat3: itemID}},
		{"gear", "gear", models.Avatar{Tool: 1, Hat1: 2}, models.Avatar{Tool: itemID, Hat1: 2}},
		{"face", "faces", models.Avatar{Face: 1}, models.Avatar{Face: itemID}},
		{"shirt", "shirts", models.Avatar{Shirt: 1, TShirt: 2}, models.Avatar{Shirt: itemID, TShirt: 2}},
		{"t-shirt", "tshirts", models.Avatar{Shirt: 1, TShirt: 2}, models.Avatar{Shirt: 1, TShirt: itemID}},
		{"pants", "pants", models.Avatar{Pants: 1}, models.Avatar{Pants: itemID}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.current.HeadColor = "650013"
			tt.current.ShopMediaRevisions = map[int]string{1: "keep", itemID: "previous"}
			tt.want.HeadColor = tt.current.HeadColor
			tt.want.ShopMediaRevisions = map[int]string{1: "keep", itemID: "current"}
			got := avatarWithShopItem(tt.current, itemID, shopMedia{category: tt.category, revision: "current"})
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("preview = %+v, want %+v", got, tt.want)
			}
			if tt.current.ShopMediaRevisions[itemID] != "previous" {
				t.Fatal("try-on updated the original avatar's media revision")
			}
		})
	}
}

func TestShopTryOnRequiresLogin(t *testing.T) {
	app := fiber.New()
	app.Get("/shop/item/:id/try-on", ShopItemTryOnGet)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/shop/item/42/try-on", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("guest try-on returned status %d and cache control %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
}

func TestShopTryOnItemPage(t *testing.T) {
	engine := html.New("../../views", ".html")
	item := models.ShopItem{ID: 42, Type: "hat", ApprovalState: models.ShopApprovalApproved, OffSale: "true"}
	for _, tt := range []struct {
		name     string
		loggedIn bool
		state    string
		want     bool
	}{
		{"approved offsale item", true, models.ShopApprovalApproved, true},
		{"guest", false, models.ShopApprovalApproved, false},
		{"pending item", true, models.ShopApprovalPending, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			item.ApprovalState = tt.state
			var out bytes.Buffer
			err := engine.Render(&out, "pages/item", fiber.Map{
				"Item": &item, "CanViewFull": true, "IsLoggedIn": tt.loggedIn,
				"CanTryOn": tt.loggedIn && canTryOnShopItem(&item), "ActiveTab": "related",
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, element := range []string{`data-try-on="/shop/item/42/try-on"`, `aria-controls="shopItemRender"`, `data-try-on-status`} {
				if strings.Contains(out.String(), element) != tt.want {
					t.Errorf("presence of %s did not match expected value %t", element, tt.want)
				}
			}
		})
	}
}
