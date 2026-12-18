package models

import (
	"errors"
	"time"
)

const TradeSlots = 6

var (
	ErrTradeUnavailable = errors.New("Trading is temporarily unavailable.")
	ErrTradeNotFound    = errors.New("Trade not found.")
	ErrTradePrivate     = errors.New("Trading is unavailable between these accounts.")
	ErrTradeAccountAge  = errors.New("Both accounts must be at least 7 days old to trade.")
	ErrTradeTerms       = errors.New("Choose up to six Specials per side and enter whole amounts of Vertices.")
	ErrTradeEmpty       = errors.New("Choose at least one Special to include in the offer.")
	ErrTradeVertices    = errors.New("Both sides must include at least one Special when trading Vertices.")
	ErrTradeCopy        = errors.New("One or more Specials in this offer are no longer available.")
	ErrTradeFunds       = errors.New("One side does not have enough Vertices for this offer.")
	ErrTradeBalance     = errors.New("This trade would exceed one side's Vertices balance limit.")
	ErrTradeClosed      = errors.New("This offer is no longer open.")
)

type TradeParty struct {
	ID          int
	Username    string
	DisplayName string
	Vertices    int64
}

type TradeItem struct {
	CrateID, ItemID, Serial int
	Name, Type              string
	Version                 int64
}

type TradeTerms struct {
	Give, Receive   []int
	GiveVertices    int64
	ReceiveVertices int64
}

func ValidateTradeContents(giveItems, receiveItems int, hasVertices bool) error {
	if hasVertices && (giveItems == 0 || receiveItems == 0) {
		return ErrTradeVertices
	}
	if giveItems == 0 && receiveItems == 0 {
		return ErrTradeEmpty
	}
	return nil
}

type TradeOffer struct {
	ID, CounterOf, CounterID int64
	Sender, Receiver         TradeParty
	SenderItems              []TradeItem
	ReceiverItems            []TradeItem
	State                    string
	CreatedAt, ExpiresAt     time.Time
}

func (t TradeOffer) StateLabel() string {
	switch t.State {
	case "pending":
		return "Pending"
	case "completed":
		return "Completed"
	case "declined":
		return "Declined"
	case "cancelled":
		return "Cancelled"
	case "countered":
		return "Countered"
	case "expired":
		return "Expired"
	default:
		return "Unavailable"
	}
}
