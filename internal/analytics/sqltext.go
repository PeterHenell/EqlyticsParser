package analytics

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// SQLText returns q with its $1..$N placeholders replaced by args as SQL
// literals, so the query behind an analytics section can be opened and
// run as-is in the SQL tab.
func SQLText(q string, args ...any) string {
	for i := len(args); i >= 1; i-- { // $10 before $1
		q = strings.ReplaceAll(q, "$"+strconv.Itoa(i), literal(args[i-1]))
	}
	return strings.TrimSpace(q)
}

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
