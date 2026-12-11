import type {
  ApiErrorBody,
  BackupPreview,
  Bootstrap,
  Contact,
  Extraction,
  GenerateRequest,
  GenerateResult,
  LearningSample,
  LearningStatus,
  Message,
  Meta,
  ModelInfo,
  Profile,
  Provider,
  SearchResult,
  Settings,
  StoreStats,
  Style,
  StylePack,
  TestResult,
} from './types'

/** ApiError carries the stable backend error envelope. */
export class ApiError extends Error {
  readonly code: string
  readonly detail?: string
  readonly field?: string
  readonly status: number

  constructor(body: ApiErrorBody, status: number) {
    super(body.message)
    this.code = body.code
    this.detail = body.detail
    this.field = body.field
    this.status = status
  }
}

export function toApiError(error: unknown): ApiError {
  if (error instanceof ApiError) return error
  if (error instanceof DOMException && error.name === 'AbortError') {
    return new ApiError({ code: 'cancelled', message: 'Cancelled' }, 499)
  }
  const message = error instanceof Error ? error.message : String(error)
  return new ApiError({ code: 'network_error', message }, 0)
}

type Unauthorized = () => void
let onUnauthorized: Unauthorized = () => {}
export function setUnauthorizedHandler(handler: Unauthorized) {
  onUnauthorized = handler
}

async function parseError(response: Response): Promise<ApiError> {
  try {
    const body = (await response.json()) as { error?: ApiErrorBody }
    if (body.error) return new ApiError(body.error, response.status)
  } catch {
    // fall through
  }
  return new ApiError({ code: 'http_error', message: `HTTP ${response.status}` }, response.status)
}

export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  let response: Response
  try {
    response = await fetch(path, {
      method,
      headers: { 'Content-Type': 'application/json', 'X-Tactly': '1' },
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: 'same-origin',
      signal,
    })
  } catch (error) {
    throw toApiError(error)
  }
  if (!response.ok) {
    const error = await parseError(response)
    if (response.status === 401 && error.code === 'unauthenticated' && !path.startsWith('/api/auth')) {
      onUnauthorized()
    }
    throw error
  }
  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}

const get = <T>(path: string) => request<T>('GET', path)
const post = <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {})
const put = <T>(path: string, body: unknown) => request<T>('PUT', path, body)
const patch = <T>(path: string, body: unknown) => request<T>('PATCH', path, body)
const del = <T = void>(path: string) => request<T>('DELETE', path)

const conv = (contactID: string) => `/api/conversations/${encodeURIComponent(contactID || '_quick')}`

export const api = {
  meta: () => get<Meta>('/api/meta'),
  login: (password: string) => post<void>('/api/auth/login', { password }),
  logout: () => post<void>('/api/auth/logout'),
  bootstrap: () => get<Bootstrap>('/api/bootstrap'),

  saveSettings: (settings: Settings) => put<Settings>('/api/settings', settings),
  saveProfile: (profile: Profile) => put<Profile>('/api/profile', profile),

  saveProvider: (provider: Partial<Provider> & { apiKey?: string }) =>
    provider.id
      ? put<Provider>(`/api/providers/${provider.id}`, provider)
      : post<Provider>('/api/providers', provider),
  deleteProvider: (id: string) => del(`/api/providers/${id}`),
  listModels: (probe: ProviderProbe) => post<ModelInfo[]>('/api/providers/models', probe),
  testProvider: (probe: ProviderProbe) => post<TestResult>('/api/providers/test', probe),

  contacts: () => get<Contact[]>('/api/contacts'),
  saveContact: (contact: Partial<Contact>) =>
    contact.id
      ? put<Contact>(`/api/contacts/${contact.id}`, contact)
      : post<Contact>('/api/contacts', contact),
  deleteContact: (id: string) => del(`/api/contacts/${id}`),

  styles: () => get<Style[]>('/api/styles'),
  saveStyle: (style: Partial<Style>) =>
    style.id ? put<Style>(`/api/styles/${style.id}`, style) : post<Style>('/api/styles', style),
  deleteStyle: (id: string) => del(`/api/styles/${id}`),
  exportStyles: (ids: string[]) => post<StylePack>('/api/styles/export', { ids }),
  importStyles: (pack: StylePack) => post<Style[]>('/api/styles/import', pack),

  messages: (contactID: string, before?: string, limit = 80) =>
    get<{ messages: Message[]; hasMore: boolean }>(
      `${conv(contactID)}/messages?limit=${limit}${before ? `&before=${encodeURIComponent(before)}` : ''}`,
    ),
  addMessages: (
    contactID: string,
    messages: { role: 'them' | 'me'; content: string }[],
    source?: 'manual' | 'imported',
  ) => post<Message[]>(`${conv(contactID)}/messages`, { messages, source }),
  clearMessages: (contactID: string) => del(`${conv(contactID)}/messages`),
  updateMessage: (id: string, body: { content?: string; selected?: number; role?: 'them' | 'me' }) =>
    patch<Message>(`/api/messages/${id}`, body),
  deleteMessage: (id: string) => del(`/api/messages/${id}`),
  adopt: (id: string) => post<{ message: Message; learning: LearningStatus }>(`/api/messages/${id}/adopt`),
  search: (query: string) => get<SearchResult[]>(`/api/search?q=${encodeURIComponent(query)}`),

  generate: (body: GenerateRequest) => post<GenerateResult>('/api/generate', body),
  cancel: (streamID: string) => post<void>('/api/generate/cancel', { streamID }),
  extract: (images: { mime: string; data: string }[]) => post<Extraction>('/api/vision/extract', { images }),

  learning: () => get<LearningStatus>('/api/learning'),
  clearLearning: () => del<LearningStatus>('/api/learning'),
  rebuildLearning: () => post<LearningStatus>('/api/learning/rebuild'),
  samples: (limit = 50, offset = 0) =>
    get<LearningSample[]>(`/api/learning/samples?limit=${limit}&offset=${offset}`),
  deleteSample: (id: string) => del<LearningStatus>(`/api/learning/samples/${id}`),

  saveBackup: (password: string, includeKeys: boolean) =>
    post<{ path: string; saved: boolean }>('/api/backup/save', { password, includeKeys }),
  previewBackup: (data: string, password: string) =>
    post<BackupPreview>('/api/backup/preview', { data, password }),
  importBackup: (data: string, password: string, mode: 'merge' | 'replace') =>
    post<BackupPreview>('/api/backup/import', { data, password, mode }),
  stats: () => get<StoreStats>('/api/data/stats'),
  reset: () => post<void>('/api/data/reset', { confirm: 'RESET' }),
  openDataDir: () => post<void>('/api/data/open'),
  openURL: (url: string) => post<void>('/api/open-url', { url }),
}

export interface ProviderProbe {
  providerID?: string
  draft?: Partial<Provider>
  apiKey?: string
  model?: string
}

/** Downloads a backup through the browser (server mode). */
export async function downloadBackup(password: string, includeKeys: boolean): Promise<void> {
  const response = await fetch('/api/backup/export', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Tactly': '1' },
    body: JSON.stringify({ password, includeKeys }),
    credentials: 'same-origin',
  })
  if (!response.ok) throw await parseError(response)
  const disposition = response.headers.get('Content-Disposition') ?? ''
  const name = /filename="([^"]+)"/.exec(disposition)?.[1] ?? 'tactly-backup.tactly'
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = name
  document.body.append(anchor)
  anchor.click()
  anchor.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
