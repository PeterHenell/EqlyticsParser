package analytics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

const lootLog = `[Wed Dec 09 16:02:50 2026] You crush phoboplasm for 100 points of damage.
[Wed Dec 09 16:02:50 2026] [NMS] Fire Opal added to your bank.
[Wed Dec 09 16:02:51 2026] You have slain phoboplasm!
[Wed Dec 09 16:02:51 2026] [NMS] You receive 3 gold and 9 silver.
[Wed Dec 09 16:02:51 2026] [NMS] Rune of Crippling sold for 3 platinum and 5 gold.
[Wed Dec 09 16:02:52 2026] [NMS] Selo` + "`" + `s Drums of the March (Enchanted) added to inventory.
[Thu Dec 10 16:02:51 2026] [NMS] Rune of Crippling sold for 3 platinum.
[Thu Dec 10 16:02:52 2026] [NMS] Shissar Fangs has no sell value - destroyed.
[Thu Dec 10 16:02:53 2026] [NMS] You receive 1 platinum.
[Thu Dec 10 16:03:00 2026] You receive 1000 platinum .
[Thu Dec 10 16:03:10 2026] You receive 2 gold from Sane for the Fire Opal(s).
[Thu Dec 10 16:03:11 2026] --Stroma has looted a Rune of Crippling from a rat's corpse.--
`

func TestLoot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path, data := filepath.Join(dir, "eqlog_Flow_ratquest.txt"), filepath.Join(dir, "data")
	if err := os.WriteFile(path, []byte(lootLog), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.Run(ctx, ingest.Options{Path: path, Data: data}); err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Service{DB: db}

	// A renamed encounter copies its rows, loot too: it must not count twice.
	enc, err := s.Encounters(ctx, Filter{}, 0, 0)
	if err != nil || len(enc.Rows) != 1 {
		t.Fatalf("encounters %+v %v", enc, err)
	}
	if _, err := parquet.CopyEncounters(data, []parquet.EncounterRef{{LogID: enc.Rows[0].LogID, ID: enc.Rows[0].ID}}, "copy"); err != nil {
		t.Fatal(err)
	}

	l, err := s.Loot(ctx, LootFilter{})
	if err != nil {
		t.Fatal(err)
	}
	want := LootTotals{Items: 5, DifferentItem: 4, Sold: 2, SoldValue: 6500, Looted: 1390, Merchants: 200, Other: 1_000_000}
	if l.Totals != want || !l.HasLoot {
		t.Errorf("totals %+v, want %+v", l.Totals, want)
	}
	if top := l.Items[0]; top.Item != "Rune of Crippling" || top.Count != 2 || top.Sold != 2 || top.Kept != 0 || top.BestPrice != 3500 || !top.Last.After(top.First) {
		t.Errorf("most looted %+v", top)
	}
	if r := l.Recent[0]; r.Item != "Shissar Fangs" || r.Fate != "destroyed" || r.Looter != "Flow" {
		t.Errorf("most recent %+v", r)
	}
	if len(l.MoneyRecent) != 3 || l.MoneyRecent[0].Kind != "received" || len(l.MoneyTop) != 2 || l.MoneyTop[0].Copper != 1000 {
		t.Errorf("money recent %+v top %+v", l.MoneyRecent, l.MoneyTop)
	}
	if len(l.MoneyDays) != 2 || l.MoneyDays[0] != (MoneyDay{Date: "2026-12-09", Looted: 390, SoldLoot: 3500}) {
		t.Errorf("days %+v", l.MoneyDays)
	}

	for search, n := range map[string]int{"crippling RUNE": 1, "selo's drums": 1, "SELO`S": 1, "nothing like it": 0, "": 4} {
		if g, err := s.Loot(ctx, LootFilter{Search: search}); err != nil || len(g.Items) != n {
			t.Errorf("search %q: %d items, want %d (%v)", search, len(g.Items), n, err)
		}
	}
	if g, _ := s.Loot(ctx, LootFilter{Everyone: true}); g.Totals.Items != 6 || g.Recent[0].Looter != "Stroma" || g.Recent[0].Fate != "looted" {
		t.Errorf("everyone %+v", g.Totals)
	}
	if g, _ := s.Loot(ctx, LootFilter{From: "2026-12-10"}); g.Totals.Items != 2 {
		t.Errorf("from date %+v", g.Totals)
	}

	// Every section's SQL runs as it is in the SQL tab.
	g, err := s.Loot(ctx, LootFilter{Search: "selo's $1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range []map[string]string{l.Queries, g.Queries} {
		if len(set) != 7 {
			t.Errorf("queries %v", set)
		}
		for k, q := range set {
			if _, err := s.Console(ctx, q); err != nil {
				t.Errorf("%s: %v\n%s", k, err, q)
			}
		}
	}
	if c, _ := s.Console(ctx, l.Queries["items"]); len(c.Rows) != len(l.Items) || strings.Contains(l.Queries["items"], "$") {
		t.Errorf("console items: %d rows", len(c.Rows))
	}
}

func TestLootEmpty(t *testing.T) {
	db, err := duck.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if l, err := (&Service{DB: db}).Loot(context.Background(), LootFilter{}); err != nil || l.HasLoot {
		t.Errorf("%+v %v", l, err)
	}
}
