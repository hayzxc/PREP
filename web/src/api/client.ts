import type { z } from 'zod'
import { API_BASE, isMockedPath } from './config'
import { errorBodySchema, parseJson } from './schemas'

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface ApiRequest {
  method: HttpMethod
  path: string
  query?: Record<string, string | undefined>
  json?: unknown
  form?: FormData
}

export interface ApiResponse {
  status: number
  body: unknown
}

export type Transport = (req: ApiRequest) => Promise<ApiResponse>

const fallbackCodes: Record<number, string> = {
  400: 'validation_error',
  401: 'unauthenticated',
  403: 'forbidden',
  404: 'not_found',
  405: 'method_not_allowed',
  409: 'invalid_transition',
  413: 'file_too_large',
  422: 'file_rejected',
  429: 'rate_limited',
  503: 'scanner_unavailable',
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly fromServer: boolean

  constructor(status: number, code: string, message: string, fromServer: boolean) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.fromServer = fromServer
  }
}

export class NetworkError extends Error {
  constructor() {
    super('Tidak dapat terhubung ke server.')
    this.name = 'NetworkError'
  }
}

export class InvalidResponseError extends Error {
  readonly path: string

  constructor(path: string, detail: string) {
    super(`Respons server tidak sesuai format (${path}): ${detail}`)
    this.name = 'InvalidResponseError'
    this.path = path
  }
}

export function buildUrl(path: string, query?: ApiRequest['query']): string {
  const params = new URLSearchParams()
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined) {
        params.set(key, value)
      }
    }
  }
  const search = params.toString()
  return `${API_BASE}${path}${search ? `?${search}` : ''}`
}

export const fetchTransport: Transport = async (req) => {
  const headers: Record<string, string> = { Accept: 'application/json' }
  let body: BodyInit | undefined
  if (req.form) {
    body = req.form
  } else if (req.json !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(req.json)
  }
  const res = await fetch(buildUrl(req.path, req.query), {
    method: req.method,
    headers,
    body,
    credentials: 'same-origin',
  })
  const text = await res.text()
  return { status: res.status, body: parseJson(text) }
}

const mockTransport: Transport = async (req) => {
  const mock = await import('./mock/server')
  return mock.handleMockRequest(req, fetchTransport)
}

let transportOverride: Transport | null = null

export function setTransportForTest(transport: Transport | null): void {
  transportOverride = transport
}

function pickTransport(path: string): Transport {
  if (transportOverride) {
    return transportOverride
  }
  if (import.meta.env.VITE_API_MOCK === 'true' && isMockedPath(path)) {
    return mockTransport
  }
  return fetchTransport
}

let unauthenticatedHandler: (() => void) | null = null

export function setUnauthenticatedHandler(handler: (() => void) | null): void {
  unauthenticatedHandler = handler
}

export function toApiError(res: ApiResponse): ApiError {
  const parsed = errorBodySchema.safeParse(res.body)
  if (parsed.success) {
    return new ApiError(res.status, parsed.data.error.code, parsed.data.error.message, true)
  }
  const code = fallbackCodes[res.status] ?? 'internal_error'
  return new ApiError(res.status, code, 'Terjadi kesalahan pada server.', false)
}

async function send(req: ApiRequest): Promise<ApiResponse> {
  let res: ApiResponse
  try {
    res = await pickTransport(req.path)(req)
  } catch {
    throw new NetworkError()
  }
  if (res.status >= 200 && res.status < 300) {
    return res
  }
  const error = toApiError(res)
  if (error.status === 401 && req.path !== '/auth/login') {
    unauthenticatedHandler?.()
  }
  throw error
}

export async function apiJson<S extends z.ZodType>(schema: S, req: ApiRequest): Promise<z.output<S>> {
  const res = await send(req)
  const parsed = schema.safeParse(res.body)
  if (!parsed.success) {
    throw new InvalidResponseError(req.path, parsed.error.message)
  }
  return parsed.data
}

export async function apiVoid(req: ApiRequest): Promise<void> {
  await send(req)
}
