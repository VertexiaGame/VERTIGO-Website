package models

type EconomyResetTotals struct {
	Vertices         int64
	Tickets          int64
	Specials         int64
	TicketsPerVertex int
}

type EconomyResetSummary struct {
	Vertices      int64   `json:"vertices,string"`
	Tickets       int64   `json:"tickets,string"`
	Specials      int64   `json:"specials,string"`
	OwnedSpecials int64   `json:"ownedSpecials,string"`
	CurrencyShare float64 `json:"currencyShare"`
}
