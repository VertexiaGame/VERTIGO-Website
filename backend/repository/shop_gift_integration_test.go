package repository

import (
	"context"
	"errors"
	"testing"

	"vertexia-frontend/backend/models"
)

func testShopGifts(t *testing.T, repo *ShopRepository) {
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := repo.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO clans (id, name, slug, owner_id) VALUES (50, 'Gift Clan', 'gift-clan', 2)`)
	exec(`INSERT INTO clan_roles (id, clan_id, name, permissions) VALUES (50, 50, 'Gift Manager', ?)`, models.ClanPermissionManageItems)
	exec(`INSERT INTO clan_members (id, clan_id, user_id, role_id) VALUES (50, 50, 3, 50)`)
	create := func(creatorID, clanID, stock int, name string) int {
		t.Helper()
		id, err := repo.Create(creatorID, clanID, name, "", "shirts", 50, 0, "", stock, true, false)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	approve := func(id int) {
		t.Helper()
		if _, err := repo.UpdateApproval(id, models.ShopApprovalApproved, "", false); err != nil {
			t.Fatal(err)
		}
	}
	gift := func(item, sender int, recipient string, want error) {
		t.Helper()
		if _, err := repo.GiftItem(ctx, item, sender, recipient); !errors.Is(err, want) {
			t.Fatalf("gift to %s: got %v, want %v", recipient, err, want)
		}
	}
	regular := create(1, 0, 0, "Gift shirt")
	gift(regular, 1, "private", models.ErrGiftItemUnavailable)
	approve(regular)
	gift(regular, 3, "private", models.ErrGiftPermission)
	gift(regular, 1, "creator", models.ErrGiftSelf)
	gift(regular, 1, "nobody", models.ErrGiftRecipient)
	gift(regular, 1, "private", nil)
	gift(regular, 1, "private", models.ErrGiftAlreadyOwned)
	if !repo.HasItem(2, regular) {
		t.Fatal("recipient did not receive an inventory copy")
	}

	clanItem := create(2, 50, 0, "Clan gift")
	approve(clanItem)
	gift(clanItem, 1, "private", models.ErrGiftPermission)
	gift(clanItem, 3, "private", nil)
	exec(`UPDATE clan_roles SET permissions = 0 WHERE id = 50`)
	gift(clanItem, 3, "public", models.ErrGiftPermission)

	recent, err := repo.ReceivedGifts(ctx, 2, 0, 1)
	if err != nil || len(recent) != 1 || recent[0].ItemID != clanItem || recent[0].SenderName != "buyer" {
		t.Fatalf("newest gift = %+v, %v", recent, err)
	}
	exec(`UPDATE shopitem SET approval_state = 'declined' WHERE id = ?`, regular)
	older, err := repo.ReceivedGifts(ctx, 2, recent[0].ID, 1)
	if err != nil || len(older) != 1 || older[0].ItemID != regular || older[0].ItemName != "" || older[0].ItemType != "" {
		t.Fatalf("older gift after moderation = %+v, %v", older, err)
	}
	other, err := repo.ReceivedGifts(ctx, 3, 0, 12)
	if err != nil || len(other) != 0 {
		t.Fatalf("another user's inbox = %+v, %v", other, err)
	}

	special := create(1, 0, 1, "One serial")
	approve(special)
	results := make(chan error, 2)
	for _, recipient := range []string{"private", "public"} {
		go func() {
			_, err := repo.GiftItem(ctx, special, 1, recipient)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, models.ErrGiftItemUnavailable) {
		t.Fatalf("concurrent gifts for one serial = %v, %v", first, second)
	}
	var receiver, serial, stock int
	err = repo.db.QueryRow(`
		SELECT g.recipient_id, sc.serial, s.stock
		FROM shop_gifts g JOIN shopitem s ON s.id = g.item_id
		JOIN crate c ON c.iid = g.item_id AND c.uid = g.recipient_id
		JOIN shop_special_copies sc ON sc.crate_id = c.id AND sc.serial = g.serial
		WHERE g.item_id = ?`, special).Scan(&receiver, &serial, &stock)
	if err != nil || serial != 1 || stock != 0 {
		t.Fatalf("gifted serial = %d, stock = %d, err = %v", serial, stock, err)
	}
	exec(`DELETE FROM crate WHERE iid = ? AND uid = ?`, special, receiver)
	history, err := repo.ReceivedGifts(ctx, receiver, 0, 1)
	if err != nil || len(history) != 1 || history[0].ItemID != special || history[0].Serial != 1 {
		t.Fatalf("gift history after inventory copy is removed = %+v, %v", history, err)
	}
}
