package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	"vertexia-frontend/backend/models"
)

func testClanShopItemCreation(t *testing.T, repo *ShopRepository) {
	if _, err := repo.db.Exec(`INSERT INTO clans (id, name, slug, owner_id) VALUES
		(2, 'Owned Clan', 'owned-clan', 1), (3, 'Joined Clan', 'joined-clan', 2)`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Exec(`INSERT INTO clan_roles (id, clan_id, name, permissions) VALUES
		(1, 3, 'Publisher', ?), (2, 3, 'Manager', ?)`, models.ClanPermissionCreateItems, models.ClanPermissionManageItems); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Exec(`INSERT INTO clan_members (id, clan_id, user_id, role_id) VALUES (1, 3, 1, 1), (2, 3, 3, 2)`); err != nil {
		t.Fatal(err)
	}
	clans, err := repo.GetItemCreationClans(1)
	if err != nil || len(clans) != 2 || clans[0].ID != 3 || clans[1].ID != 2 {
		t.Fatalf("eligible clans = %+v, %v", clans, err)
	}
	if clans, err := repo.GetItemCreationClans(3); err != nil || len(clans) != 0 {
		t.Fatalf("manager without create permission has clans = %+v, %v", clans, err)
	}
	if id, err := repo.Create(3, 3, "Forbidden", "", "shirts", 0, 0, "", 0, false, false); id != 0 || !errors.Is(err, models.ErrShopClanPermission) {
		t.Fatalf("unauthorized creation = %d, %v", id, err)
	}
	if id, err := repo.Create(1, 999, "Missing clan", "", "shirts", 0, 0, "", 0, false, false); id != 0 || !errors.Is(err, models.ErrShopClanPermission) {
		t.Fatalf("creation for a missing clan = %d, %v", id, err)
	}

	id, err := repo.Create(1, 3, "Clan shirt", "", "shirts", 10, 0, "", 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	item, err := repo.GetItemByID(id)
	if err != nil || item == nil || item.CID != 3 || item.CreatorType != "clan" || item.CreatorName != "Joined Clan" || item.ApprovalState != models.ShopApprovalPending {
		t.Fatalf("clan item = %+v, %v", item, err)
	}
	t.Run("edit access", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			userID int
			want   bool
		}{
			{"create-only member", 1, false},
			{"clan owner", 2, true},
			{"clan item manager with matching user ID", 3, true},
			{"unrelated user", 4, false},
		} {
			t.Run(test.name, func(t *testing.T) {
				editable, err := repo.GetEditableItem(id, test.userID, false)
				if err != nil || (editable != nil) != test.want {
					t.Fatalf("editable item = %+v, %v", editable, err)
				}
				items, err := repo.GetEditableItems(test.userID)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, item := range items {
					if item.ID == id {
						found = true
					}
				}
				if found != test.want {
					t.Fatalf("item %d in My Items = %v, want %v", id, found, test.want)
				}
			})
		}

		updated := *item
		updated.Name, updated.Bucks, updated.OffSale = "Edited clan shirt", 15, "true"
		if saved, err := repo.UpdateDetails(context.Background(), 1, item, &updated, false); err != nil || saved {
			t.Fatalf("create-only member saved = %v, %v", saved, err)
		}
		if saved, err := repo.UpdateDetails(context.Background(), 3, item, &updated, false); err != nil || !saved {
			t.Fatalf("manager saved = %v, %v", saved, err)
		}
		editable, err := repo.GetEditableItem(id, 3, false)
		if err != nil || editable == nil || editable.Name != updated.Name || editable.Bucks != updated.Bucks || editable.OffSale != updated.OffSale {
			t.Fatalf("saved clan item = %+v, %v", editable, err)
		}
		if _, err := repo.db.Exec(`UPDATE clan_roles SET permissions = 0 WHERE id = 2`); err != nil {
			t.Fatal(err)
		}
		updated.Name = "Stale edit after revocation"
		if saved, err := repo.UpdateDetails(context.Background(), 3, editable, &updated, false); err != nil || saved {
			t.Fatalf("revoked manager saved = %v, %v", saved, err)
		}
		if editable, err := repo.GetEditableItem(id, 3, false); err != nil || editable != nil {
			t.Fatalf("revoked manager can open editor = %+v, %v", editable, err)
		}
	})
	clanRepo := NewClanRepository(repo.db)
	if items, err := clanRepo.GetClanItems(3); err != nil || len(items) != 0 {
		t.Fatalf("clan items before approval = %+v, %v", items, err)
	}
	if _, err := repo.UpdateApproval(id, models.ShopApprovalApproved, "", false); err != nil {
		t.Fatal(err)
	}
	if items, err := clanRepo.GetClanItems(3); err != nil || len(items) != 1 || items[0].ID != id {
		t.Fatalf("clan items after approval = %+v, %v", items, err)
	}
	if _, err := repo.db.Exec(`UPDATE clan_roles SET permissions = 0 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if id, err := repo.Create(1, 3, "Revoked", "", "shirts", 0, 0, "", 0, false, false); id != 0 || !errors.Is(err, models.ErrShopClanPermission) {
		t.Fatalf("creation after permission was revoked = %d, %v", id, err)
	}

	pendingID, err := repo.Create(1, 2, "Owner shirt", "", "shirts", 0, 0, "", 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.DeletePending(pendingID, 2, "user"); err != nil {
		t.Fatal(err)
	}
	if item, err := repo.GetEditableItem(pendingID, 1, true); err != nil || item == nil {
		t.Fatalf("wrong creator type removed pending item = %+v, %v", item, err)
	}
	if err := repo.DeletePending(pendingID, 2, "clan"); err != nil {
		t.Fatal(err)
	}
	if item, err := repo.GetEditableItem(pendingID, 1, true); err != nil || item != nil {
		t.Fatalf("clan item after cleanup = %+v, %v", item, err)
	}
}

func testAdminShopItemEdits(t *testing.T, repo *ShopRepository) {
	ctx := context.Background()
	if _, err := repo.db.Exec(`INSERT INTO clans (id, name, slug, owner_id) VALUES (1, 'Test Clan', 'test-clan', 2)`); err != nil {
		t.Fatal(err)
	}
	id, err := repo.Create(1, 0, "Original hat", "Original description", "hat", 10, 0, "", 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateApproval(id, models.ShopApprovalApproved, "", false); err != nil {
		t.Fatal(err)
	}
	if item, err := repo.GetEditableItem(id, 2, false); err != nil || item != nil {
		t.Fatalf("another user's editable item = %+v, %v", item, err)
	}
	item, err := repo.GetEditableItem(id, 2, true)
	if err != nil || item == nil {
		t.Fatalf("admin's editable item = %+v, %v", item, err)
	}
	updated := *item
	updated.CID, updated.CreatorType = 999, "clan"
	if saved, err := repo.UpdateDetails(ctx, 2, item, &updated, true); saved || !errors.Is(err, models.ErrShopOwnerNotFound) {
		t.Fatalf("transfer to missing clan = %v, %v", saved, err)
	}
	updated.CID = 1
	updated.Name, updated.Description, updated.MediaRevision = "Edited hat", "Edited description", "rev-admin"
	if saved, err := repo.UpdateDetails(ctx, 2, item, &updated, true); err != nil || !saved {
		t.Fatalf("admin edit and clan transfer = %v, %v", saved, err)
	}
	clanItem, err := repo.GetEditableItem(id, 2, true)
	if err != nil || clanItem == nil || clanItem.CID != 1 || clanItem.CreatorType != "clan" || clanItem.CreatorName != "Test Clan" ||
		clanItem.Name != updated.Name || clanItem.Description != updated.Description || clanItem.MediaRevision != updated.MediaRevision ||
		clanItem.ApprovalState != models.ShopApprovalApproved || clanItem.OnSale != "true" || clanItem.OffSale != "false" || clanItem.Bucks != 10 {
		t.Fatalf("admin-edited item = %+v, %v", clanItem, err)
	}
	if item, err := repo.GetEditableItem(id, 1, false); err != nil || item != nil {
		t.Fatalf("previous owner's editable item after clan transfer = %+v, %v", item, err)
	}
	updated = *clanItem
	updated.CID, updated.CreatorType = 2, "user"
	if saved, err := repo.UpdateDetails(ctx, 2, clanItem, &updated, true); err != nil || !saved {
		t.Fatalf("transfer back to a user = %v, %v", saved, err)
	}
	updated = *clanItem
	updated.Name = "Stale edit"
	if saved, err := repo.UpdateDetails(ctx, 2, clanItem, &updated, true); err != nil || saved {
		t.Fatalf("stale edit after transfer = %v, %v", saved, err)
	}
	newOwnerItem, err := repo.GetEditableItem(id, 2, false)
	if err != nil || newOwnerItem == nil {
		t.Fatalf("new owner's editable item = %+v, %v", newOwnerItem, err)
	}
	updated = *newOwnerItem
	updated.MediaRevision = "rev-owner"
	if saved, err := repo.UpdateDetails(ctx, 2, newOwnerItem, &updated, false); err != nil || !saved {
		t.Fatalf("creator media edit = %v, %v", saved, err)
	}
	newOwnerItem, err = repo.GetEditableItem(id, 2, false)
	if err != nil || newOwnerItem == nil || newOwnerItem.ApprovalState != models.ShopApprovalPending || newOwnerItem.OnSale != "false" {
		t.Fatalf("creator-edited item = %+v, %v", newOwnerItem, err)
	}
}

func TestSpecialItemLifecycleMySQL(t *testing.T) {
	if os.Getenv("VERTIGO_TEST_MYSQL") != "1" {
		t.Skip("set VERTIGO_TEST_MYSQL=1 to run the MySQL integration test")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net = os.Getenv("DB_USER"), os.Getenv("DB_PASS"), "tcp"
	cfg.Addr = os.Getenv("DB_HOST") + ":" + os.Getenv("DB_PORT")
	cfg.ParseTime = true
	cfg.MultiStatements = true
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	cfg.DBName = fmt.Sprintf("vertigo_special_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + cfg.DBName); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec("DROP DATABASE " + cfg.DBName); err != nil {
			t.Error(err)
		}
	}()
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, path := range []string{
		"../database/migrations/legacy/000_new_schema.sql",
		"../database/migrations/005_account_closures.sql",
		"../database/migrations/006_account_closure_moderation.sql",
		"../database/migrations/014_promo_codes.sql",
		"../database/migrations/015_trades.sql",
		"../database/migrations/016_special_copy_ownership.sql",
		"../database/migrations/017_shop_discord_announcements.sql",
		"../database/migrations/019_promo_code_limits.sql",
		"../database/migrations/021_shop_gifts.sql",
		"../database/migrations/022_economy_transactions.sql",
	} {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatalf("apply %s: %v", path, err)
		}
	}
	for _, query := range []string{
		`ALTER TABLE shopitem ADD COLUMN media_revision VARCHAR(64) NOT NULL DEFAULT ''`,
		`ALTER TABLE shopitem MODIFY id INT NOT NULL AUTO_INCREMENT`,
		`INSERT INTO users (id, username, displayname, mail, password, description, unikey, last_online, creation_date, hide_inventory, bucks)
		SELECT id, username, username, CONCAT(username, '@example.test'), '', '', username, NOW(), NOW() - INTERVAL 8 DAY, id = 2, IF(id IN (1, 4), 0, 100)
		FROM (SELECT 1 AS id, 'creator' AS username UNION ALL SELECT 2, 'private'
			UNION ALL SELECT 3, 'buyer' UNION ALL SELECT 4, 'poor'
			UNION ALL SELECT 5, 'other' UNION ALL SELECT 6, 'public') fixture`,
		`INSERT INTO shopitem (id, name, special, stock, original_stock) VALUES (1, 'Legacy', 'true', 2, 2)`,
		`INSERT INTO crate (iid, uid, bv) VALUES (1, 6, 'awarded')`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewShopRepository(db)
	t.Run("admin item edits", func(t *testing.T) {
		testAdminShopItemEdits(t, repo)
	})
	t.Run("clan item creation", func(t *testing.T) {
		testClanShopItemCreation(t, repo)
	})
	t.Run("shop item moderation", func(t *testing.T) {
		id, err := repo.Create(1, 0, "Announcement hat", "", "hat", 0, 0, "", 0, false, true)
		if err != nil {
			t.Fatal(err)
		}
		if announce, err := repo.UpdateApproval(id, models.ShopApprovalApproved, "", false); err != nil || !announce {
			t.Fatalf("approve item with a Discord request: announce = %v, err = %v", announce, err)
		}
		if announce, err := repo.UpdateApproval(id, models.ShopApprovalApproved, "", false); announce || !errors.Is(err, models.ErrShopReviewChanged) {
			t.Fatalf("approve item again: announce = %v, err = %v", announce, err)
		}
		if _, err := repo.UpdateApproval(id, models.ShopApprovalDeclined, "", false); !errors.Is(err, models.ErrShopReviewChanged) {
			t.Fatalf("reject approved item from the queue: %v", err)
		}
		if _, err := repo.UpdateApproval(id, models.ShopApprovalDeclined, "stale", true); !errors.Is(err, models.ErrShopReviewChanged) {
			t.Fatalf("decline item with a stale revision: %v", err)
		}
		if announce, err := repo.UpdateApproval(id, models.ShopApprovalDeclined, "", true); announce || err != nil {
			t.Fatalf("decline approved item: announce = %v, err = %v", announce, err)
		}
		item, err := repo.GetItemByID(id)
		if err != nil || item == nil || item.ApprovalState != models.ShopApprovalDeclined || item.OnSale != "false" {
			t.Fatalf("declined item = %+v, err = %v", item, err)
		}
	})
	updateCreatorItem := func(item *models.ShopItem, name, offSale string) (bool, error) {
		updated := *item
		updated.Name, updated.OffSale = name, offSale
		return repo.UpdateDetails(context.Background(), 1, item, &updated, false)
	}
	legacy, err := repo.GetSpecialCopies(1, 6)
	if err != nil || len(legacy) != 1 || legacy[0].Serial != 1 {
		t.Fatalf("legacy copy = %+v, %v", legacy, err)
	}
	var remaining int
	if err := db.QueryRow(`SELECT stock FROM shopitem WHERE id = 1`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("legacy stock = %d, %v", remaining, err)
	}

	itemID, err := repo.Create(1, 0, "Special shirt", "", "shirts", 10, 0, "", 2, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateApproval(itemID, models.ShopApprovalApproved, "", false); err != nil {
		t.Fatal(err)
	}
	item, err := repo.GetEditableItem(itemID, 1, false)
	if err != nil || item == nil || item.OffSale != "true" || item.ApprovalState != models.ShopApprovalApproved {
		t.Fatalf("approved offsale item = %+v, %v", item, err)
	}
	if _, err := repo.PurchaseItem(2, itemID, "vertices"); err == nil || err.Error() != "item is offsale" {
		t.Fatalf("purchase of approved offsale item: %v", err)
	}
	if saved, err := updateCreatorItem(item, item.Name, "false"); err != nil || !saved {
		t.Fatalf("put item on sale = %v, %v", saved, err)
	}
	if saved, err := updateCreatorItem(item, "Stale edit", "true"); err != nil || saved {
		t.Fatalf("stale edit after sale status changed = %v, %v", saved, err)
	}
	first, err := repo.PurchaseItem(2, itemID, "vertices")
	if err != nil || first == nil || first.Serial != 1 {
		t.Fatalf("first purchase = %+v, %v", first, err)
	}
	if err := repo.SetSpecialListing(2, itemID, 1, 50, 0); !errors.Is(err, models.ErrSpecialNotResellable) {
		t.Fatalf("listing before sellout: %v", err)
	}
	if _, err := repo.PurchaseItem(2, itemID, "vertices"); err == nil || err.Error() != "already owned" {
		t.Fatalf("duplicate primary purchase: %v", err)
	}
	type purchase struct {
		userID int
		crate  *models.Crate
		err    error
	}
	primary := make(chan purchase, 2)
	for _, userID := range []int{5, 6} {
		go func() {
			crate, err := repo.PurchaseItem(userID, itemID, "vertices")
			primary <- purchase{userID, crate, err}
		}()
	}
	winner, loser := <-primary, <-primary
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || winner.crate == nil || winner.crate.Serial != 2 || loser.err == nil || loser.err.Error() != "item is out of stock" {
		t.Fatalf("last primary stock: %+v, %+v", winner, loser)
	}
	if err := repo.SetSpecialListing(3, itemID, 1, 50, 0); !errors.Is(err, models.ErrSpecialNotOwner) {
		t.Fatalf("listing another user's serial: %v", err)
	}
	for _, update := range []struct {
		price   int
		version int64
	}{{50, 0}, {0, 1}, {50, 2}} {
		if err := repo.SetSpecialListing(2, itemID, 1, update.price, update.version); err != nil {
			t.Fatal(err)
		}
	}
	owners, err := repo.GetSpecialOwners(itemID, 10, 0)
	if err != nil || len(owners) != 1 || owners[0].UserID != winner.userID || owners[0].Serial != 2 {
		t.Fatalf("public owners = %+v, %v", owners, err)
	}
	listings, err := repo.GetSpecialListings(itemID, 2, 10, 0)
	if err != nil || len(listings) != 1 || listings[0].SellerID != 0 || listings[0].SellerName != "" || listings[0].Version != 3 || !listings[0].IsOwnListing {
		t.Fatalf("listings = %+v, %v", listings, err)
	}
	item, err = repo.GetEditableItem(itemID, 1, false)
	if err != nil || item == nil || !item.CanResell() {
		t.Fatalf("resellable item = %+v, %v", item, err)
	}
	if saved, err := updateCreatorItem(item, item.Name, "true"); err != nil || !saved {
		t.Fatalf("take item offsale = %v, %v", saved, err)
	}
	if _, err := repo.BuySpecialListing(3, itemID, 1, 3); !errors.Is(err, models.ErrSpecialNotResellable) {
		t.Fatalf("purchase of offsale resale listing: %v", err)
	}
	item, err = repo.GetEditableItem(itemID, 1, false)
	if err != nil || item == nil || item.OffSale != "true" || item.CanResell() {
		t.Fatalf("offsale item with listings = %+v, %v", item, err)
	}
	if saved, err := updateCreatorItem(item, item.Name, "false"); err != nil || !saved {
		t.Fatalf("put item back on sale = %v, %v", saved, err)
	}
	for _, attempt := range []struct {
		buyer   int
		version int64
		want    error
	}{
		{3, 1, models.ErrSpecialListingChanged},
		{2, 3, models.ErrSpecialOwnListing},
		{4, 3, models.ErrSpecialInsufficientFunds},
	} {
		if _, err := repo.BuySpecialListing(attempt.buyer, itemID, 1, attempt.version); !errors.Is(err, attempt.want) {
			t.Fatalf("buyer %d: got %v, want %v", attempt.buyer, err, attempt.want)
		}
	}
	if _, err := db.Exec(`INSERT INTO avatar (id, shirt) VALUES (2, ?)`, itemID); err != nil {
		t.Fatal(err)
	}
	resales := make(chan purchase, 2)
	for _, userID := range []int{3, winner.userID} {
		go func() {
			seller, err := repo.BuySpecialListing(userID, itemID, 1, 3)
			if err == nil && seller != 2 {
				err = fmt.Errorf("unexpected seller %d", seller)
			}
			resales <- purchase{userID: userID, err: err}
		}()
	}
	buyer, failed := <-resales, <-resales
	if buyer.err != nil {
		buyer, failed = failed, buyer
	}
	if buyer.err != nil || !errors.Is(failed.err, models.ErrSpecialListingChanged) {
		t.Fatalf("concurrent resale: %+v, %+v", buyer, failed)
	}
	if repo.HasItem(2, itemID) {
		t.Fatal("seller still owns the sold serial")
	}
	received, err := repo.GetSpecialCopies(itemID, buyer.userID)
	if err != nil || len(received) == 0 || received[0].Serial != 1 || received[0].Price != 0 {
		t.Fatalf("transferred copy = %+v, %v", received, err)
	}
	balances := map[int]int{1: 20, 2: 140, 4: 0, 3: 100, winner.userID: 90}
	balances[buyer.userID] -= 50
	for userID, want := range balances {
		var balance int
		if err := db.QueryRow(`SELECT bucks FROM users WHERE id = ?`, userID).Scan(&balance); err != nil || balance != want {
			t.Fatalf("user %d balance = %d, %v, want %d", userID, balance, err, want)
		}
	}
	var equipped int
	if err := db.QueryRow(`SELECT shirt FROM avatar WHERE id = 2`).Scan(&equipped); err != nil || equipped != 0 {
		t.Fatalf("seller's equipped shirt = %d, %v", equipped, err)
	}

	if buyer.userID == 3 {
		if err := repo.SetSpecialListing(3, itemID, 1, 10, received[0].Version); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.BuySpecialListing(winner.userID, itemID, 1, received[0].Version+1); err != nil {
			t.Fatalf("buying a second serial: %v", err)
		}
	}
	copies, err := repo.GetSpecialCopies(itemID, winner.userID)
	if err != nil || len(copies) != 2 || copies[0].Serial != 1 || copies[1].Serial != 2 {
		t.Fatalf("owner's copies = %+v, %v", copies, err)
	}
	if _, err := db.Exec(`INSERT INTO avatar (id, shirt) VALUES (?, ?)`, winner.userID, itemID); err != nil {
		t.Fatal(err)
	}
	trades := NewTradeRepository(repo)
	ctx := context.Background()
	_, _, tradable, _, err := trades.Inventory(ctx, winner.userID, 3)
	if err != nil || len(tradable) != 2 {
		t.Fatalf("tradable copies = %+v, %v", tradable, err)
	}
	offer, _, err := trades.Create(ctx, winner.userID, 3, models.TradeTerms{Give: []int{tradable[0].CrateID}}, 0, "trade-one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trades.Respond(ctx, offer, 3, "accept"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT shirt FROM avatar WHERE id = ?`, winner.userID).Scan(&equipped); err != nil || equipped != itemID {
		t.Fatalf("seller's equipped shirt after sending one copy = %d, %v", equipped, err)
	}
	offer, _, err = trades.Create(ctx, winner.userID, 3, models.TradeTerms{Give: []int{tradable[1].CrateID}}, 0, "trade-two")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trades.Respond(ctx, offer, 3, "accept"); err != nil {
		t.Fatalf("trading to a user who already owns a serial: %v", err)
	}
	copies, err = repo.GetSpecialCopies(itemID, 3)
	if err != nil || len(copies) != 2 || copies[0].Serial != 1 || copies[1].Serial != 2 {
		t.Fatalf("received copies = %+v, %v", copies, err)
	}
	if err := db.QueryRow(`SELECT shirt FROM avatar WHERE id = ?`, winner.userID).Scan(&equipped); err != nil || equipped != 0 {
		t.Fatalf("seller's equipped shirt after sending last copy = %d, %v", equipped, err)
	}
	offer, _, err = trades.Create(ctx, 3, winner.userID, models.TradeTerms{
		Give: []int{tradable[0].CrateID, tradable[1].CrateID},
	}, 0, "trade-both")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trades.Respond(ctx, offer, winner.userID, "accept"); err != nil {
		t.Fatalf("trading both serials in one offer: %v", err)
	}
	_, _, returned, _, err := trades.Inventory(ctx, winner.userID, 3)
	if err != nil || len(returned) != 2 || returned[0].CrateID != tradable[0].CrateID || returned[1].CrateID != tradable[1].CrateID {
		t.Fatalf("returned copies = %+v, %v", returned, err)
	}
	t.Run("gifts", func(t *testing.T) { testShopGifts(t, repo) })
	t.Run("admin economy", func(t *testing.T) { testAdminEconomy(t, repo) })
	t.Run("account age limits", func(t *testing.T) {
		setAge := func(hours int) {
			t.Helper()
			if _, err := db.Exec(`UPDATE users SET creation_date = NOW() - INTERVAL ? HOUR WHERE id = 3`, hours); err != nil {
				t.Fatal(err)
			}
		}

		if err := repo.CreatePromoCode(ctx, 1, models.PromoCode{Code: "AGE", Vertices: 1, MaxUses: 1}); err != nil {
			t.Fatal(err)
		}
		setAge(71)
		if _, err := repo.RedeemPromoCode(ctx, 3, "AGE"); !errors.Is(err, models.ErrPromoAccountAge) {
			t.Fatalf("redeem before 3 days: %v", err)
		}
		setAge(72)
		if _, err := repo.RedeemPromoCode(ctx, 3, "AGE"); err != nil {
			t.Fatalf("redeem at 3 days: %v", err)
		}

		terms := models.TradeTerms{Give: []int{returned[1].CrateID}}
		setAge(167)
		if trades.CanTrade(ctx, winner.userID, 3) {
			t.Fatal("account under 7 days can trade")
		}
		if _, _, err := trades.Create(ctx, winner.userID, 3, terms, 0, "age-trade"); !errors.Is(err, models.ErrTradeAccountAge) {
			t.Fatalf("create offer to account under 7 days: %v", err)
		}
		reverse := models.TradeTerms{Receive: terms.Give}
		if _, _, err := trades.Create(ctx, 3, winner.userID, reverse, 0, "age-trade"); !errors.Is(err, models.ErrTradeAccountAge) {
			t.Fatalf("create offer from account under 7 days: %v", err)
		}

		setAge(168)
		if !trades.CanTrade(ctx, winner.userID, 3) {
			t.Fatal("account at 7 days cannot trade")
		}
		id, _, err := trades.Create(ctx, winner.userID, 3, terms, 0, "age-trade")
		if err != nil {
			t.Fatalf("create offer at 7 days: %v", err)
		}
		setAge(167)
		if _, err := trades.Respond(ctx, id, 3, "accept"); !errors.Is(err, models.ErrTradeAccountAge) {
			t.Fatalf("accept existing offer before 7 days: %v", err)
		}
		setAge(168)
		if _, err := trades.Respond(ctx, id, 3, "accept"); err != nil {
			t.Fatalf("accept existing offer at 7 days: %v", err)
		}
	})
	t.Run("offers with Vertices", func(t *testing.T) {
		give := []int{returned[0].CrateID}
		receive := []int{returned[1].CrateID}
		for _, invalid := range []models.TradeTerms{
			{GiveVertices: 1},
			{Give: give, ReceiveVertices: 1},
			{Receive: receive, GiveVertices: 1},
		} {
			if _, _, err := trades.Create(ctx, winner.userID, 3, invalid, 0, "invalid-vertices"); !errors.Is(err, models.ErrTradeVertices) {
				t.Fatalf("create offer with terms %+v: %v", invalid, err)
			}
		}

		legacyID, _, err := trades.Create(ctx, winner.userID, 3, models.TradeTerms{Give: give}, 0, "legacy-vertices")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE trade_offers SET receiver_vertices = 1 WHERE id = ?`, legacyID); err != nil {
			t.Fatal(err)
		}
		if _, err := trades.Respond(ctx, legacyID, 3, "accept"); !errors.Is(err, models.ErrTradeVertices) {
			t.Fatalf("accept existing offer with a Special on one side and Vertices: %v", err)
		}

		id, _, err := trades.Create(ctx, winner.userID, 3, models.TradeTerms{
			Give: give, Receive: receive, ReceiveVertices: 1,
		}, 0, "valid-vertices")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := trades.Respond(ctx, id, 3, "accept"); err != nil {
			t.Fatalf("accept offer with Specials on both sides and Vertices: %v", err)
		}
	})
}
