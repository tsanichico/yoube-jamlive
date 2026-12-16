import { socketUrl } from './base'
import type { CommandType, Commands, ServerMessage } from './protocol'

type Handler = (msg: ServerMessage) => void

/** WebSocket with automatic reconnect (exponential backoff). */
export class Socket {
  private ws: WebSocket | null = null
  private retry = 0
  private timer: number | undefined
  private stopped = false

  onMessage: Handler = () => {}
  onOpen: () => void = () => {}
  onClose: () => void = () => {}

  constructor(private url: string) {}

  connect() {
    this.stopped = false
    const ws = new WebSocket(this.url)
    this.ws = ws
    ws.onopen = () => {
      this.retry = 0
      this.onOpen()
    }
    ws.onmessage = (e) => {
      try {
        this.onMessage(JSON.parse(e.data as string) as ServerMessage)
      } catch {
        /* ignore malformed */
      }
    }
    ws.onclose = () => {
      if (this.ws !== ws) return
      this.ws = null
      this.onClose()
      if (this.stopped) return
      const delay = Math.min(5000, 500 * 2 ** this.retry++)
      this.timer = window.setTimeout(() => this.connect(), delay)
    }
  }

  /** Reconnect immediately (e.g. when the tab becomes visible again). */
  nudge() {
    if (this.stopped || (this.ws && this.ws.readyState <= WebSocket.OPEN)) return
    window.clearTimeout(this.timer)
    this.retry = 0
    this.connect()
  }

  stop() {
    this.stopped = true
    window.clearTimeout(this.timer)
    this.ws?.close()
  }

  get open() {
    return this.ws?.readyState === WebSocket.OPEN
  }

  send<T extends CommandType>(type: T, ...payload: Commands[T] extends undefined ? [] : [Commands[T]]) {
    if (!this.open) return false
    this.ws!.send(JSON.stringify({ type, payload: payload[0] }))
    return true
  }
}

export const wsURL = socketUrl
