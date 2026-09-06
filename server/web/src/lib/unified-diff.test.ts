import { describe, expect, it } from 'vitest'
import { annotateWordHighlights, parseUnifiedPatch, wordDiffSpans, type DiffLine } from './unified-diff'

describe('unified-diff', () => {
  it('parseia hunks e ignora cabecalhos diff --git', () => {
    const patch = [
      'diff --git a/foo.ts b/foo.ts',
      'index 111..222 100644',
      '--- a/foo.ts',
      '+++ b/foo.ts',
      '@@ -1,3 +1,4 @@',
      ' keep',
      '-old',
      '+new',
      '+extra',
      ' tail',
    ].join('\n')
    const parsed = parseUnifiedPatch(patch)
    expect(parsed.hunks).toHaveLength(1)
    expect(parsed.hunks[0].header).toContain('@@ -1,3 +1,4 @@')
    const kinds = parsed.hunks[0].lines.map((l) => l.kind)
    expect(kinds).toEqual(['hunk', 'context', 'del', 'add', 'add', 'context'])
    const del = parsed.hunks[0].lines.find((l) => l.kind === 'del')!
    const add = parsed.hunks[0].lines.find((l) => l.kind === 'add' && l.content === 'new')!
    expect(del.oldLine).toBe(2)
    expect(add.newLine).toBe(2)
    expect(del.spans?.some((s) => s.changed)).toBe(true)
    expect(add.spans?.some((s) => s.changed)).toBe(true)
  })

  it('faz highlight de palavras em pares del/add', () => {
    const [a, b] = wordDiffSpans('hello world', 'hello there')
    expect(a.map((s) => [s.text, s.changed])).toEqual([
      ['hello ', false],
      ['world', true],
    ])
    expect(b.map((s) => [s.text, s.changed])).toEqual([
      ['hello ', false],
      ['there', true],
    ])
  })

  it('annotateWordHighlights em runs adjacentes', () => {
    const lines: DiffLine[] = [
      { kind: 'del', text: '-alpha beta', content: 'alpha beta' },
      { kind: 'add', text: '+alpha gamma', content: 'alpha gamma' },
    ]
    annotateWordHighlights(lines)
    expect(lines[0].spans?.find((s) => s.changed)?.text).toBe('beta')
    expect(lines[1].spans?.find((s) => s.changed)?.text).toBe('gamma')
  })

  it('rawFallback quando nao ha hunks', () => {
    const parsed = parseUnifiedPatch('Binary files a/x and b/x differ\n')
    expect(parsed.hunks).toHaveLength(0)
    expect(parsed.rawFallback).toContain('Binary files')
  })
})
