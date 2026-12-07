import { describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/monaco', () => ({
  defineIhuullTheme: () => 'ihuull-dark',
  languageForPath: (p: string) => (p.endsWith('.go') ? 'go' : p.endsWith('.py') ? 'python' : 'plaintext'),
}))

vi.mock('@monaco-editor/react', () => ({
  default: () => null,
}))

vi.mock('@/lib/api', () => ({
  api: {},
  ApiError: class ApiError extends Error {},
}))

import { languageForFenceInfo } from './markdown-monaco-block'
import { pathFromFenceInfo } from './markdown-code-actions'

describe('languageForFenceInfo', () => {
  it('resolve extensão de path', () => {
    expect(languageForFenceInfo('server/foo.go').language).toBe('go')
    expect(languageForFenceInfo('language-server/foo.go').label).toBe('server/foo.go')
  })

  it('resolve alias de linguagem', () => {
    expect(languageForFenceInfo('bash').language).toBe('shell')
    expect(languageForFenceInfo('typescript').language).toBe('typescript')
  })

  it('resolve start:end:path', () => {
    expect(languageForFenceInfo('12:40:.github/scripts/x.py')).toEqual({
      language: 'python',
      label: '.github/scripts/x.py',
    })
  })
})

describe('pathFromFenceInfo', () => {
  it('extrai path de formatos comuns', () => {
    expect(pathFromFenceInfo('a/b.go')).toBe('a/b.go')
    expect(pathFromFenceInfo('10:20:a/b.go')).toBe('a/b.go')
    expect(pathFromFenceInfo('bash')).toBe('')
  })
})
