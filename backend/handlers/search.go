package handlers

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/service"
)

type SearchResultItem struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	TypeName    string `json:"type_name"`
	CreatorName string `json:"creator_name"`
	Bucks       int    `json:"bucks"`
	Bits        int    `json:"bits"`
}

type SearchResultUser struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type SearchResponse struct {
	Query     string             `json:"query"`
	ShopItems []SearchResultItem `json:"shop_items"`
	Users     []SearchResultUser `json:"users"`
	Clans     []searchResultLink `json:"clans"`
	Threads   []searchResultLink `json:"threads"`
	Games     []searchResultLink `json:"games"`
}

type searchResultLink struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func searchQuery(c fiber.Ctx) string {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		q = strings.TrimSpace(c.Query("search"))
	}
	return q
}

func SearchAPI(c fiber.Ctx) error {
	q := searchQuery(c)
	limit, _ := strconv.Atoi(c.Query("limit", "5"))
	if limit <= 0 || limit > 20 {
		limit = 5
	}

	res := SearchResponse{
		Query:     q,
		ShopItems: []SearchResultItem{},
		Users:     []SearchResultUser{},
		Clans:     []searchResultLink{},
		Threads:   []searchResultLink{},
		Games:     []searchResultLink{},
	}

	if q == "" {
		return c.JSON(res)
	}

	switch searchCategory(c.Query("category")) {
	case "shop":
		if service.Shop == nil {
			break
		}
		filter := &models.ShopFilter{
			Search: q,
			Page:   1,
			Limit:  limit,
		}
		items, _, err := service.Shop.GetShopItems(filter)
		if err == nil && items != nil {
			for _, item := range items {
				res.ShopItems = append(res.ShopItems, SearchResultItem{
					ID:          item.ID,
					Name:        item.Name,
					Type:        item.Type,
					TypeName:    item.TypeName,
					CreatorName: item.CreatorName,
					Bucks:       item.Bucks,
					Bits:        item.Bits,
				})
			}
		}

	case "clans":
		if service.Clan == nil {
			break
		}
		clans, err := service.Clan.GetPublicClans(0, q, "", "")
		if err == nil {
			for _, clan := range clans[:min(limit, len(clans))] {
				res.Clans = append(res.Clans, searchResultLink{clan.Name, "/clans/" + url.PathEscape(clan.SlugPath())})
			}
		}

	case "forum":
		if service.Forum == nil {
			break
		}
		threads, err := service.Forum.SearchThreads(q, limit, 0)
		if err == nil {
			for _, thread := range threads {
				res.Threads = append(res.Threads, searchResultLink{thread.Title, thread.Path()})
			}
		}

	case "games":
		if service.Game == nil || !gamesAvailable() {
			break
		}
		games, _, err := service.Game.GetGamesFiltered(&models.GameFilter{Search: q, Page: 1, Limit: limit})
		if err == nil {
			for _, game := range games {
				res.Games = append(res.Games, searchResultLink{game.Name, "/play/" + strconv.Itoa(game.ID)})
			}
		}

	case "users":
		if service.User == nil {
			break
		}
		users, err := service.User.SearchUsers(q, limit)
		if err == nil && users != nil {
			for _, u := range users {
				dispName := u.DisplayName
				if dispName == "" {
					dispName = u.Username
				}
				res.Users = append(res.Users, SearchResultUser{
					ID:          u.ID,
					Username:    u.Username,
					DisplayName: dispName,
				})
			}
		}
	}

	return c.JSON(res)
}

func searchCategory(raw string) string {
	switch category := strings.ToLower(strings.TrimSpace(raw)); category {
	case "shop", "clans", "forum", "games":
		return category
	default:
		return "users"
	}
}

func SearchRedirect(c fiber.Ctx) error {
	category := searchCategory(c.Query("category"))
	if category == "games" {
		category = "play"
	}
	return c.Redirect().To("/" + category + "?q=" + url.QueryEscape(searchQuery(c)))
}
