package analytics

import (
	"fmt"
	"math"
	"math/big"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
)

// rows wraps a query result with typed getters by column name.
type rows struct {
	*duck.Result
	idx map[string]int
}

func wrap(r *duck.Result) rows {
	idx := make(map[string]int, len(r.Columns))
	for i, c := range r.Columns {
		idx[c] = i
	}
	return rows{r, idx}
}

func (r rows) val(i int, col string) any {
	j, ok := r.idx[col]
	if !ok {
		panic("analytics: no column " + col)
	}
	return r.Rows[i][j]
}

func (r rows) str(i int, col string) string {
	switch v := r.val(i, col).(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func (r rows) i64(i int, col string) int64 { return toInt(r.val(i, col)) }

func (r rows) f64(i int, col string) float64 {
	switch v := r.val(i, col).(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	default:
		return float64(toInt(v))
	}
}

func (r rows) boolean(i int, col string) bool {
	b, _ := r.val(i, col).(bool)
	return b
}

func (r rows) ts(i int, col string) time.Time {
	t, _ := r.val(i, col).(time.Time)
	return t
}

func (r rows) strs(i int, col string) []string {
	l, _ := r.val(i, col).([]any)
	out := make([]string, 0, len(l))
	for _, v := range l {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (r rows) i64s(i int, col string) []int64 {
	l, _ := r.val(i, col).([]any)
	out := make([]int64, 0, len(l))
	for _, v := range l {
		out = append(out, toInt(v))
	}
	return out
}

func toInt(v any) int64 {
	switch v := v.(type) {
	case int64:
		return v
	case int32:
		return int64(v)
	case int16:
		return int64(v)
	case int8:
		return int64(v)
	case int:
		return int64(v)
	case uint64:
		return int64(v)
	case uint32:
		return int64(v)
	case float64:
		return int64(math.Round(v))
	case *big.Int:
		if v.IsInt64() {
			return v.Int64()
		}
		return math.MaxInt64
	default:
		return 0
	}
}

// JSONValue converts a driver value to something encoding/json writes
// sensibly (HUGEINT sums, byte slices, nested lists and maps).
func JSONValue(v any) any {
	switch v := v.(type) {
	case *big.Int:
		if v.IsInt64() {
			return v.Int64()
		}
		f, _ := new(big.Float).SetInt(v).Float64()
		return f
	case []byte:
		return string(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		return v
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = JSONValue(x)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = JSONValue(x)
		}
		return out
	case nil, bool, string, int64, int32, int16, int8, int, uint64, uint32, float32, time.Time:
		return v
	default:
		return fmt.Sprint(v)
	}
}
