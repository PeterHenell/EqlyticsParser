package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// LootFilter narrows the loot page. Empty fields match everything; dates
// are YYYY-MM-DD in log time and inclusive.
type LootFilter struct {
	Character string
	Server    string
	From      string
	To        string
	// Search matches items holding every word, in any order and case.
	Search string
	// Everyone includes items other players looted (live logs name them);
	// otherwise only the log owner's.
	Everyone bool
}

// LootTotals sums the loot matching a filter. Money is in copper.
type LootTotals struct {
	Items         int64 `json:"items"`
	DifferentItem int64 `json:"different_items"`
	Sold          int64 `json:"sold"`       // items sold from the loot window
	SoldValue     int64 `json:"sold_value"` // what those gave
	Looted        int64 `json:"money_looted"`
	Merchants     int64 `json:"merchants"` // sold to merchants
	Other         int64 `json:"other"`     // e.g. quest rewards
}

// LootedItem is one item name with how often and when it was looted.
type LootedItem struct {
	Item      string    `json:"item"`
	Count     int64     `json:"count"`
	First     time.Time `json:"first"`
	Last      time.Time `json:"last"`
	Kept      int64     `json:"kept"`
	Sold      int64     `json:"sold"`
	SoldValue int64     `json:"sold_value"`
	BestPrice int64     `json:"best_price"`
}

// LootEvent is one looted item.
type LootEvent struct {
	LogID  string    `json:"log_id"`
	LineNo int64     `json:"line_no"`
	TS     time.Time `json:"ts"`
	Item   string    `json:"item"`
	Qty    int64     `json:"qty"`
	Looter string    `json:"looter"`
	From   string    `json:"from,omitempty"`
	// Fate is where the item went: looted (the log does not say more),
	// inventory, bank, sold or destroyed.
	Fate   string `json:"fate"`
	Copper int64  `json:"copper"` // when sold
}

// MoneyEvent is money received at once.
type MoneyEvent struct {
	LogID  string    `json:"log_id"`
	LineNo int64     `json:"line_no"`
	TS     time.Time `json:"ts"`
	Kind   string    `json:"kind"` // corpse, split, received
	Copper int64     `json:"copper"`
}

// MoneyDay is one day's income in copper.
type MoneyDay struct {
	Date      string `json:"date"`
	Looted    int64  `json:"looted"`
	SoldLoot  int64  `json:"sold_loot"`
	Merchants int64  `json:"merchants"`
	Other     int64  `json:"other"`
}

// Loot is everything the loot page shows.
type Loot struct {
	Totals LootTotals   `json:"totals"`
	Items  []LootedItem `json:"items"`  // most looted first
	Recent []LootEvent  `json:"recent"` // newest first
	// The money sections ignore the item search.
	MoneyRecent []MoneyEvent `json:"money_recent"` // newest first
	MoneyTop    []MoneyEvent `json:"money_top"`    // biggest first
	MoneyDays   []MoneyDay   `json:"money_days"`
	// HasLoot tells whether anything is stored at all, whatever the filter.
	HasLoot bool `json:"has_loot"`
	// Queries holds the SQL behind each section, for the SQL tab. Keys:
	// totals, money_total, items, recent, money_recent, money_top, money_days.
	Queries map[string]string `json:"queries"`
}

// Row caps of the loot page's lists.
const (
	maxLootItems  = 5000
	maxLootRecent = 1000
	maxMoneyRows  = 100
)

// lootWhere filters events e. Copies made by rename and merge repeat the
// rows of the encounters they came from, so they are left out.
const lootWhere = `NOT starts_with(e.log_id, '` + parquet.CopyPrefix + `')
  AND ($1 = '' OR e.character = $1) AND ($2 = '' OR e.server = $2)
  AND e.ts::DATE >= coalesce(try_cast($3 AS DATE), DATE '0001-01-01')
  AND e.ts::DATE <= coalesce(try_cast($4 AS DATE), DATE '9999-12-31')`

