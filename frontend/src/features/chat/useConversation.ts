import { useCallback, useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { type ApiError, api, toApiError } from '@/lib/api'
import { errorText, useT } from '@/lib/i18n'
import { copyText, newStreamID, streamGenerate } from '@/lib/platform'
import type { GenerateRequest, Message, Mode } from '@/lib/types'
import { useApp } from '@/stores/app'

export interface Pending {
  streamID: string
  mode: Mode
  request: GenerateRequest
  input?: Message
  texts: string[]
  finals: (string | undefined)[]
  error?: ApiError
  regenerateID?: string
}

export type SendOptions = Omit<GenerateRequest, 'streamID' | 'contactID'>

function upsert(list: Message[], message: Message): Message[] {
  const index = list.findIndex((m) => m.id === message.id)
  if (index === -1) return [...list, message]
  const next = list.slice()
  next[index] = message
  return next
}

/** useConversation owns the message list and running generations of one chat. */
export function useConversation(contactID: string) {
  const t = useT()
  const [messages, setMessages] = useState<Message[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [pending, setPending] = useState<Pending[]>([])
  const controllers = useRef(new Map<string, AbortController>())
  const autoCopy = useApp((s) => s.boot?.settings.autoCopy)
  const refreshQuick = useApp((s) => s.refreshQuick)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setMessages([])
    setPending([])
    api
      .messages(contactID)
      .then((page) => {
        if (cancelled) return
        setMessages(page.messages)
        setHasMore(page.hasMore)
      })
      .catch((error) => !cancelled && toast.error(toApiError(error).message))
      .finally(() => !cancelled && setLoading(false))
    return () => {
      cancelled = true
    }
  }, [contactID])

  useEffect(() => {
    const map = controllers.current
    return () => {
      for (const controller of map.values()) controller.abort()
      map.clear()
    }
  }, [])

  const loadMore = useCallback(async () => {
    const first = messages[0]
    if (!first) return
    const page = await api.messages(contactID, first.id)
    setMessages((prev) => [...page.messages, ...prev])
    setHasMore(page.hasMore)
  }, [contactID, messages])

  const patchPending = useCallback((streamID: string, update: (p: Pending) => Pending) => {
    setPending((prev) => prev.map((p) => (p.streamID === streamID ? update(p) : p)))
  }, [])

  const run = useCallback(
    async (request: GenerateRequest, existing?: Pending) => {
      const streamID = request.streamID
      const controller = new AbortController()
      controllers.current.set(streamID, controller)
      const entry: Pending = existing
        ? { ...existing, streamID, request, texts: [], finals: [], error: undefined }
        : {
            streamID,
            mode: request.mode,
            request,
            texts: [],
            finals: [],
            regenerateID: request.regenerateMessageID,
          }
      setPending((prev) => [...prev.filter((p) => p.streamID !== existing?.streamID), entry])
      try {
        const result = await streamGenerate(
          request,
          (event) => {
            switch (event.type) {
              case 'input':
                if (event.message) {
                  const input = event.message
                  setMessages((prev) => upsert(prev, input))
                  patchPending(streamID, (p) => ({ ...p, input }))
                }
                break
              case 'delta':
                patchPending(streamID, (p) => {
                  const texts = p.texts.slice()
                  texts[event.index] = (texts[event.index] ?? '') + (event.delta ?? '')
                  return { ...p, texts }
                })
                break
              case 'candidate':
                patchPending(streamID, (p) => {
                  const finals = p.finals.slice()
                  finals[event.index] = event.text
                  return { ...p, finals }
                })
                break
            }
          },
          controller.signal,
        )
        setMessages((prev) => {
          let next = prev
          if (result.input) next = upsert(next, result.input)
          return upsert(next, result.output)
        })
        setPending((prev) => prev.filter((p) => p.streamID !== streamID))
        if (autoCopy && result.output.role === 'me' && result.output.content) {
          if (await copyText(result.output.content)) toast.success(t('chat.autoCopied'))
        }
        void refreshQuick()
        return result
      } catch (error) {
        const apiError = toApiError(error)
        const validation = ['invalid_input', 'no_incoming_message', 'provider_not_configured'].includes(
          apiError.code,
        )
        if (apiError.code === 'cancelled' || validation) {
          setPending((prev) => prev.filter((p) => p.streamID !== streamID))
          if (validation) toast.error(errorText(t, apiError.code, apiError.message))
        } else {
          patchPending(streamID, (p) => ({ ...p, error: apiError }))
        }
        void refreshQuick()
        return undefined
      } finally {
        controllers.current.delete(streamID)
      }
    },
    [autoCopy, patchPending, refreshQuick, t],
  )

  const send = useCallback(
    (options: SendOptions) =>
      run({ ...options, streamID: newStreamID(), contactID: contactID === '_quick' ? '' : contactID }),
    [contactID, run],
  )

  const retry = useCallback(
    (entry: Pending) => {
      const request: GenerateRequest = { ...entry.request, streamID: newStreamID() }
      if (entry.input && !request.regenerateMessageID) {
        request.sourceMessageID = entry.input.id
        request.text = undefined
      }
      return run(request, entry)
    },
    [run],
  )

  const dismiss = useCallback((streamID: string) => {
    setPending((prev) => prev.filter((p) => p.streamID !== streamID))
  }, [])

  const cancel = useCallback((streamID: string) => {
    controllers.current.get(streamID)?.abort()
  }, [])

  const replaceMessage = useCallback((message: Message) => setMessages((prev) => upsert(prev, message)), [])
  const removeMessage = useCallback(
    (id: string) => setMessages((prev) => prev.filter((m) => m.id !== id)),
    [],
  )
  const appendMessages = useCallback(
    (list: Message[]) => {
      setMessages((prev) => list.reduce(upsert, prev))
      void refreshQuick()
    },
    [refreshQuick],
  )
  const clear = useCallback(() => {
    setMessages([])
    setPending([])
  }, [])

  return {
    messages,
    hasMore,
    loading,
    pending,
    busy: pending.some((p) => !p.error),
    loadMore,
    send,
    retry,
    cancel,
    dismiss,
    replaceMessage,
    removeMessage,
    appendMessages,
    clear,
  }
}

export type Conversation = ReturnType<typeof useConversation>
