import { describe, expect, it } from 'vitest'
import { docsToCsv } from './mongo-csv'

describe('docsToCsv', () => {
  it('flattens ObjectId and Date extended JSON', () => {
    const csv = docsToCsv([
      { _id: { $oid: 'abc' }, active: true, created: { $date: '2026-01-01T00:00:00Z' } },
      { _id: { $oid: 'def' }, active: false, nested: { x: 1 } },
    ])
    expect(csv).toContain('_id')
    expect(csv).toContain('abc')
    expect(csv).toContain('2026-01-01T00:00:00Z')
    expect(csv).toMatch(/\{""x"":1\}|\{"x":1\}/)
  })

  it('escapes commas and formulas', () => {
    const csv = docsToCsv([{ note: 'a,b', bad: '=1+1' }])
    expect(csv).toContain('"a,b"')
    expect(csv).toContain('"=1+1"')
  })
})
