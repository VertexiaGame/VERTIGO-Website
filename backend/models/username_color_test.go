package models

import "testing"

func TestUsernameColorNormalization(t *testing.T) {
	for _, tt := range []struct {
		input, want string
		valid       bool
	}{
		{"", "", true},
		{" #F3b700 ", "f3b700", true},
		{"7423CB", "7423cb", true},
		{"#abc", "", false},
		{"##7423CB", "", false},
		{"#00000000", "", false},
		{"red; color: black", "", false},
	} {
		got, ok := NormalizeUsernameColor(tt.input)
		if got != tt.want || ok != tt.valid {
			t.Errorf("NormalizeUsernameColor(%q) = %q, %t; want %q, %t", tt.input, got, ok, tt.want, tt.valid)
		}
	}
}

func TestUsernameColorStorage(t *testing.T) {
	for input, want := range map[string]string{
		"": "", "7423CB": "", "7423cb": "#7423cb", "F3B700": "#f3b700", "purple": "",
	} {
		if got := UsernameColorFromStorage(input); got != want {
			t.Errorf("UsernameColorFromStorage(%q) = %q; want %q", input, got, want)
		}
	}
}
