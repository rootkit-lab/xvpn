import { describe, expect, it } from 'vitest'
import {
  detectTrigger,
  filterMembers,
  filterSlashCommands,
  FORGE_AGENTS,
  handleTriggerKey,
  insertTriggerSelection,
  moveHighlightIndex,
} from './forge-markdown-trigger'

describe('detectTrigger', () => {
  it('detects @ mention at start', () => {
    const t = detectTrigger('@root', 5)
    expect(t).toEqual({ kind: '@', start: 0, query: 'root' })
  })

  it('detects @ after whitespace', () => {
    const t = detectTrigger('hi @cur', 7)
    expect(t).toEqual({ kind: '@', start: 3, query: 'cur' })
  })

  it('ignores email-like tokens', () => {
    expect(detectTrigger('foo@bar', 7)).toBeNull()
  })

  it('detects # issue ref', () => {
    expect(detectTrigger('see #10', 7)).toEqual({ kind: '#', start: 4, query: '10' })
  })

  it('detects / slash at line start', () => {
    expect(detectTrigger('/clo', 4)).toEqual({ kind: '/', start: 0, query: 'clo' })
  })

  it('returns null when query has space (non-slash)', () => {
    expect(detectTrigger('@foo bar', 8)).toBeNull()
  })
})

describe('insertTriggerSelection', () => {
  it('inserts @username with trailing space', () => {
    const trigger = { kind: '@' as const, start: 0, query: 'ro' }
    const { text, caret } = insertTriggerSelection('@ro', trigger, 3, 'rootkit')
    expect(text).toBe('@rootkit ')
    expect(caret).toBe(9)
  })

  it('inserts #number', () => {
    const trigger = { kind: '#' as const, start: 4, query: '1' }
    const { text } = insertTriggerSelection('ref #1', trigger, 6, '12')
    expect(text).toBe('ref #12 ')
  })

  it('inserts slash command', () => {
    const trigger = { kind: '/' as const, start: 0, query: 'cl' }
    const { text } = insertTriggerSelection('/cl', trigger, 3, '/close')
    expect(text).toBe('/close ')
  })
})

describe('moveHighlightIndex', () => {
  it('wraps around', () => {
    expect(moveHighlightIndex(2, 1, 3)).toBe(0)
    expect(moveHighlightIndex(0, -1, 3)).toBe(2)
  })
})

describe('handleTriggerKey', () => {
  it('navigates and selects', () => {
    expect(handleTriggerKey('ArrowDown', true, 0, 3)).toEqual({ action: 'move', highlight: 1 })
    expect(handleTriggerKey('Enter', true, 1, 3)).toEqual({ action: 'select', highlight: 1 })
    expect(handleTriggerKey('Escape', true, 2, 3)).toEqual({ action: 'close', highlight: 0 })
  })

  it('ignores when closed', () => {
    expect(handleTriggerKey('Enter', false, 0, 3)).toEqual({ action: 'none', highlight: 0 })
  })
})

describe('filterMembers', () => {
  it('includes agents', () => {
    const items = filterMembers([{ username: 'rootkit' }], FORGE_AGENTS, 'cursor')
    expect(items.some((i) => i.primary === 'cursoragent')).toBe(true)
  })
})

describe('filterSlashCommands', () => {
  it('filters by prefix', () => {
    const items = filterSlashCommands('cl')
    expect(items[0]?.primary).toBe('/close')
  })
})
