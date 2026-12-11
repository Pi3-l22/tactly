import { fireEvent, render, screen } from '@testing-library/react'
import { TooltipProvider } from '@/components/ui/menu'
import type { Style } from '@/lib/types'
import { Composer, type ComposerState } from './Composer'

const styles: Style[] = [
  {
    id: 'high-empathy',
    name: '高情商',
    nameEn: 'Tactful',
    summary: '',
    icon: '🤝',
    category: 'standard',
    policy: 'inherit',
    builtin: true,
  },
]

function setup(overrides: Partial<ComposerState> = {}, sendShortcut: 'enter' | 'mod-enter' = 'enter') {
  const onSend = vi.fn()
  const state: ComposerState = {
    mode: 'reply',
    styleID: 'high-empathy',
    length: 'medium',
    customMin: 20,
    customMax: 60,
    candidates: 2,
    ...overrides,
  }
  render(
    <TooltipProvider>
      <Composer
        state={state}
        onStateChange={() => {}}
        styles={styles}
        busy={false}
        sendShortcut={sendShortcut}
        onSend={onSend}
        onStop={() => {}}
        onPasteImages={() => {}}
        onImportScreenshot={() => {}}
        onRecord={() => {}}
      />
    </TooltipProvider>,
  )
  return { onSend, textarea: screen.getByRole('textbox') as HTMLTextAreaElement }
}

describe('Composer', () => {
  beforeAll(() => {
    Object.defineProperty(navigator, 'language', { value: 'en-US', configurable: true })
  })

  it('sends on Enter with the current options', () => {
    const { onSend, textarea } = setup()
    fireEvent.change(textarea, { target: { value: '  今天好累  ' } })
    fireEvent.keyDown(textarea, { key: 'Enter' })
    expect(onSend).toHaveBeenCalledWith(
      expect.objectContaining({ mode: 'reply', text: '今天好累', styleID: 'high-empathy', candidates: 2 }),
    )
    expect(textarea.value).toBe('')
  })

  it('does not send while an IME composition is active', () => {
    const { onSend, textarea } = setup()
    fireEvent.change(textarea, { target: { value: 'jintian' } })
    fireEvent.keyDown(textarea, { key: 'Enter', isComposing: true, keyCode: 229 })
    expect(onSend).not.toHaveBeenCalled()
  })

  it('keeps Shift+Enter for new lines', () => {
    const { onSend, textarea } = setup()
    fireEvent.change(textarea, { target: { value: 'line' } })
    fireEvent.keyDown(textarea, { key: 'Enter', shiftKey: true })
    expect(onSend).not.toHaveBeenCalled()
  })

  it('requires Ctrl/⌘+Enter when configured', () => {
    const { onSend, textarea } = setup({}, 'mod-enter')
    fireEvent.change(textarea, { target: { value: 'hello' } })
    fireEvent.keyDown(textarea, { key: 'Enter' })
    expect(onSend).not.toHaveBeenCalled()
    fireEvent.keyDown(textarea, { key: 'Enter', ctrlKey: true })
    expect(onSend).toHaveBeenCalledTimes(1)
  })

  it('allows an empty reply (answers the latest message) but not an empty polish', () => {
    const reply = setup()
    fireEvent.keyDown(reply.textarea, { key: 'Enter' })
    expect(reply.onSend).toHaveBeenCalledWith(expect.objectContaining({ mode: 'reply', text: undefined }))
  })

  it('blocks sending an empty polish request', () => {
    const polish = setup({ mode: 'polish' })
    fireEvent.keyDown(polish.textarea, { key: 'Enter' })
    expect(polish.onSend).not.toHaveBeenCalled()
  })
})
