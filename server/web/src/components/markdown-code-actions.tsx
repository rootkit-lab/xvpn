import { createContext, useContext, useMemo, useRef, type ReactNode } from 'react'

export type MarkdownCodeActionsValue = {
  projectSlug?: string
  /** Branch/ref onde Aplicar faz commit (ex.: source_branch da PR). */
  ref?: string
  /** Regista o código de cada fence na ordem do documento (para achar o trecho antigo). */
  registerFence: (id: string, path: string, code: string) => void
  previousFenceCode: (id: string, path: string) => string | null
}

const MarkdownCodeActionsContext = createContext<MarkdownCodeActionsValue | null>(null)

export function MarkdownCodeActionsProvider({
  projectSlug,
  gitRef,
  children,
}: {
  projectSlug?: string
  gitRef?: string
  children: ReactNode
}) {
  const fencesRef = useRef<{ id: string; path: string; code: string }[]>([])

  const value = useMemo<MarkdownCodeActionsValue>(
    () => ({
      projectSlug,
      ref: gitRef,
      registerFence(id, path, code) {
        const list = fencesRef.current
        const i = list.findIndex((f) => f.id === id)
        const row = { id, path, code }
        if (i >= 0) list[i] = row
        else list.push(row)
      },
      previousFenceCode(id, path) {
        const list = fencesRef.current
        const i = list.findIndex((f) => f.id === id)
        if (i <= 0) return null
        for (let j = i - 1; j >= 0; j--) {
          if (list[j].path === path) return list[j].code
        }
        return null
      },
    }),
    [projectSlug, gitRef],
  )

  return <MarkdownCodeActionsContext.Provider value={value}>{children}</MarkdownCodeActionsContext.Provider>
}

export function useMarkdownCodeActions() {
  return useContext(MarkdownCodeActionsContext)
}

/** Extrai path de info strings tipo `go`, `file.go`, `12:40:path/file.go`. */
export function pathFromFenceInfo(info: string): string {
  let raw = info.trim()
  if (raw.startsWith('language-')) raw = raw.slice('language-'.length)
  raw = raw.replace(/^`+|`+$/g, '').trim()
  const lined = /^(\d+):(\d+):(.+)$/.exec(raw)
  if (lined) return lined[3].trim()
  if (raw.includes('/') || (raw.includes('.') && !/^(bash|sh|shell|text|plaintext|diff)$/i.test(raw))) {
    return raw
  }
  return ''
}
