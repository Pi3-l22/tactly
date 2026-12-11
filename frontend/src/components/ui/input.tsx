import { Label as LabelPrimitive } from 'radix-ui'
import * as React from 'react'
import { cn } from '@/lib/utils'

const field =
  'w-full min-w-0 rounded-lg border border-input bg-card px-3 text-sm text-foreground shadow-xs transition-[border,box-shadow] outline-none placeholder:text-muted-foreground/70 focus-visible:border-primary/60 focus-visible:ring-3 focus-visible:ring-ring/40 disabled:opacity-50 aria-invalid:border-destructive'

export function Input({ className, ...props }: React.ComponentProps<'input'>) {
  return <input className={cn(field, 'h-9', className)} {...props} />
}

export function Textarea({ className, ...props }: React.ComponentProps<'textarea'>) {
  return (
    <textarea
      className={cn(field, 'min-h-20 resize-none py-2 leading-relaxed scrollbar-thin', className)}
      {...props}
    />
  )
}

export function Label({ className, ...props }: React.ComponentProps<typeof LabelPrimitive.Root>) {
  return (
    <LabelPrimitive.Root
      className={cn('text-[13px] font-medium text-foreground select-none', className)}
      {...props}
    />
  )
}

interface FieldProps {
  label?: React.ReactNode
  hint?: React.ReactNode
  error?: React.ReactNode
  className?: string
  children: React.ReactElement<{ id?: string }>
  action?: React.ReactNode
}

/** Field renders a labelled form control with hint and error text. */
export function Field({ label, hint, error, className, children, action }: FieldProps) {
  const generated = React.useId()
  const id = children.props.id ?? generated
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      {(label || action) && (
        <div className="flex min-h-5 items-center justify-between gap-2">
          {label && <Label htmlFor={id}>{label}</Label>}
          {action}
        </div>
      )}
      {React.cloneElement(children, { id })}
      {error ? (
        <p className="text-xs text-destructive">{error}</p>
      ) : hint ? (
        <p className="text-xs leading-relaxed text-muted-foreground">{hint}</p>
      ) : null}
    </div>
  )
}

type AutoTextareaProps = React.ComponentProps<'textarea'> & { maxRows?: number }

/** Auto-growing textarea used by the composer. */
export const AutoTextarea = React.forwardRef<HTMLTextAreaElement, AutoTextareaProps>(function AutoTextarea(
  { className, maxRows = 10, ...props },
  ref,
) {
  const inner = React.useRef<HTMLTextAreaElement | null>(null)
  React.useLayoutEffect(() => {
    const element = inner.current
    if (!element) return
    element.style.height = 'auto'
    const line = Number.parseFloat(getComputedStyle(element).lineHeight) || 22
    element.style.height = `${Math.min(element.scrollHeight, line * maxRows + 8)}px`
  })
  return (
    <textarea
      ref={(node) => {
        inner.current = node
        if (typeof ref === 'function') ref(node)
        else if (ref) ref.current = node
      }}
      rows={1}
      className={cn(
        'w-full resize-none bg-transparent text-[15px] leading-relaxed outline-none placeholder:text-muted-foreground/70 scrollbar-thin',
        className,
      )}
      {...props}
    />
  )
})
