package handlers

import (
	"maps"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/renderer"
	"vertexia-frontend/backend/service"
)

func canTryOnShopItem(item *models.ShopItem) bool {
	if item == nil || item.Deleted != 0 || item.ApprovalState != models.ShopApprovalApproved {
		return false
	}
	category, _ := models.NormalizeShopCategory(item.Type)
	return category != "all"
}

func ShopItemTryOnGet(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	c.Set("Cross-Origin-Resource-Policy", "same-origin")
	userID := activeUserID(c)
	if userID == 0 {
		return fiber.ErrUnauthorized
	}
	itemID, err := strconv.Atoi(c.Params("id"))
	if err != nil || itemID <= 0 {
		return fiber.ErrNotFound
	}
	if service.Avatar == nil || service.Shop == nil {
		return fiber.ErrServiceUnavailable
	}

	media, err := shopMediaForRequest(c, itemID, false)
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	if err != nil {
		return err
	}
	if media.category == "all" {
		item, err := service.Shop.GetShopItemByID(itemID)
		if err != nil || !canTryOnShopItem(item) || !item.Legacy {
			return fiber.ErrNotFound
		}
		media.category, _ = models.NormalizeShopCategory(item.Type)
	}

	avatar, err := service.Avatar.GetAvatar(userID)
	if err != nil {
		recordInternalError(c, err)
		return fiber.ErrInternalServerError
	}
	preview := avatarWithShopItem(*avatar, itemID, media)
	img, err := renderer.RenderAvatar(&preview, "")
	if err != nil {
		recordInternalError(c, err)
		return fiber.ErrInternalServerError
	}
	c.Set(fiber.HeaderContentType, "image/png")
	return c.Send(img)
}

func avatarWithShopItem(avatar models.Avatar, itemID int, media shopMedia) models.Avatar {
	switch media.category {
	case "hat":
		hats := []*int{&avatar.Hat1, &avatar.Hat2, &avatar.Hat3, &avatar.Hat4, &avatar.Hat5}
		slot := hats[0]
		for _, hat := range hats {
			if *hat == itemID {
				slot = hat
				break
			}
			if *hat == 0 && *slot != 0 {
				slot = hat
			}
		}
		*slot = itemID
	case "gear":
		avatar.Tool = itemID
	case "faces":
		avatar.Face = itemID
	case "shirts":
		avatar.Shirt = itemID
	case "tshirts":
		avatar.TShirt = itemID
	case "pants":
		avatar.Pants = itemID
	}

	avatar.ShopMediaRevisions = maps.Clone(avatar.ShopMediaRevisions)
	if media.revision == "" {
		delete(avatar.ShopMediaRevisions, itemID)
	} else {
		if avatar.ShopMediaRevisions == nil {
			avatar.ShopMediaRevisions = make(map[int]string)
		}
		avatar.ShopMediaRevisions[itemID] = media.revision
	}
	return avatar
}
