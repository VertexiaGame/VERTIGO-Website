package handlers

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"mime/multipart"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/notifications"
	"vertexia-frontend/backend/service"
)

const creationEditConflict = "This was edited after you opened it. Review the latest details and try again."

type creationEdit struct {
	Kind, Path, BackPath, ViewPath                     string
	Name, Description, Bucks, Bits                     string
	SavedName, TypeName, ApprovalState, Status         string
	PreviewURL, Revision, Error                        string
	FileAccept, TextureAccept                          string
	FileLabel, TextureLabel                            string
	OwnerID, OwnerType, OwnerName, OwnerPath           string
	ReviewNote                                         *string
	CreatedAt                                          time.Time
	ID, NameLimit, DescriptionLimit, BucksMax, BitsMax int
	IsSound, SoundUnavailable, Saved                   bool
	HasTexture, FilesSubmitted                         bool
	OffSale, AdminItemEdit, EditPrices, Vaulted        bool
}

func AssetEdit(c fiber.Ctx) error {
	return editCreation(c, false)
}

func ShopItemEdit(c fiber.Ctx) error {
	return editCreation(c, true)
}

func editCreation(c fiber.Ctx, isItem bool) error {
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id < 1 {
		return serveErrorPage(c, fiber.StatusNotFound)
	}

	page := creationEdit{
		ID: id, Kind: "Asset", Path: fmt.Sprintf("/create/assets/%d/edit", id), BackPath: "/create/assets",
		NameLimit: service.CreationNameLimit, DescriptionLimit: service.CreationDescriptionLimit,
	}
	if isItem {
		page.Kind = "Item"
		page.Path = fmt.Sprintf("/create/items/%d/edit", id)
		page.BackPath += "?tab=items"
		page.ViewPath = fmt.Sprintf("/shop/item/%d", id)
	}

	userID := activeUserID(c)
	if userID == 0 {
		login := "/login?next=" + url.QueryEscape(page.Path)
		if c.Get("HX-Request") == "true" {
			c.Set("HX-Redirect", login)
			return c.SendStatus(fiber.StatusNoContent)
		}
		return c.Redirect().Status(fiber.StatusSeeOther).To(login)
	}

	var asset *models.Asset
	var item *models.ShopItem
	var fileRevision string
	if isItem {
		if service.Shop == nil {
			return serveErrorPage(c, fiber.StatusNotFound)
		}
		_, adminErr := getAdminUser(c)
		page.AdminItemEdit = adminErr == nil
		item, err = service.Shop.GetEditableItem(id, userID, false)
		page.EditPrices = item != nil
		if err == nil && item == nil && page.AdminItemEdit {
			item, err = service.Shop.GetEditableItem(id, userID, true)
		}
		if err != nil {
			return internalErrorPage(c, err)
		}
		if item == nil {
			return serveErrorPage(c, fiber.StatusNotFound)
		}
		if item.Deleted == models.ShopItemVaulted {
			page.BackPath = "/admin?tab=vault"
			page.ViewPath = ""
			page.EditPrices = true
			page.Vaulted = true
		}
		page.Name, page.Description = item.Name, item.Description
		page.OwnerID, page.OwnerType = strconv.Itoa(item.CID), item.CreatorType
		page.OwnerName = item.CreatorName
		if item.CID > 0 {
			page.OwnerPath = item.CreatorPath()
		}
		page.Bucks, page.Bits = strconv.Itoa(item.Bucks), strconv.Itoa(item.Bits)
		page.OffSale = item.OffSale == "true"
		page.BucksMax = max(item.Bucks, models.MaxShopItemPrice)
		page.BitsMax = max(item.Bits, models.MaxShopItemPrice)
		page.TypeName, page.CreatedAt = item.TypeName, item.CreatedAt
		page.ApprovalState, page.Status = item.ApprovalState, item.ApprovalLabel()
		page.PreviewURL = fmt.Sprintf("/avatar/shop/%s/%d?revision=%s", item.Type, id, item.MediaRevision)
		fileRevision = item.MediaRevision
		if category, _ := models.NormalizeShopCategory(item.Type); category != "all" {
			page.FileAccept, page.FileLabel = "image/png,image/jpeg", "Item Image"
			if models.IsShopModel(category) {
				page.FileAccept, page.FileLabel = ".obj", "3D Model"
				page.TextureAccept, page.TextureLabel = "image/png,image/jpeg", "Model Texture"
			}
		}
	} else {
		if service.Asset == nil {
			return serveErrorPage(c, fiber.StatusNotFound)
		}
		asset, err = service.Asset.GetByID(id)
		if err != nil {
			return internalErrorPage(c, err)
		}
		if asset == nil || asset.UID != userID {
			return serveErrorPage(c, fiber.StatusNotFound)
		}
		page.Name, page.Description = asset.Name, asset.Description
		page.TypeName, page.CreatedAt = asset.TypeName(), asset.CreatedAt
		page.ApprovalState, page.Status, page.ReviewNote = asset.ApprovalState, asset.ApprovalLabel(), asset.ReviewNote
		page.IsSound = asset.Type == models.AssetTypeSound
		page.SoundUnavailable = page.IsSound && asset.ApprovalState == models.AssetApprovalRejected
		page.FileAccept = strings.Join(slices.Sorted(maps.Keys(assetTypeExtensions[asset.Type])), ",")
		page.FileLabel = "Asset File"
		fileRevision = asset.FileRevision()
		preview := "file"
		if asset.Type == models.AssetTypeMesh {
			preview = "render"
			page.TextureAccept = strings.Join(assetTextureExtensions, ",")
			page.TextureLabel = "Mesh Texture"
			if path, err := assetStoragePath(asset.FilePath); err == nil {
				texture, _ := assetTexturePath(path)
				page.HasTexture = texture != ""
			}
		}
		page.PreviewURL = fmt.Sprintf("/api/v1/assets/%d/%s?revision=%s", id, preview, fileRevision)
	}
	page.SavedName = page.Name
	revision := fmt.Appendf(nil, "%q %q %s %s %s", page.Name, page.Description, page.Bucks, page.Bits, fileRevision)
	if item != nil {
		revision = fmt.Appendf(revision, " %q %d %q", item.OffSale, item.CID, item.CreatorType)
	}
	page.Revision = fmt.Sprintf("%x", sha256.Sum256(revision))

	if c.Method() != fiber.MethodPost {
		page.FilesSubmitted = c.Query("saved") == "files"
		page.Saved = page.FilesSubmitted || c.Query("saved") == "1"
		return renderCreationEdit(c, page)
	}
	if !csrfValid(c) {
		page.Error = "Refresh the page and try again."
		return renderCreationEdit(c.Status(fiber.StatusForbidden), page)
	}
	if c.FormValue("revision") != page.Revision {
		page.Error = creationEditConflict
		return renderCreationEdit(c.Status(fiber.StatusConflict), page)
	}

	original := page
	page.Name = strings.TrimSpace(c.FormValue("name"))
	page.Description = strings.TrimSpace(c.FormValue("description"))
	fail := func(message string, status int) error {
		page.Error = message
		return renderCreationEdit(c.Status(status), page)
	}

	var updatedItem models.ShopItem
	if item != nil {
		updatedItem = *item
		updatedItem.Name, updatedItem.Description = page.Name, page.Description
		if page.AdminItemEdit {
			page.OwnerID = strings.TrimSpace(c.FormValue("owner_id"))
			page.OwnerType = c.FormValue("owner_type")
			if page.OwnerID != original.OwnerID || page.OwnerType != original.OwnerType {
				ownerID, err := strconv.Atoi(page.OwnerID)
				if err != nil || ownerID < 1 || (page.OwnerType != "user" && page.OwnerType != "clan") {
					return fail("Choose an owner type and enter a valid owner ID.", fiber.StatusBadRequest)
				}
				updatedItem.CID, updatedItem.CreatorType = ownerID, page.OwnerType
			}
		}
		if page.EditPrices {
			page.OffSale = c.FormValue("offsale") == "true"
			page.Bucks, page.Bits = c.FormValue("bucks"), c.FormValue("bits")
			updatedItem.Bucks, err = parseShopItemPrice(page.Bucks, item.Bucks)
			if err != nil {
				return fail(err.Error(), fiber.StatusBadRequest)
			}
			updatedItem.Bits, err = parseShopItemPrice(page.Bits, item.Bits)
			if err != nil {
				return fail(err.Error(), fiber.StatusBadRequest)
			}
			if page.OffSale != original.OffSale {
				updatedItem.OffSale = strconv.FormatBool(page.OffSale)
			}
		}
	}
	textChanged := page.Name != original.Name || page.Description != original.Description
	if textChanged {
		if err = service.ValidateCreationText(strings.ToLower(page.Kind), page.Name, page.Description); err != nil {
			return fail(err.Error(), fiber.StatusBadRequest)
		}
		if err = service.CheckSubmissionText(c.Context(), page.Name, page.Description); err != nil {
			return fail(err.Error(), submissionErrorStatus(err, fiber.StatusBadRequest))
		}
	}

	replacementPath, shopRevision := "", ""
	if strings.HasPrefix(c.Get(fiber.HeaderContentType), fiber.MIMEMultipartForm) {
		form, err := c.MultipartForm()
		if err != nil {
			return fail("Could not read upload", fiber.StatusBadRequest)
		}
		files, textures := form.File["file"], form.File["texture"]
		if len(files) > 1 || len(textures) > 1 {
			return fail("Choose one file per upload field", fiber.StatusBadRequest)
		}
		var file, texture *multipart.FileHeader
		if len(files) == 1 {
			file = files[0]
		}
		if len(textures) == 1 {
			texture = textures[0]
		}
		removeTexture := c.FormValue("remove_texture") == "1"
		if file != nil || texture != nil || removeTexture {
			switch {
			case asset != nil:
				replacementPath, err = stageAssetFiles(asset, file, texture, removeTexture)
			case removeTexture:
				return fail("Shop items require a texture", fiber.StatusBadRequest)
			default:
				shopRevision, err = stageShopFiles(item, file, texture)
			}
			if err != nil {
				message, status := creationUploadError(err)
				if status == fiber.StatusInternalServerError {
					recordInternalError(c, err)
				}
				return fail(message, status)
			}
		}
	}
	saved := true
	switch {
	case item != nil:
		if shopRevision != "" {
			updatedItem.MediaRevision = shopRevision
		}
		if updatedItem != *item {
			saved, err = service.Shop.UpdateDetails(c.Context(), userID, item, &updatedItem, page.AdminItemEdit)
		}
	case asset != nil && (textChanged || replacementPath != ""):
		saved, err = service.Asset.UpdateDetails(asset, page.Name, page.Description, replacementPath)
	}
	if errors.Is(err, models.ErrShopOwnerNotFound) {
		removeShopMediaRevision(item.ID, shopRevision)
		return fail(err.Error(), fiber.StatusBadRequest)
	}
	if err != nil {
		return internalErrorPage(c, err)
	}
	if !saved {
		if shopRevision != "" {
			removeShopMediaRevision(item.ID, shopRevision)
		}
		if replacementPath != "" {
			removeAssetRevision(&models.Asset{UID: asset.UID, FilePath: replacementPath})
		}
		return c.Redirect().Status(fiber.StatusSeeOther).To(page.Path + "?changed=1")
	}
	if shopRevision != "" {
		removeShopMediaRevision(item.ID, item.MediaRevision)
		if !page.AdminItemEdit {
			service.DiscordNotifications.NotifyModerators("shop_pending", userID, notifications.Info("Item", page.Name, "Item ID", strconv.Itoa(item.ID), "Category", item.Type, "Action", "Replacement files"))
			return c.Redirect().Status(fiber.StatusSeeOther).To(page.Path + "?saved=files")
		}
	}
	if replacementPath != "" {
		service.DiscordNotifications.NotifyModerators("asset_pending", userID, notifications.Info("Asset", page.Name, "Asset ID", strconv.Itoa(asset.ID), "Type", asset.Type, "Action", "Replacement files"))
		removeAssetRevision(asset)
		return c.Redirect().Status(fiber.StatusSeeOther).To(page.Path + "?saved=files")
	}
	return c.Redirect().Status(fiber.StatusSeeOther).To(page.Path + "?saved=1")
}

func renderCreationEdit(c fiber.Ctx, page creationEdit) error {
	if c.Query("changed") == "1" && page.Error == "" && !page.Saved {
		page.Error = creationEditConflict
	}
	return Render(c, "pages/editcreation", fiber.Map{
		"Title":   "Edit " + page.SavedName + " - VERTEXIA",
		"Partial": c.Get("HX-Request") == "true",
		"Edit":    page,
	})
}
