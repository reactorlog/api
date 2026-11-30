package textarray

import (
	"database/sql/driver"
	"strings"
)

// TextArray is a Postgres text[] literal. database/sql accepts it because
// Value returns text. The statement casts that text to text[].
type TextArray []string

func (a TextArray) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, value := range a {
		if i > 0 {
			b.WriteByte(',')
		}
		writeQuoted(&b, value)
	}
	b.WriteByte('}')
	return b.String(), nil
}

func writeQuoted(b *strings.Builder, value string) {
	b.WriteByte('"')
	for _, r := range value {
		if r == '\\' || r == '"' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
}
