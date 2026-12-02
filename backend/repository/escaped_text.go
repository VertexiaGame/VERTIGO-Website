package repository

import (
	"fmt"
	"strings"
)

var storedHTMLEntities = strings.NewReplacer(
	"&amp;", "&",
	"&lt;", "<",
	"&gt;", ">",
	"&#34;", "\"",
	"&#39;", "'",
)

type escapedText string

func (s *escapedText) Scan(value any) error {
	var text string
	switch value := value.(type) {
	case string:
		text = value
	case []byte:
		text = string(value)
	default:
		return fmt.Errorf("cannot scan %T into escaped text", value)
	}
	*s = escapedText(storedHTMLEntities.Replace(text))
	return nil
}
