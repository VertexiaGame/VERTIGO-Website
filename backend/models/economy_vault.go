package models

import "database/sql"

type VaultedSpecial struct {
	ID             int
	Name           string
	Type           string
	OriginalSupply int
	ArchivedCopies int
	Vaulted        bool
	Released       bool
}

type VaultedCopy struct {
	CrateID  int
	Serial   sql.NullInt64
	OwnerID  int
	Username string
}
