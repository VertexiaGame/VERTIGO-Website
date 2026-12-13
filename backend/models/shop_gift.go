package models

import (
	"errors"
	"time"
)

var (
	ErrGiftItemUnavailable = errors.New("This item is unavailable for gifting.")
	ErrGiftPermission      = errors.New("You can't gift this item.")
	ErrGiftRecipient       = errors.New("That user is unavailable.")
	ErrGiftSelf            = errors.New("You can't send yourself a gift.")
	ErrGiftAlreadyOwned    = errors.New("That user already owns this item.")
)

type ShopGift struct {
	ID                             int64
	SenderID, ItemID, Serial       int
	SenderName, ItemName, ItemType string
	ReceivedAt                     time.Time
}

func (s *ShopItem) CanBeGifted() bool {
	return !s.Legacy && s.Deleted == 0 && s.ApprovalState == ShopApprovalApproved &&
		!(s.OriginalStock > 0 && s.Stock <= 0) && !(s.IsSpecial() && s.OriginalStock <= 0)
}