// itemWhere adds the item filters. The game writes both ' and ` in names,
// so a search with either finds both.
const itemWhere = lootWhere + `
  AND ($5 OR e.source_is_self)
  AND len(list_filter(string_split(replace(lower($6), '` + "`" + `', ''''), ' '),
    lambda w: NOT contains(replace(lower(e.item), '` + "`" + `', ''''), w))) = 0`

const (
	lootTotalsSQL = `SELECT
  coalesce(sum(e.item_qty) FILTER (e.event_type = 'loot'), 0)::BIGINT AS items,
  count(DISTINCT e.item) FILTER (e.event_type = 'loot') AS different_items,
  coalesce(sum(e.item_qty) FILTER (e.event_type = 'loot' AND e.verb = 'sold'), 0)::BIGINT AS sold,
  coalesce(sum(e.amount) FILTER (e.event_type = 'loot' AND e.verb = 'sold'), 0)::BIGINT AS sold_copper,
  coalesce(sum(e.amount) FILTER (e.event_type = 'sold'), 0)::BIGINT AS merchant_copper
FROM events e
WHERE e.event_type IN ('loot', 'sold') AND ` + itemWhere

	lootItemsSQL = `SELECT e.item, sum(e.item_qty)::BIGINT AS times_looted, min(e.ts) AS first_looted, max(e.ts) AS last_looted,
  coalesce(sum(e.item_qty) FILTER (coalesce(e.verb, '') NOT IN ('sold', 'destroyed')), 0)::BIGINT AS kept,
  coalesce(sum(e.item_qty) FILTER (e.verb = 'sold'), 0)::BIGINT AS sold,
  coalesce(sum(e.amount) FILTER (e.verb = 'sold'), 0)::BIGINT AS sold_copper,
  coalesce(max(e.amount) FILTER (e.verb = 'sold'), 0)::BIGINT AS best_price_copper
FROM events e
WHERE e.event_type = 'loot' AND ` + itemWhere + `
GROUP BY e.item ORDER BY times_looted DESC, last_looted DESC, e.item`

	lootRecentSQL = `SELECT e.ts, e.item, e.item_qty, coalesce(nullif(e.verb, ''), 'looted') AS went_to, e.amount AS sold_copper,
  e.source AS looter, e.target AS looted_from, e.log_id, e.line_no
FROM events e
WHERE e.event_type = 'loot' AND ` + itemWhere + `
ORDER BY e.ts DESC, e.line_no DESC`

	moneySQL = `SELECT e.ts, e.verb AS kind, e.amount AS copper, e.log_id, e.line_no
FROM events e
WHERE e.event_type = 'money' AND `

	moneyTotalSQL = `SELECT coalesce(sum(e.amount) FILTER (e.verb IN ('corpse', 'split')), 0)::BIGINT AS looted_copper,
  coalesce(sum(e.amount) FILTER (e.verb NOT IN ('corpse', 'split')), 0)::BIGINT AS other_copper
FROM events e
WHERE e.event_type = 'money' AND ` + lootWhere

	moneyDaysSQL = `SELECT strftime(e.ts, '%Y-%m-%d') AS day,
  coalesce(sum(e.amount) FILTER (e.event_type = 'money' AND e.verb IN ('corpse', 'split')), 0)::BIGINT AS looted_copper,
  coalesce(sum(e.amount) FILTER (e.event_type = 'loot'), 0)::BIGINT AS sold_loot_copper,
  coalesce(sum(e.amount) FILTER (e.event_type = 'sold'), 0)::BIGINT AS merchant_copper,
  coalesce(sum(e.amount) FILTER (e.event_type = 'money' AND e.verb NOT IN ('corpse', 'split')), 0)::BIGINT AS other_copper
FROM events e
WHERE e.event_type IN ('money', 'loot', 'sold') AND e.source_is_self AND e.amount IS NOT NULL
  AND ` + lootWhere + `
GROUP BY 1 ORDER BY 1`
)

