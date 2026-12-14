import { parseJson, parseServerEvent, type ServerEvent } from '@/api/schemas'
import { backoffDelay, defaultBackoff, type BackoffOptions } from './backoff'

export interface SocketLike {
  onopen: ((event: Event) => void) | null
  onclose: ((event: CloseEvent) => void) | null
  onmessage: ((event: MessageEvent) => void) | null
  onerror: ((event: Event) => void) | null
  readonly readyState: number
  send(data: string): void
  close(code?: number, reason?: string): void
}

export type ConnectionStatus = 'connecting' | 'online' | 'reconnecting' | 'stopped'

export interface ClientEvent {
  type: 'typing'
  data: { conversation_id: string }
}

export interface Scheduler {
  setTimeout(callback: () => void, ms: number): number
  clearTimeout(handle: number): void
}

export interface ConnectionOptions {
  createSocket: () => SocketLike
  onEvent: (event: ServerEvent) => void
  onOpen: (reconnected: boolean) => void
  onStatus: (status: ConnectionStatus) => void
  checkSession?: () => Promise<boolean>
  scheduler?: Scheduler
  backoff?: BackoffOptions
}

const browserScheduler: Scheduler = {
  setTimeout: (callback, ms) => window.setTimeout(callback, ms),
  clearTimeout: (handle) => {
    window.clearTimeout(handle)
  },
}

const SOCKET_OPEN = 1

export class RealtimeConnection {
  private readonly options: ConnectionOptions
  private readonly scheduler: Scheduler
  private socket: SocketLike | null = null
  private timer: number | null = null
  private attempt = 0
  private everOpened = false
  private stopped = true

  constructor(options: ConnectionOptions) {
    this.options = options
    this.scheduler = options.scheduler ?? browserScheduler
  }

  get attempts(): number {
    return this.attempt
  }

  start(): void {
    if (!this.stopped) {
      return
    }
    this.stopped = false
    this.connect()
  }

  stop(): void {
    this.stopped = true
    if (this.timer !== null) {
      this.scheduler.clearTimeout(this.timer)
      this.timer = null
    }
    const socket = this.socket
    this.socket = null
    if (socket) {
      socket.onopen = null
      socket.onclose = null
      socket.onmessage = null
      socket.onerror = null
      socket.close(1000, 'logout')
    }
    this.options.onStatus('stopped')
  }

  send(event: ClientEvent): boolean {
    if (this.socket?.readyState !== SOCKET_OPEN) {
      return false
    }
    this.socket.send(JSON.stringify(event))
    return true
  }

  private connect(): void {
    this.timer = null
    if (this.stopped) {
      return
    }
    this.options.onStatus(this.everOpened ? 'reconnecting' : 'connecting')
    let socket: SocketLike
    try {
      socket = this.options.createSocket()
    } catch {
      this.scheduleReconnect()
      return
    }
    this.socket = socket
    socket.onopen = () => {
      const reconnected = this.everOpened
      this.everOpened = true
      this.attempt = 0
      this.options.onStatus('online')
      this.options.onOpen(reconnected)
    }
    socket.onmessage = (event) => {
      if (typeof event.data !== 'string') {
        return
      }
      const parsed = parseServerEvent(parseJson(event.data))
      if (parsed) {
        this.options.onEvent(parsed)
      }
    }
    socket.onclose = () => {
      if (this.socket !== socket) {
        return
      }
      this.socket = null
      this.afterClose()
    }
  }

  private afterClose(): void {
    const check = this.options.checkSession
    if (!check) {
      this.scheduleReconnect()
      return
    }
    this.options.onStatus('reconnecting')
    void check()
      .catch(() => true)
      .then((valid) => {
        if (valid) {
          this.scheduleReconnect()
        } else {
          this.stop()
        }
      })
  }

  private scheduleReconnect(): void {
    if (this.stopped) {
      return
    }
    this.options.onStatus('reconnecting')
    const delay = backoffDelay(this.attempt, this.options.backoff ?? defaultBackoff)
    this.attempt += 1
    this.timer = this.scheduler.setTimeout(() => {
      this.connect()
    }, delay)
  }
}

export function websocketUrl(location: Pick<Location, 'protocol' | 'host'>): string {
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${location.host}/api/v1/ws`
}
