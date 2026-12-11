import { ApiError } from './api'
import { streamGenerate } from './platform'
import type { StreamEvent } from './types'

function sseResponse(chunks: string[]) {
  const encoder = new TextEncoder()
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk))
      controller.close()
    },
  })
  return new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
}

const message = {
  id: 'm1',
  contactID: '',
  role: 'me',
  content: '你好',
  source: 'generated',
  selected: 0,
  createdAt: '',
  updatedAt: '',
}

describe('streamGenerate (SSE)', () => {
  afterEach(() => vi.restoreAllMocks())

  it('parses events split across chunk boundaries', async () => {
    const done = JSON.stringify({
      type: 'done',
      streamID: 's',
      index: 0,
      result: { streamID: 's', output: message },
    })
    const payload = [
      `event: delta\ndata: ${JSON.stringify({ type: 'delta', streamID: 's', index: 0, delta: '你' })}\n\n`,
      `event: delta\ndata: ${JSON.stringify({ type: 'delta', streamID: 's', index: 0, delta: '好' })}\n\n`,
      `event: done\ndata: ${done}\n\n`,
    ].join('')
    // Split at awkward places, including inside multi-byte characters' JSON.
    const chunks = [payload.slice(0, 7), payload.slice(7, 61), payload.slice(61, 150), payload.slice(150)]
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse(chunks))
    const events: StreamEvent[] = []
    const result = await streamGenerate({ streamID: 's', contactID: '', mode: 'reply', text: 'hi' }, (e) =>
      events.push(e),
    )
    expect(events.filter((e) => e.type === 'delta').map((e) => e.delta)).toEqual(['你', '好'])
    expect(result.output.content).toBe('你好')
    const [, init] = vi.mocked(fetch).mock.calls[0]
    const headers = (init?.headers ?? {}) as Record<string, string>
    expect(headers['X-Tactly']).toBe('1')
    expect(headers.Accept).toBe('text/event-stream')
  })

  it('throws the streamed error envelope', async () => {
    const error = {
      type: 'error',
      streamID: 's',
      index: 0,
      error: { code: 'provider_unauthorized', message: 'bad key' },
    }
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([`data: ${JSON.stringify(error)}\n\n`]))
    await expect(
      streamGenerate({ streamID: 's', contactID: '', mode: 'reply' }, () => {}),
    ).rejects.toMatchObject({
      code: 'provider_unauthorized',
    })
  })

  it('maps JSON errors returned before streaming starts', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ error: { code: 'invalid_input', message: 'nope', field: 'text' } }), {
        status: 400,
      }),
    )
    const promise = streamGenerate({ streamID: 's', contactID: '', mode: 'reply' }, () => {})
    await expect(promise).rejects.toBeInstanceOf(ApiError)
    await expect(promise).rejects.toMatchObject({ code: 'invalid_input', field: 'text' })
  })
})
