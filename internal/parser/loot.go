package parser

import (
	"regexp"
	"strings"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// coin is one kind of money; amounts from 1,000 have a thousands comma.
const coin = `\d[\d,]* (?:platinum|gold|silver|copper)`

// coins matches an amount of money in either style the logs use:
// "1 gold, 1 silver, and 7 copper", "2,150 platinum and 5 gold",
// "91 platinum 5 gold 2 silver".
const coins = coin + `(?:(?:,? and |, | )` + coin + `)*`

var (
	coinRe    = regexp.MustCompile(`(\d[\d,]*) (platinum|gold|silver|copper)`)
	coinValue = map[string]int64{"platinum": 1000, "gold": 100, "silver": 10, "copper": 1}
)

// copper adds up a coins match.
func copper(s string) int64 {
	var total int64
	for _, m := range coinRe.FindAllStringSubmatch(s, -1) {
		total += atoi(strings.ReplaceAll(m[1], ",", "")) * coinValue[m[2]]
	}
	return total
}

func setCoins(ev *model.Event, s string) bool {
	ev.Amount, ev.HasAmount = copper(s), true
	return true
}

// moneyRules are the money lines the live client and emulators share.
var moneyRules = []rule{
	{
		// You receive 91 platinum 5 gold from Sane for the Cane of the Tranquil(s).
		// You receive  3 platinum 2 gold from A Vendor for the contents of your bag.
		name: "sold_merchant", typ: model.Sold, any: []string{"You receive "},
		re: re(`You receive +(?P<coins>` + coins + `) from (?P<tgt>.+?) for the (?P<item>.+?)(?:\(s\))?\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Target, ev.Item, ev.ItemQty = model.Self, g.s("tgt"), g.s("item"), 1
			return setCoins(ev, g.s("coins"))
		},
	},
	{
		// You receive 5 platinum, 2 gold and 1 copper as your split (with a bonus).
		// You receive 2 gold and 1 copper from the corpse.
		// You receive 1000 platinum .  (quest rewards)
		name: "money", typ: model.Money, any: []string{"You receive "},
		re: re(`You receive +(?P<coins>` + coins + `)(?: (?:as your (?P<split>split)(?: \([^()]+\))?|from the (?P<corpse>corpse)))? ?\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Verb = model.Self, model.MoneyReceived
			if g.s("split") != "" {
				ev.Verb = model.MoneySplit
			} else if g.s("corpse") != "" {
				ev.Verb = model.MoneyCorpse
			}
			return setCoins(ev, g.s("coins"))
		},
	},
}

// ratquestLootRules are Ratquest's own loot lines, all tagged "[NMS]". Each
// item from a corpse gets exactly one line that says where it went, so all
// of them are loot; Verb holds the destination.
var ratquestLootRules = []rule{
	{
		// [NMS] Lustrous Russet Gauntlets (Legendary) added to inventory.
		// [NMS] Fire Opal added to your bank.
		name: "loot_nms", typ: model.Loot, any: []string{"[NMS] "},
		re: re(`\[NMS\] (?P<item>.+) added to (?:(?P<inv>inventory)|your bank)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Verb = model.LootBank
			if g.s("inv") != "" {
				ev.Verb = model.LootInventory
			}
			return ownItem(ev, g)
		},
	},
	{
		// [NMS] Rune of Crippling sold for 3 platinum and 5 gold.
		name: "loot_nms_sold", typ: model.Loot, any: []string{"[NMS] "},
		re: re(`\[NMS\] (?P<item>.+) sold for (?P<coins>` + coins + `)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Verb = model.LootSold
			return ownItem(ev, g) && setCoins(ev, g.s("coins"))
		},
	},
	{
		// [NMS] Shissar Fangs (Enchanted) has no sell value - destroyed.
		name: "loot_nms_destroyed", typ: model.Loot, any: []string{"[NMS] "},
		re: re(`\[NMS\] (?P<item>.+) has no sell value - destroyed\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Verb = model.LootDestroyed
			return ownItem(ev, g)
		},
	},
	{
		// [NMS] You receive 1 gold, 1 silver, and 7 copper.
		name: "money_nms", typ: model.Money, any: []string{"[NMS] "},
		re: re(`\[NMS\] You receive (?P<coins>` + coins + `)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Verb = model.Self, model.MoneyCorpse
			return setCoins(ev, g.s("coins"))
		},
	},
}

func ownItem(ev *model.Event, g groups) bool {
	ev.Source, ev.Item, ev.ItemQty = model.Self, g.s("item"), 1
	return true
}
