import { describe, expect, it } from 'vitest'
import { suggestKeyPairName } from './ssh-key-import'
describe('ssh-key-import', () => {
  it('suggests name from filename', () => {
    expect(suggestKeyPairName({ filename: 'wiz-pop-os-ed25519.pub' })).toBe('wiz-pop-os-ed25519')
  })
})
