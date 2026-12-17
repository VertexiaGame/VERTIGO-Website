package handlers

import (
	"strconv"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/database"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/repository"
	"vertexia-frontend/backend/service"
)

type adminEconomyPage struct {
	models.AdminEconomy
	Previous, Next int
}

func loadAdminEconomy(c fiber.Ctx) (adminEconomyPage, error) {
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	days := 7
	if c.Query("days") == "30" {
		days = 30
	}
	page, _ := strconv.Atoi(c.Query("economy_page"))
	overview, err := repository.NewUserRepository(database.DB).AdminEconomy(c.Context(), service.TicketsPerVertex, days, page)
	if err != nil {
		return adminEconomyPage{}, err
	}
	view := adminEconomyPage{AdminEconomy: overview, Previous: overview.Page - 1}
	if overview.Page < overview.Pages {
		view.Next = overview.Page + 1
	}
	return view, nil
}
