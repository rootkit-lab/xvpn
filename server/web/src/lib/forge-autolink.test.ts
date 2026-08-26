import { describe, expect, it } from 'vitest'
import { autolinkForgeMarkdown } from './forge-autolink'

describe('autolinkForgeMarkdown', () => {
  it('links issue refs and short SHAs', () => {
    const out = autolinkForgeMarkdown('See #12 and ad2af14 for details', 'xcorp', 'xvpn')
    expect(out).toContain('[#12](')
    expect(out).toContain('/issues/12')
    expect(out).toContain('[ad2af14](')
    expect(out).toContain('/commit/ad2af14')
  })

  it('does not double-link existing markdown links', () => {
    const src = 'See [#12](/xcorp/xvpn/issues/12) already'
    const out = autolinkForgeMarkdown(src, 'xcorp', 'xvpn')
    expect(out.match(/#12/g)?.length).toBe(1)
  })
})
