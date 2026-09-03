import { describe, expect, it } from 'vitest'
import { VNC_PRESETS, type VncPreset } from './vnc-console-panel'

describe('VNC_PRESETS', () => {
  it('defaults Fast to low quality / high compression for VPN', () => {
    const fast = VNC_PRESETS.fast
    expect(fast.qualityLevel).toBeLessThan(VNC_PRESETS.quality.qualityLevel)
    expect(fast.compressionLevel).toBeGreaterThan(VNC_PRESETS.quality.compressionLevel)
    expect(fast.resizeSession).toBe(false)
    expect(fast.clipViewport).toBe(true)
  })

  it('keeps all presets in 0–9 range', () => {
    for (const key of Object.keys(VNC_PRESETS) as VncPreset[]) {
      const p = VNC_PRESETS[key]
      expect(p.qualityLevel).toBeGreaterThanOrEqual(0)
      expect(p.qualityLevel).toBeLessThanOrEqual(9)
      expect(p.compressionLevel).toBeGreaterThanOrEqual(0)
      expect(p.compressionLevel).toBeLessThanOrEqual(9)
    }
  })
})
