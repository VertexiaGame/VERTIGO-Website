package models

import "errors"

var (
	ErrPromoCodeFormat      = errors.New("Use up to 40 letters, numbers, dashes, or underscores.")
	ErrPromoCodeTaken       = errors.New("That promo code already exists.")
	ErrPromoCodeNotFound    = errors.New("Invalid promo code.")
	ErrPromoCodeRedeemed    = errors.New("You already redeemed this code.")
	ErrPromoAccountAge      = errors.New("Your account must be at least 3 days old to redeem promo codes.")
	ErrPromoCodeExpired     = errors.New("This promo code has expired.")
	ErrPromoCodeExhausted   = errors.New("This promo code has reached its redemption limit.")
	ErrPromoMaxUses         = errors.New("Enter a positive whole number for maximum redemptions.")
	ErrPromoEndDate         = errors.New("Enter a valid end date.")
	ErrPromoItemUnavailable = errors.New("This item is unavailable.")
	ErrPromoItemOwned       = errors.New("You already own this item.")
	ErrPromoReward          = errors.New("Choose either a shop item or a currency reward.")
	ErrPromoBalanceLimit    = errors.New("This reward would exceed your balance limit.")
)

type PromoCode struct {
	ID       int
	Code     string
	ItemID   int
	ItemName string
	Vertices int
	Tickets  int
	MaxUses  int
	EndDate  string
	Claims   int64
}
