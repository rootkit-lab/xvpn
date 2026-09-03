declare module '@novnc/novnc' {
  export default class RFB {
    constructor(target: HTMLElement, urlOrWs: string | WebSocket, options?: Record<string, unknown>)
    scaleViewport: boolean
    resizeSession: boolean
    disconnect(): void
  }
}
