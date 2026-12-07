import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  CONSOLE_SPLIT_DEFAULT_PCT,
  CONSOLE_SPLIT_MAX_PCT,
  CONSOLE_SPLIT_MIN_PCT,
  clampConsoleSplitPct,
  readConsoleSplitPct,
  writeConsoleSplitPct,
} from './console-split-pane'

describe('clampConsoleSplitPct', () => {
  it('clamps to min/max and rounds to one decimal', () => {
    expect(clampConsoleSplitPct(10)).toBe(CONSOLE_SPLIT_MIN_PCT)
    expect(clampConsoleSplitPct(90)).toBe(CONSOLE_SPLIT_MAX_PCT)
    expect(clampConsoleSplitPct(55.44)).toBe(55.4)
  })

  it('falls back for non-finite', () => {
    expect(clampConsoleSplitPct(Number.NaN)).toBe(CONSOLE_SPLIT_DEFAULT_PCT)
    expect(clampConsoleSplitPct(Number.POSITIVE_INFINITY)).toBe(CONSOLE_SPLIT_DEFAULT_PCT)
  })
})

describe('console split localStorage', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    window.localStorage.clear()
  })

  it('reads and writes clamped values', () => {
    writeConsoleSplitPct('test-split', 12)
    expect(readConsoleSplitPct('test-split')).toBe(CONSOLE_SPLIT_MIN_PCT)
    writeConsoleSplitPct('test-split', 62.2)
    expect(readConsoleSplitPct('test-split')).toBe(62.2)
  })

  it('returns fallback when missing or invalid', () => {
    expect(readConsoleSplitPct('missing-key', 48)).toBe(48)
    window.localStorage.setItem('bad-split', 'nope')
    expect(readConsoleSplitPct('bad-split')).toBe(CONSOLE_SPLIT_DEFAULT_PCT)
  })
})
