import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useLocation } from 'react-router-dom'
import { documentTitle } from '@/lib/document-title'

const TitleCtx = createContext<{
  override: string
  setOverride: (label: string) => void
}>({
  override: '',
  setOverride: () => {},
})

export function DocumentTitleProvider({ children }: { children: ReactNode }) {
  const [override, setOverride] = useState('')
  const value = useMemo(() => ({ override, setOverride }), [override])
  return <TitleCtx.Provider value={value}>{children}</TitleCtx.Provider>
}

/** Página que não cabe no path (Drive: pasta atual) empurra o rótulo aqui. */
export function useDocumentTitleOverride(label: string) {
  const { setOverride } = useContext(TitleCtx)
  useEffect(() => {
    setOverride(label)
    return () => setOverride('')
  }, [label, setOverride])
}

export function DocumentTitle() {
  const { pathname } = useLocation()
  const { override } = useContext(TitleCtx)

  useEffect(() => {
    document.title = documentTitle({
      hostname: window.location.hostname,
      pathname,
      pageOverride: override,
    })
  }, [pathname, override])

  return null
}
