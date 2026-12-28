package mcpserver

// Instructions tell the agent what the data means. Clients show them to
// the model when it connects.
const Instructions = `Eqlytics holds parsed EverQuest combat logs. All tools only read.

How to work:
- list_characters first, then list_encounters (filter by character, dates,
  enemy, minimum length) and get_encounter for one fight's breakdown.
- list_actors and actor_trend compare players across encounters.
- For anything else, describe_data then run_sql (DuckDB SQL, one SELECT,
  at most 1000 rows back: aggregate in SQL). get_encounter with
  include_sql shows the exact queries behind each section, which are the
  reference definitions of the metrics below.

Words:
- A fight (combats view) is the time spent on one enemy; it ends after 15 s
  (the configured gap) without damage to or from it. An encounter
  (encounters view) groups overlapping fights, e.g. a boss and its adds.
  Ids are the log line number where they start; an id is unique only
  together with log_id.
- The log owner appears under their character name (never "You").
  source_owner is the player behind a pet or swarm pet; use it for
  per-player totals. source_is_player / target_is_player mark players.
- Times are the game's wall clock (local time, no zone).

Metrics (the app's definitions):
- Damage done: events with event_type in ('melee','spell_damage','dot',
  'damage_shield','proc') whose target is the fight's enemy, joined
  events e JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
  AND e.target = c.enemy. DPS = damage / encounter duration_s.
- Damage taken: the same types with source = the enemy (or no source) and
  target not the enemy.
- Healing: event_type in ('heal','hot'); amount is the healing that landed,
  intended_amount what the spell would have healed, overheal the difference.
- Hits are damage events, misses are event_type 'miss' plus resisted spells
  ('resist'); outcome says how a miss failed (miss, dodge, parry, block,
  riposte, absorb ...). Critical hits have 'Critical' in modifiers.
- Melee skill is "Melee: " + verb (e.g. "Melee: slash"); damage_type is the
  resist type of spell damage.

Loot and money (amounts in copper: 1 platinum = 10 gold = 100 silver = 1000):
- event_type 'loot': item, item_qty, source (looter), target (corpse, if
  logged). On Ratquest verb says where it went (inventory, bank, sold,
  destroyed) and amount is what it sold for.
- 'money': amount received, verb corpse, split (group share) or received
  (e.g. a quest reward). 'sold': an item sold to a merchant (target).
- Rows whose log_id starts with 'copy' repeat other rows (renamed, merged
  or trimmed encounters): leave them out of loot totals.

Views and key columns (describe_data lists them all):
- events: log_id, line_no, ts, event_type, source, source_owner, target,
  verb, spell, damage_type, amount, intended_amount, overheal, outcome,
  modifiers, combat_id, encounter_id, raw (the log line), plus the partition
  columns character, server, date.
- combats: log_id, combat_id, encounter_id, enemy, start_ts, end_ts,
  duration_s, damage_dealt, damage_taken, killed, participants, end_reason.
- encounters: log_id, encounter_id, start_ts, end_ts, duration_s,
  primary_enemy, enemies, damage_dealt, damage_taken, healing, overheal,
  kills, combat_ids, name and sources (set on renamed, merged
  or trimmed copies).
- players: name, class, level, source.
- unparsed: log lines the parser did not understand (log_id, line_no, ts, raw).

Event types: melee, spell_damage, proc, damage_shield, dot, miss, heal, hot,
slain, resist, interrupt, begin_cast, disc, cured, loot, money, sold, roll,
raid, chat, who, affected, crit, unknown.`
