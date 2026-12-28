package analytics

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// SQLText returns q with its $1..$N placeholders replaced by args as SQL
// literals, so the query behind an analytics section can be opened and
// run as-is in the SQL tab.
func SQLText(q string, args ...any) string {
	// In one pass, so a "$1" typed into a filter is not replaced in turn.
	q = placeholder.ReplaceAllStringFunc(q, func(p string) string {
		if i, _ := strconv.Atoi(p[1:]); i >= 1 && i <= len(args) {
			return literal(args[i-1])
		}
		return p
	})
	return strings.TrimSpace(q)
}

var placeholder = regexp.MustCompile(`\$\d+`)

func literal(v any) string {
	switch v := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(v, "'", "''") + "'"
	case time.Time:
		return "TIMESTAMP '" + v.UTC().Format("2006-01-02 15:04:05.999999") + "'"
	case bool:
		return strings.ToUpper(strconv.FormatBool(v))
	default:
		return fmt.Sprint(v)
	}
}
