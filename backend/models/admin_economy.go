package models

import "time"

const (
	EconomyPurchase = "purchase"
	EconomyResale   = "resale"
	EconomyExchange = "exchange"
)

type AdminEconomy struct {
	Vertices, Tickets, FundedWallets int64
	TicketsPerVertex, Days           int
	MarketTracking                   bool
	Leaders                          []CurrencyLeader
	Activity                         map[string]EconomyActivityTotal
	Transactions                     []EconomyTransaction
	Page, Pages                      int
}

type EconomyActivityTotal struct {
	Count, Vertices, Tickets int64
}

type EconomyParty struct {
	ID       int
	Username string
}

type EconomyTransaction struct {
	Kind                 string
	Actor, Counterparty  EconomyParty
	ItemID, Serial       int
	ItemName             string
	Vertices, Tickets    int64
	CounterpartyVertices int64
	CreatedAt            time.Time
}

func (t EconomyTransaction) Label() string {
	switch t.Kind {
	case EconomyPurchase:
		return "Shop purchase"
	case EconomyResale:
		return "Special resale"
	case EconomyExchange:
		return "Currency exchange"
	case "trade":
		return "Trade"
	case "gift":
		return "Gift"
	case "redemption":
		return "Promo redemption"
	}
	return t.Kind
}