// Loot returns the looted items and money matching f.
func (s *Service) Loot(ctx context.Context, f LootFilter) (*Loot, error) {
	out := &Loot{Items: []LootedItem{}, Recent: []LootEvent{}, MoneyRecent: []MoneyEvent{}, MoneyTop: []MoneyEvent{},
		MoneyDays: []MoneyDay{}, Queries: map[string]string{}}
	if ok, err := s.ready(ctx, parquet.Events); !ok || err != nil {
		return out, err
	}
	base := []any{f.Character, f.Server, f.From, f.To}
	item := append(base[:4:4], f.Everyone, f.Search)
	run := func(key, q string, args []any) (rows, error) {
		out.Queries[key] = SQLText(q, args...)
		return s.query(ctx, q, args...)
	}

	r, err := s.query(ctx, `SELECT 1 FROM events WHERE event_type IN ('loot', 'money', 'sold') LIMIT 1`)
	if err != nil {
		return nil, err
	}
	out.HasLoot = len(r.Rows) > 0

	if r, err = run("totals", lootTotalsSQL, item); err != nil {
		return nil, err
	}
	out.Totals = LootTotals{Items: r.i64(0, "items"), DifferentItem: r.i64(0, "different_items"), Sold: r.i64(0, "sold"),
		SoldValue: r.i64(0, "sold_copper"), Merchants: r.i64(0, "merchant_copper")}

	if r, err = run("money_total", moneyTotalSQL, base); err != nil {
		return nil, err
	}
	out.Totals.Looted, out.Totals.Other = r.i64(0, "looted_copper"), r.i64(0, "other_copper")

	if r, err = run("items", lootItemsSQL+fmt.Sprintf("\nLIMIT %d", maxLootItems), item); err != nil {
		return nil, err
	}
	for i := range r.Rows {
		out.Items = append(out.Items, LootedItem{Item: r.str(i, "item"), Count: r.i64(i, "times_looted"), First: r.ts(i, "first_looted"),
			Last: r.ts(i, "last_looted"), Kept: r.i64(i, "kept"), Sold: r.i64(i, "sold"), SoldValue: r.i64(i, "sold_copper"),
			BestPrice: r.i64(i, "best_price_copper")})
	}

	if r, err = run("recent", lootRecentSQL+fmt.Sprintf("\nLIMIT %d", maxLootRecent), item); err != nil {
		return nil, err
	}
	for i := range r.Rows {
		out.Recent = append(out.Recent, LootEvent{LogID: r.str(i, "log_id"), LineNo: r.i64(i, "line_no"), TS: r.ts(i, "ts"),
			Item: r.str(i, "item"), Qty: r.i64(i, "item_qty"), Looter: r.str(i, "looter"), From: r.str(i, "looted_from"),
			Fate: r.str(i, "went_to"), Copper: r.i64(i, "sold_copper")})
	}

	money := func(key, cond, order string) ([]MoneyEvent, error) {
		r, err := run(key, moneySQL+cond+lootWhere+"\nORDER BY "+order+fmt.Sprintf(" LIMIT %d", maxMoneyRows), base)
		if err != nil {
			return nil, err
		}
		l := []MoneyEvent{}
		for i := range r.Rows {
			l = append(l, MoneyEvent{LogID: r.str(i, "log_id"), LineNo: r.i64(i, "line_no"), TS: r.ts(i, "ts"),
				Kind: r.str(i, "kind"), Copper: r.i64(i, "copper")})
		}
		return l, nil
	}
	if out.MoneyRecent, err = money("money_recent", "", "e.ts DESC, e.line_no DESC"); err != nil {
		return nil, err
	}
	// Quest rewards are not loot, so they do not compete for the biggest drop.
	if out.MoneyTop, err = money("money_top", "e.verb IN ('corpse', 'split') AND ", "e.amount DESC, e.ts DESC, e.line_no DESC"); err != nil {
		return nil, err
	}

	if r, err = run("money_days", moneyDaysSQL, base); err != nil {
		return nil, err
	}
	for i := range r.Rows {
		out.MoneyDays = append(out.MoneyDays, MoneyDay{Date: r.str(i, "day"), Looted: r.i64(i, "looted_copper"), SoldLoot: r.i64(i, "sold_loot_copper"),
			Merchants: r.i64(i, "merchant_copper"), Other: r.i64(i, "other_copper")})
	}
	return out, nil
}
