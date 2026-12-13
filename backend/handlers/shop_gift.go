package handlers

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/service"
)

func ShopGiftPost(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	sender := activeUserID(c)
	if sender == 0 {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Log in to send a gift."})
	}
	if !csrfValid(c) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Reload the page and try again."})
	}
	if service.Shop == nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	itemID, err := strconv.Atoi(c.Params("id"))
	if err != nil || itemID <= 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": models.ErrGiftItemUnavailable.Error()})
	}
	username := strings.TrimSpace(c.FormValue("username"))
	if username == "" || !utf8.ValidString(username) || utf8.RuneCountInString(username) > 25 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Enter a username."})
	}
	recipient, err := service.Shop.GiftItem(c.Context(), itemID, sender, username)
	if err == nil {
		return c.JSON(fiber.Map{"recipient": recipient})
	}
	var status int
	switch {
	case errors.Is(err, models.ErrGiftItemUnavailable), errors.Is(err, models.ErrGiftAlreadyOwned):
		status = fiber.StatusConflict
	case errors.Is(err, models.ErrGiftPermission):
		status = fiber.StatusForbidden
	case errors.Is(err, models.ErrGiftRecipient):
		status = fiber.StatusNotFound
	case errors.Is(err, models.ErrGiftSelf):
		status = fiber.StatusBadRequest
	case errors.Is(err, models.ErrSpecialUnavailable):
		status = fiber.StatusServiceUnavailable
	default:
		recordInternalError(c, err)
		status = fiber.StatusInternalServerError
		err = errors.New("Could not send the gift. Try again.")
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}

func ReceivedGiftsGet(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	userID := activeUserID(c)
	if userID == 0 {
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	if service.Shop == nil {
		return c.SendStatus(fiber.StatusServiceUnavailable)
	}
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	const pageSize = 12
	gifts, err := service.Shop.ReceivedGifts(c.Context(), userID, before, pageSize+1)
	if err != nil {
		recordInternalError(c, err)
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	var next int64
	if len(gifts) > pageSize {
		gifts = gifts[:pageSize]
		next = gifts[pageSize-1].ID
	}
	return c.Render("components/shop/gift_rows", fiber.Map{"Gifts": gifts, "NextGift": next})
}
