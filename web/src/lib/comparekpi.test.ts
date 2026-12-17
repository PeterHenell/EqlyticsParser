import { describe, expect, it } from 'vitest'
import { compareActors, defaultActor, delta, encounterKpis, skillPairs } from './comparekpi'
import type { EncounterDetail } from './analytics'

function enc(dur: number, dmg: number, hits: number, misses: number, crits: number): EncounterDetail {
  return {
    encounter: { log_id: 'l', id: 1, character: 'C', server: 's', start: '', duration_s: dur, primary_enemy: 'a training dummy', enemies: 1,
      damage_dealt: dmg, damage_taken: 0, healing: 0, overheal: 0, kills: 0, dps: dmg / dur },
    fights: [],
    damage: [{ actor: 'You', is_player: true, total: dmg, rate: dmg / dur, hits, crits, misses, max_hit: 100, crit_total: crits * 50 }],
    taken: [],
    healing: [],
    heals_received: [],
    damage_spells: [{ actor: 'You', spell: 'Melee: slash', type: 'Melee', total: dmg, count: hits, crits, misses, max: 100 }],
    damage_types: [],
    heal_spells: [],
    timeline: { start: '', step_s: 1, raid: [], healing: [], taken: [], actors: [], points: [] },
  }
}

describe('compare KPIs', () => {
  const a = enc(100, 10000, 90, 10, 9)
  const b = enc(100, 12000, 80, 20, 16)
  it('computes whole-encounter values', () => {
    const k = Object.fromEntries(encounterKpis(a, b).map((x) => [x.label, x]))
    expect(k['Raid DPS'].ta).toBe('100')
    expect(k['Hit %'].tb).toBe('80%')
    expect(k['Crit %'].ta).toBe('10%')
    expect(k['Crit %'].tb).toBe('20%')
  })
  it('defaults to You and pairs skills', () => {
    expect(defaultActor(compareActors(a, b))).toBe('You')
    const s = skillPairs(a, b, 'You')
    expect(s).toHaveLength(1)
    expect(s[0].dpsB).toBe(120)
  })
  it('says how B differs from A', () => {
    expect(delta(100, 120)).toEqual({ text: '+20%', sign: 1 })
    expect(delta(100, 95)).toEqual({ text: '-5.0%', sign: -1 })
    expect(delta(0, 5).text).toBe('new')
    expect(delta(null, 5).text).toBe('')
  })
})
