export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly retryAfterSeconds?: number

  constructor(status: number, code: string, message: string, retryAfterSeconds?: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.retryAfterSeconds = retryAfterSeconds
  }
}

export async function fetchJson<T>(
  path: string,
  options: { method?: string; body?: unknown } = {},
): Promise<T> {
  const init: RequestInit = {
    method: options.method ?? 'GET',
    headers: { Accept: 'application/json' },
  }
  if (options.body !== undefined) {
    init.headers = { ...init.headers, 'Content-Type': 'application/json' }
    init.body = JSON.stringify(options.body)
  }

  let res: Response
  try {
    res = await fetch(path, init)
  } catch {
    throw new ApiError(0, 'network_error', 'Tidak dapat terhubung ke server API lokal.')
  }

  let data: Record<string, unknown> | null = null
  const text = await res.text()
  try {
    data = text ? (JSON.parse(text) as Record<string, unknown>) : null
  } catch {
    data = null
  }

  if (!res.ok) {
    const code = typeof data?.code === 'string' ? data.code : ''
    const message =
      typeof data?.error === 'string' ? data.error : `Permintaan gagal (HTTP ${res.status}).`
    const retry =
      typeof data?.retry_after_seconds === 'number' ? data.retry_after_seconds : undefined
    throw new ApiError(res.status, code, message, retry)
  }
  return data as T
}
