package handlers

import "strings"

var plainStaticPrefixes = []string{"/static/css/", "/static/js/", "/static/branding/", "/static/useful/", "/static/event/"}

func IsPlainStaticAsset(path string) bool {
	if strings.ContainsAny(path, "%\\") || strings.Contains(path, "..") {
		return false
	}
	for _, prefix := range plainStaticPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
