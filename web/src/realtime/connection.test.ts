import { describe, expect, it } from 'vitest'
import type { ServerEvent } from '@/api/schemas'
import { ids } from '@/test/fixtures'
import { RealtimeConnection, websocketUrl, type ConnectionStatus, type Scheduler, type SocketLike } from './connection'

class FakeSocket implements SocketLike {
  onopen: ((event: Event) => void) | null = null
  onclose: ((event: CloseEvent) => void) | null = null
  onmessage: ((event: MessageEvent) => void) | null = null
  onerror: ((event: Event) => void) | null = null
  readyState = 0
  sent: string[] = []
  closedByClient = false

  send(data: string): void {
    this.sent.push(data)
  }

  close(): void {
    this.closedByClient = true
    this.readyState = 3
  }

  open(): void {
    this.readyState = 1
    this.onopen?.(new Event('open'))
  }

  drop(): void {
    this.readyState = 3
    this.onclose?.(new CloseEvent('close', { code: 1006 }))
  }

  receive(data: string): void {
    this.onmessage?.(new MessageEvent('message', { data }))
  }
}

class FakeScheduler implements Scheduler {
  pending: { id: number; ms: number; run: () => void }[] = []
  private next = 1

  setTimeout(callback: () => void, ms: number): number {
    const id = this.next++
    this.pending.push({ id, ms, run: callback })
    return id
  }

  clearTimeout(handle: number): void {
    this.pending = this.pending.filter((item) => item.id !== handle)
  }

  runNext(): number {
    const item = this.pending.shift()
    if (!item) {
      throw new Error('tidak ada timer')
    }
    item.run()
    return item.ms
  }
}

function setup(checkSession?: () => Promise<boolean>) {
  const sockets: FakeSocket[] = []
  const scheduler = new FakeScheduler()
  const opens: boolean[] = []
  const events: ServerEvent[] = []
  const statuses: ConnectionStatus[] = []
  const connection = new RealtimeConnection({
    createSocket: () => {
      const socket = new FakeSocket()
      sockets.push(socket)
      return socket
    },
    onEvent: (event) => events.push(event),
    onOpen: (reconnected) => opens.push(reconnected),
    onStatus: (status) => statuses.push(status),
    scheduler,
    checkSession,
    backoff: { baseMs: 1000, maxMs: 30000, random: () => 1 },
  })
  const socketAt = (index: number) => {
    const socket = sockets[index]
    if (!socket) {
      throw new Error(`socket ${String(index)} belum dibuat`)
    }
    return socket
  }
  return { connection, sockets, socketAt, scheduler, opens, events, statuses }
}

describe('RealtimeConnection', () => {
  it('menyambung ulang dengan jeda yang membesar', () => {
    const { connection, sockets, socketAt, scheduler } = setup()
    connection.start()
    socketAt(0).drop()
    expect(scheduler.runNext()).toBe(1000)
    socketAt(1).drop()
    expect(scheduler.runNext()).toBe(2000)
    socketAt(2).drop()
    expect(scheduler.runNext()).toBe(4000)
    expect(sockets).toHaveLength(4)
  })

  it('jeda kembali kecil setelah berhasil tersambung', () => {
    const { connection, socketAt, scheduler } = setup()
    connection.start()
    socketAt(0).drop()
    scheduler.runNext()
    socketAt(1).drop()
    scheduler.runNext()
    socketAt(2).open()
    socketAt(2).drop()
    expect(scheduler.runNext()).toBe(1000)
  })

  it('memberi tahu sambungan ulang agar klien mengambil data terlewat', () => {
    const { connection, socketAt, scheduler, opens } = setup()
    connection.start()
    socketAt(0).open()
    socketAt(0).drop()
    scheduler.runNext()
    socketAt(1).open()
    expect(opens).toEqual([false, true])
  })

  it('berhenti total setelah stop', () => {
    const { connection, socketAt, scheduler, statuses } = setup()
    connection.start()
    socketAt(0).open()
    connection.stop()
    expect(socketAt(0).closedByClient).toBe(true)
    expect(scheduler.pending).toHaveLength(0)
    expect(statuses.at(-1)).toBe('stopped')
  })

  it('stop saat menunggu jeda membatalkan percobaan berikutnya', () => {
    const { connection, sockets, socketAt, scheduler } = setup()
    connection.start()
    socketAt(0).drop()
    connection.stop()
    expect(scheduler.pending).toHaveLength(0)
    expect(sockets).toHaveLength(1)
  })

  it('meneruskan event valid dan membuang yang rusak', () => {
    const { connection, socketAt, events } = setup()
    connection.start()
    socketAt(0).open()
    socketAt(0).receive(JSON.stringify({ type: 'presence', data: { user_id: ids.other, online: true } }))
    socketAt(0).receive('bukan json')
    socketAt(0).receive(JSON.stringify({ type: 'presence', data: { user_id: 'x' } }))
    expect(events).toEqual([{ type: 'presence', data: { user_id: ids.other, online: true } }])
  })

  it('mengirim typing hanya saat tersambung', () => {
    const { connection, socketAt } = setup()
    connection.start()
    expect(connection.send({ type: 'typing', data: { conversation_id: ids.conversation } })).toBe(false)
    socketAt(0).open()
    expect(connection.send({ type: 'typing', data: { conversation_id: ids.conversation } })).toBe(true)
    expect(socketAt(0).sent).toEqual([JSON.stringify({ type: 'typing', data: { conversation_id: ids.conversation } })])
  })
})

describe('pemeriksaan sesi setelah koneksi tertutup', () => {
  const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

  it('tidak menyambung ulang bila sesi sudah tidak berlaku, misalnya setelah logout atau upgrade ditolak 401', async () => {
    const { connection, sockets, socketAt, scheduler, statuses } = setup(() => Promise.resolve(false))
    connection.start()
    socketAt(0).drop()
    await flush()
    expect(scheduler.pending).toHaveLength(0)
    expect(sockets).toHaveLength(1)
    expect(statuses.at(-1)).toBe('stopped')
  })

  it('menyambung ulang bila sesi masih berlaku', async () => {
    const { connection, socketAt, scheduler } = setup(() => Promise.resolve(true))
    connection.start()
    socketAt(0).open()
    socketAt(0).drop()
    await flush()
    expect(scheduler.runNext()).toBe(1000)
  })

  it('tetap menyambung ulang bila pemeriksaan sesi gagal karena jaringan', async () => {
    const { connection, socketAt, scheduler } = setup(() => Promise.reject(new Error('offline')))
    connection.start()
    socketAt(0).drop()
    await flush()
    expect(scheduler.pending).toHaveLength(1)
  })

  it('stop saat pemeriksaan sesi berjalan membatalkan sambung ulang', async () => {
    let resolve: (value: boolean) => void = () => undefined
    const { connection, socketAt, scheduler } = setup(
      () =>
        new Promise<boolean>((done) => {
          resolve = done
        }),
    )
    connection.start()
    socketAt(0).drop()
    connection.stop()
    resolve(true)
    await flush()
    expect(scheduler.pending).toHaveLength(0)
  })
})

describe('websocketUrl', () => {
  it('memakai wss di https dan ws di http', () => {
    expect(websocketUrl({ protocol: 'https:', host: 'kantor.test' })).toBe('wss://kantor.test/api/v1/ws')
    expect(websocketUrl({ protocol: 'http:', host: 'localhost:5173' })).toBe('ws://localhost:5173/api/v1/ws')
  })
})
