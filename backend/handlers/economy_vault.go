package handlers

import (
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/service"
)

func loadAdminEconomyVault(c fiber.Ctx) (fiber.Map, error) {
	const pageSize = 24
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	if service.Shop == nil {
		return nil, fiber.ErrServiceUnavailable
	}

	itemID, _ := strconv.Atoi(c.Query("vault_item"))
	page, _ := strconv.Atoi(c.Query("vault_page"))
	page = max(1, min(100000, page))
	offset := (page - 1) * pageSize
	data := fiber.Map{
		"ItemID": itemID, "Page": page, "Previous": page - 1,
		"Released": c.Query("released") == "1", "MaxStock": models.MaxShopSpecialStock,
	}
	if itemID > 0 {
		items, err := service.Shop.VaultedSpecials(c.Context(), itemID, 1, 0)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, fiber.ErrNotFound
		}
		copies, err := service.Shop.VaultedCopies(c.Context(), itemID, pageSize+1, offset)
		if err != nil {
			return nil, err
		}
		data["Item"] = items[0]
		data["Copies"] = copies[:min(len(copies), pageSize)]
		if len(copies) > pageSize {
			data["Next"] = page + 1
		}
		return data, nil
	}

	items, err := service.Shop.VaultedSpecials(c.Context(), 0, pageSize+1, offset)
	if err != nil {
		return nil, err
	}
	data["Items"] = items[:min(len(items), pageSize)]
	if len(items) > pageSize {
		data["Next"] = page + 1
	}
	return data, nil
}

func AdminVaultReleasePost(c fiber.Ctx) error {
	if _, err := getAdminUser(c); err != nil {
		return adminAuthError(c, err)
	}
	if !csrfValid(c) {
		return c.SendStatus(fiber.StatusForbidden)
	}
	if service.Shop == nil {
		return serveErrorPage(c, fiber.StatusServiceUnavailable)
	}

	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id < 1 {
		return serveErrorPage(c, fiber.StatusNotFound)
	}
	stock, err := strconv.ParseInt(c.FormValue("stock"), 10, 32)
	if err != nil || stock < 1 || stock > models.MaxShopSpecialStock {
		return c.Status(fiber.StatusBadRequest).SendString("Enter a positive stock quantity.")
	}
	changed, err := service.Shop.ReleaseVaultedSpecial(c.Context(), id, int(stock))
	if err != nil {
		return internalErrorPage(c, fmt.Errorf("release vaulted special: %w", err))
	}
	if !changed {
		return c.Status(fiber.StatusConflict).SendString("This item is no longer vaulted.")
	}
	return c.Redirect().Status(fiber.StatusSeeOther).To("/admin?tab=vault&released=1")
}
