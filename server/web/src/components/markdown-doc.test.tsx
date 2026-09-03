import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/monaco', () => ({
  defineIhuullTheme: () => 'ihuull-dark',
  languageForPath: (p: string) => (p.endsWith('.go') ? 'go' : 'plaintext'),
}))

vi.mock('@monaco-editor/react', () => ({
  default: ({ value }: { value: string }) => <pre data-testid="monaco-fence">{value}</pre>,
}))

import { joinMarkdownPath, MarkdownPreview, resolveMarkdownURL } from './markdown-doc'

afterEach(cleanup)

describe('joinMarkdownPath / resolveMarkdownURL', () => {
  it('resolve paths relativos a partir do baseDir', () => {
    expect(joinMarkdownPath('', 'docs/logo.png')).toBe('docs/logo.png')
    expect(joinMarkdownPath('docs', '../assets/x.png')).toBe('assets/x.png')
    expect(joinMarkdownPath('a/b', './c.png')).toBe('a/b/c.png')
  })

  it('monta URL raw do projeto', () => {
    const href = resolveMarkdownURL('./logo.png', {
      projectSlug: 'xcorp/xvpn',
      ref: 'main',
      baseDir: '',
    })
    expect(href).toContain('/api/projects/xcorp/xvpn/raw?')
    expect(href).toContain('path=logo.png')
    expect(href).toContain('ref=main')
  })

  it('não altera https absoluto', () => {
    expect(
      resolveMarkdownURL('https://example.com/a.png', {
        projectSlug: 'xcorp/xvpn',
        ref: 'main',
      }),
    ).toBe('https://example.com/a.png')
  })
})

describe('MarkdownPreview', () => {
  it('renderiza título, link, tabela e não deixa HTML cru', () => {
    render(
      <MarkdownPreview
        text={`# xvpn-client

Cliente em [\`PLAN.md\`](../PLAN.md).

## Arquitetura

| Plataforma | Motor |
|---|---|
| Linux | kernel |

\`\`\`bash
task build
\`\`\`
`}
      />,
    )
    expect(screen.getByRole('heading', { level: 1, name: 'xvpn-client' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: 'Arquitetura' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /PLAN.md/ })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'Plataforma' })).toBeInTheDocument()
    expect(screen.getByText('task build')).toBeInTheDocument()
    expect(screen.queryByText('# xvpn-client')).not.toBeInTheDocument()
  })

  it('não executa javascript: em links', () => {
    const { container } = render(<MarkdownPreview text={`[x](javascript:alert(1))`} />)
    const el = container.querySelector('a')
    expect(el).toBeTruthy()
    expect(el?.getAttribute('href') ?? '').not.toMatch(/javascript/i)
  })

  it('mostra TOC quando há headings suficientes', () => {
    render(
      <MarkdownPreview
        showToc
        text={`# Title

## One

text

## Two

text

## Three

text
`}
      />,
    )
    expect(screen.getByText('Neste documento')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'One' })).toHaveAttribute('href', '#one')
  })
})
