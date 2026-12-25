package models

import (
	"encoding/hex"
	"strings"
)

const legacyDefaultNameColor = "7423CB"

func NormalizeUsernameColor(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}
	value = strings.TrimPrefix(value, "#")
	if len(value) != 6 {
		return "", false
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", false
	}
	return strings.ToLower(value), true
}

func UsernameColorFromStorage(value string) string {
	if value == legacyDefaultNameColor {
		return ""
	}
	color, ok := NormalizeUsernameColor(value)
	if !ok || color == "" {
		return ""
	}
	return "#" + color
}
