package handlers

import "github.com/gofiber/fiber/v3"

func MotionGet(c fiber.Ctx) error {
	return c.Render("pages/motion", fiber.Map{"AssetV": AssetVersion()}, "")
}
