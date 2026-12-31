import { describe as group, expect, it } from 'vitest'
import { clean, find, formatDuration, fromLine, parseDuration, rows, type Folder, type Trigger } from './triggers'

const t = (id: string, name: string, on = true): Trigger => ({ id, name, on, match: name })
const root: Folder = {
  on: true,
  folders: [
    { id: 'raid', name: 'Raid', on: true, triggers: [t('en', 'Enrage')], folders: [{ id: 'vel', name: 'Velious', on: true, triggers: [t('st', 'Stun', false)] }] },
    { id: 'misc', name: 'Misc', on: false, triggers: [t('tell', 'Tells')] },
  ],
  triggers: [t('top', 'Ding')],
}
const ids = (r: { id: string }[]) => r.map((x) => x.id).join(' ')

group('rows', () => {
  it('shows what is open', () => {
    expect(ids(rows(root, {}, 'Bob', new Set()))).toBe('raid misc top')
    expect(ids(rows(root, {}, 'Bob', new Set(['raid', 'misc'])))).toBe('raid vel en misc tell top')
  })
  it('filters by all words, with the folders above', () => {
    expect(ids(rows(root, {}, 'Bob', new Set(), 'stun'))).toBe('raid vel st')
    expect(ids(rows(root, {}, 'Bob', new Set(), 'velious'))).toBe('raid vel st')
    expect(ids(rows(root, {}, 'Bob', new Set(), 'nothing'))).toBe('')
  })
  it('knows the switches of a character and of the folders above', () => {
    const r = rows(root, { Bob: { raid: false, st: true } }, 'Bob', new Set(['raid', 'vel']))
    expect(r.find((x) => x.id === 'st')).toMatchObject({ on: true, offBy: 'Raid' })
    expect(rows(root, {}, 'Ann', new Set(['raid', 'vel'])).find((x) => x.id === 'st')).toMatchObject({ on: false, offBy: undefined })
  })
})

it('finds by id', () => {
  expect(find(root, 'st')?.above).toEqual(['', 'raid', 'vel'])
  expect(find(root, '')?.folder).toBe(root)
  expect(find(root, 'gone')).toBeNull()
})

it('reads and writes durations', () => {
  for (const [text, s] of [['90', 90], ['1:30', 90], ['1:02:03', 3723], ['1,5', 1.5], ['2m', 120], ['1h 30m', 5400], ['6m40s', 400]] as const)
    expect(parseDuration(text)).toBe(s)
  for (const bad of ['', 'abc', '1:75', '-3']) expect(parseDuration(bad)).toBeNaN()
  for (const s of [1.5, 59, 60, 90, 90.5, 3723]) expect(parseDuration(formatDuration(s))).toBe(s)
})

it('leaves out what is empty', () => {
  const c = clean({
    ...t('x', ' Mez '), splash: { text: ' ' }, sound: { name: 'bell' }, speech: { text: '' },
    timer: { kind: 'countdown', seconds: 5, again: 'restart', warn_at: 0, warn: { splash: { text: 'soon' } }, end: {}, end_early: [{ match: '' }] },
  })
  expect(c).toEqual({ id: 'x', name: 'Mez', on: true, match: ' Mez ', sound: { name: 'bell' }, timer: { kind: 'countdown', seconds: 5, again: 'restart' } })
})

it('makes a trigger from a line', () => {
  expect(fromLine('[Sun Aug 20 19:43:26 2023] A goblin [boss] hits (you)')).toMatchObject({ match: 'A goblin [boss] hits (you)', plain: true })
})
