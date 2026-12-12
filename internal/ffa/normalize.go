package ffa

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Normalize makes centre names comparable across the table, the embedded JSON
// and config.json. Keep in sync with normalizeName in site/lib.js.
func Normalize(name string) string {
	name = strings.ReplaceAll(norm.NFC.String(name), "’", "'")
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}
