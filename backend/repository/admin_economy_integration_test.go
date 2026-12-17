package repository

import (
	"context"
	"errors"
	"testing"

	"vertexia-frontend/backend/models"
)

func testAdminEconomy(t *testing.T, shop *ShopRepository) {
	ctx := context.Background()
	users := NewUserRepository(shop.db)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := shop.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, username, displayname, mail, password, description, unikey, last_online, creation_date, bucks, bits)
		VALUES (100, 'econcreator', 'Creator', 'creator@economy.test', '', '', 'econcreator', NOW(), NOW(), 0, 0),
		       (101, 'econbuyer', 'Buyer', 'buyer@economy.test', '', '', 'econbuyer', NOW(), NOW(), 1000, 250),
		       (102, 'econreseller', 'Owner', 'owner@economy.test', '', '', 'econreseller', NOW(), NOW(), 900, 5000),
		       (103, 'econclosed', 'Closed', 'closed@economy.test', '', '', 'econclosed', NOW(), NOW(), 50000, 50000)`)
	exec(`INSERT INTO account_closures (user_id, closed_at) VALUES (103, UTC_TIMESTAMP(6))`)
	before, err := users.AdminEconomy(ctx, 10, 7, 1)
	if err != nil || !before.MarketTracking || len(before.Leaders) < 2 || before.Leaders[0].UserID != 102 ||
		before.Leaders[0].Balance != 14000 || before.Leaders[1].UserID != 101 || before.Vertices >= 50000 {
		t.Fatalf("wallet overview = %+v, %v", before, err)
	}

	itemID, err := shop.Create(100, 0, "Economy test special", "", "hat", 11, 0, "", 1, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shop.UpdateApproval(itemID, models.ShopApprovalApproved, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := shop.PurchaseItem(101, itemID, models.BoughtViaVertices); err != nil {
		t.Fatal(err)
	}
	if _, err := shop.PurchaseItem(102, itemID, models.BoughtViaVertices); err == nil {
		t.Fatal("purchased a sold-out item")
	}
	copies, err := shop.GetSpecialCopies(itemID, 101)
	if err != nil || len(copies) != 1 {
		t.Fatalf("purchased copy = %+v, %v", copies, err)
	}
	if err := shop.SetSpecialListing(101, itemID, 1, 15, copies[0].Version); err != nil {
		t.Fatal(err)
	}
	if _, err := shop.BuySpecialListing(102, itemID, 1, copies[0].Version+1); err != nil {
		t.Fatal(err)
	}
	if err := users.ExchangeCurrency(ctx, 102, -2, 20); err != nil {
		t.Fatal(err)
	}
	if err := users.ExchangeCurrency(ctx, 102, -10000, 100000); !errors.Is(err, ErrInsufficientCurrency) {
		t.Fatalf("invalid exchange = %v", err)
	}
	exec(`INSERT INTO promo_codes (id, code, tickets) VALUES (100, 'econ-test', 30)`)
	exec(`INSERT INTO promo_code_redemptions (promo_code_id, user_id) VALUES (100, 102)`)
	exec(`INSERT INTO economy_transactions (kind, actor_id, vertices, tickets, created_at)
		VALUES ('exchange', 103, 1, -10, NOW() - INTERVAL 9 DAY)`)

	recent, err := users.AdminEconomy(ctx, 10, 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"purchase", "resale", "exchange", "redemption"} {
		if got := recent.Activity[kind].Count - before.Activity[kind].Count; got != 1 {
			t.Errorf("%s count increased by %d, want 1", kind, got)
		}
	}
	itemEvents := map[string]models.EconomyTransaction{}
	for _, event := range recent.Transactions {
		if event.ItemID == itemID {
			itemEvents[event.Kind] = event
		}
	}
	if purchase := itemEvents["purchase"]; purchase.Actor.ID != 101 || purchase.Vertices != 11 || purchase.Serial != 1 {
		t.Errorf("purchase after resale = %+v", purchase)
	}
	if resale := itemEvents["resale"]; resale.Actor.ID != 102 || resale.Counterparty.ID != 101 || resale.Vertices != 15 || resale.Serial != 1 {
		t.Errorf("resale = %+v", resale)
	}
	older, err := users.AdminEconomy(ctx, 10, 30, 2)
	if err != nil || older.Activity["exchange"].Count != recent.Activity["exchange"].Count+1 || len(older.Transactions) == 0 {
		t.Fatalf("30-day exchange counts = %+v, %v", older.Activity, err)
	}
	last := older.Transactions[len(older.Transactions)-1]
	if last.Kind != "exchange" || last.Actor.ID != 0 || last.Vertices != 1 || last.Tickets != -10 {
		t.Fatalf("old exchange with closed account = %+v", last)
	}

	exec(`RENAME TABLE economy_transactions TO economy_transactions_saved`)
	defer exec(`RENAME TABLE economy_transactions_saved TO economy_transactions`)
	legacy, err := users.AdminEconomy(ctx, 10, 7, 1)
	if err != nil || legacy.MarketTracking || legacy.Activity["exchange"].Count != 0 ||
		legacy.Activity["redemption"].Count != recent.Activity["redemption"].Count {
		t.Fatalf("overview before tracking migration = %+v, %v", legacy, err)
	}
	if err := users.ExchangeCurrency(ctx, 102, -1, 10); err != nil {
		t.Fatalf("exchange before tracking migration = %v", err)
	}
}
