package handlers

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/service"
)

const usernameColorBatchSize = 100

func SettingsUsernameColorPost(c fiber.Ctx) error {
	user, err := getSettingsUser(c)
	if err != nil {
		return handleSettingsResponse(c, err, "", nil, "profile")
	}
	color, ok := models.NormalizeUsernameColor(c.FormValue("username_color"))
	if !ok {
		return handleSettingsResponse(c, errors.New("Enter a six-digit hex color."), "", nil, "profile")
	}
	if err := service.User.UpdateUsernameColor(c.Context(), user.ID, color); err != nil {
		recordInternalError(c, err)
		return handleSettingsResponse(c, fiber.NewError(fiber.StatusInternalServerError, "Could not save your username color."), "", nil, "profile")
	}
	return handleSettingsResponse(c, nil, "Username color saved", fiber.Map{
		"username_color": models.UsernameColorFromStorage(color),
	}, "profile")
}

func UsernameColorsGet(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	ids, ok := usernameColorIDs(c.Query("ids"))
	if !ok {
		return fiber.ErrBadRequest
	}
	if service.User == nil {
		return fiber.ErrServiceUnavailable
	}
	colors, err := service.User.GetUsernameColors(c.Context(), ids)
	if err != nil {
		recordInternalError(c, err)
		return fiber.ErrInternalServerError
	}
	return c.JSON(colors)
}

func usernameColorIDs(query string) ([]int, bool) {
	values := strings.SplitN(query, ",", usernameColorBatchSize+1)
	if len(values) > usernameColorBatchSize {
		return nil, false
	}
	ids := make([]int, 0, len(values))
	seen := make(map[int]struct{}, len(values))
	for _, value := range values {
		id, err := strconv.Atoi(value)
		if err != nil || id <= 0 {
			return nil, false
		}
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids, true
}
