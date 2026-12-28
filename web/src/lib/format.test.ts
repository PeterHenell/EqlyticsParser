import { describe, expect, it } from 'vitest'
import { basename, clock, coins, compact, cumulative, duration, pct, ratio, smooth } from './format'

describe('format', () => {
  it('compacts numbers', () => {
    expect(compact(950)).toBe('950')
    expect(compact(1234)).toBe('1.23k')
    expect(compact(12345)).toBe('12.3k')
    expect(compact(123456)).toBe('123k')
    expect(compact(4_560_000)).toBe('4.56M')
    expect(compact(2000)).toBe('2k')
    expect(compact(320_400)).toBe('320k')
    expect(compact(100_000)).toBe('100k')
    expect(compact(10_000_000)).toBe('10M')
  })
  it('writes copper as coins', () => {
    expect(coins(3500)).toBe('3p 5g')
    expect(coins(117)).toBe('1g 1s 7c')
    expect(coins(1_234_007)).toBe('1,234p 7c')
    expect(coins(0)).toBe('0c')
  })
  it('smooths series with a trailing average', () => {
    expect(smooth([10, 0, 0, 10], 2)).toEqual([10, 5, 0, 5])
    expect(smooth([1, 2], 1)).toEqual([1, 2])
  })
  it('formats durations', () => {
    expect(duration(0)).toBe('0:00')
    expect(duration(65)).toBe('1:05')
    expect(duration(3725)).toBe('1:02:05')
  })
  it('shows floating log time as the game clock', () => {
    expect(clock('2023-08-15T21:04:05Z')).toBe('21:04:05')
  })
  it('formats shares', () => {
    expect(pct(1, 30)).toBe('3.3%')
    expect(pct(15, 30)).toBe('50%')
    expect(pct(1, 0)).toBe('0%')
  })
  it('takes file names from both path styles', () => {
    expect(basename('C:\\EQ\\Logs\\eqlog_A_b.txt')).toBe('eqlog_A_b.txt')
    expect(basename('/x/eqlog_A_b.txt')).toBe('eqlog_A_b.txt')
  })

  it('shows a dash for a ratio of nothing', () => {
    expect(ratio(0, 0)).toBe('—')
    expect(ratio(1, 4)).toBe('25%')
  })

  it('sums per-second buckets into a running total', () => {
    expect(cumulative([10, 0, 5], 2)).toEqual([20, 20, 30])
    expect(cumulative([], 1)).toEqual([])
  })
})
