import { ApiError, api, toApiError } from './api'
import type { GenerateRequest, GenerateResult, StreamEvent } from './types'

let desktop = false

export function setDesktop(value: boolean) {
  desktop = value
}

export function isDesktop() {
  return desktop
}

/** Opens an external link: native browser on desktop, new tab on the web. */
export function openExternal(url: string) {
  if (desktop) {
    void api.openURL(url)
  } else {
    window.open(url, '_blank', 'noopener,noreferrer')
  }
}

/** Copies text, falling back to execCommand on insecure origins (LAN HTTP). */
export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // fall back below
  }
  const area = document.createElement('textarea')
  area.value = text
  area.setAttribute('readonly', '')
  area.style.position = 'fixed'
  area.style.opacity = '0'
  document.body.append(area)
  area.select()
  let ok = false
  try {
    ok = document.execCommand('copy')
  } catch {
    ok = false
  }
  area.remove()
  return ok
}

export async function readClipboard(): Promise<string> {
  try {
    if (navigator.clipboard?.readText) return await navigator.clipboard.readText()
  } catch {
    // permission denied
  }
  return ''
}

export function fileToBase64(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = String(reader.result)
      resolve(result.slice(result.indexOf(',') + 1))
    }
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

export function newStreamID() {
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

type Listener = (event: StreamEvent) => void
const listeners = new Map<string, Listener>()
let wailsReady: Promise<void> | null = null

function ensureWailsListener(): Promise<void> {
  if (!wailsReady) {
    wailsReady = import('@wailsio/runtime').then(({ Events }) => {
      Events.On('tactly:generate', (event) => {
        let data = event.data as unknown
        if (Array.isArray(data) && data.length === 1) data = data[0]
        const payload = data as StreamEvent
        listeners.get(payload?.streamID)?.(payload)
      })
    })
  }
  return wailsReady
}

/**
 * Runs a generation and reports progress. The desktop shell streams through
 * Wails events (its asset server cannot stream HTTP responses on Windows);
 * the web build uses Server-Sent Events over fetch.
 */
export async function streamGenerate(
  body: GenerateRequest,
  onEvent: Listener,
  signal?: AbortSignal,
): Promise<GenerateResult> {
  if (desktop) {
    await ensureWailsListener()
    listeners.set(body.streamID, onEvent)
    const abort = () => void api.cancel(body.streamID)
    signal?.addEventListener('abort', abort)
    try {
      return await api.generate(body)
    } finally {
      listeners.delete(body.streamID)
      signal?.removeEventListener('abort', abort)
    }
  }
  return generateSSE(body, onEvent, signal)
}

async function generateSSE(
  body: GenerateRequest,
  onEvent: Listener,
  signal?: AbortSignal,
): Promise<GenerateResult> {
  let response: Response
  try {
    response = await fetch('/api/generate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream', 'X-Tactly': '1' },
      body: JSON.stringify(body),
      credentials: 'same-origin',
      signal,
    })
  } catch (error) {
    throw toApiError(error)
  }
  if (!response.ok || !response.body) {
    // Errors before streaming starts use the JSON envelope.
    try {
      const payload = (await response.json()) as { error: { code: string; message: string } }
      throw new ApiError(payload.error, response.status)
    } catch (error) {
      throw toApiError(error)
    }
  }
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let result: GenerateResult | undefined
  let failure: StreamEvent['error']
  const handle = (chunk: string) => {
    const data = chunk
      .split('\n')
      .filter((line) => line.startsWith('data:'))
      .map((line) => line.slice(5).trimStart())
      .join('\n')
    if (!data) return
    const event = JSON.parse(data) as StreamEvent
    if (event.type === 'done' && event.result) result = event.result
    if (event.type === 'error') failure = event.error
    onEvent(event)
  }
  try {
    for (;;) {
      const { value, done } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      let index = buffer.indexOf('\n\n')
      while (index >= 0) {
        handle(buffer.slice(0, index))
        buffer = buffer.slice(index + 2)
        index = buffer.indexOf('\n\n')
      }
    }
    if (buffer.trim()) handle(buffer)
  } catch (error) {
    throw toApiError(error)
  }
  if (failure) throw new ApiError(failure, 502)
  if (!result) throw new ApiError({ code: 'cancelled', message: 'Cancelled' }, 499)
  return result
}
