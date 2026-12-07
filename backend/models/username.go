package models

import (
	"errors"
	"regexp"
)

var usernameCharacters = regexp.MustCompile(`^[A-Za-z0-9]+$`)

func ValidateUsername(username string) error {
	if len(username) < 3 || len(username) > 25 {
		return errors.New("Username must be between 3 and 25 characters")
	}
	if !usernameCharacters.MatchString(username) {
		return errors.New("Username can only contain alphanumeric characters")
	}
	return nil
}
