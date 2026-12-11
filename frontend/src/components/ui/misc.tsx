import { Loader2 } from 'lucide-react'
import type * as React from 'react'
import { cn, colorFor, initials } from '@/lib/utils'

type Tone = 'muted' | 'primary' | 'success' | 'warning' | 'outline'

const tones: Record<Tone, string> = {
  muted: 'bg-muted text-muted-foreground',
  primary: 'bg-accent text-accent-foreground',
  success: 'bg-success/12 text-success',
  warning: 'bg-warning/15 text-warning',
  outline: 'border text-muted-foreground',
}

export function Badge({
  className,
  tone = 'muted',
  ...props
}: React.ComponentProps<'span'> & { tone?: Tone }) {
  return (
    <span
      className={cn(
        'inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] leading-4 font-medium whitespace-nowrap',
        tones[tone],
        className,
      )}
      {...props}
    />
  )
}

interface AvatarProps {
  name: string
  id: string
  color?: string
  size?: number
  className?: string
  icon?: React.ReactNode
}

export function Avatar({ name, id, color, size = 40, className, icon }: AvatarProps) {
  const background = colorFor(id || name, color)
  return (
    <span
      className={cn(
        'inline-flex shrink-0 items-center justify-center rounded-full font-semibold text-white select-none',
        className,
      )}
      style={{
        width: size,
        height: size,
        fontSize: size * 0.42,
        background: `linear-gradient(140deg, ${background}bb, ${background})`,
      }}
      aria-hidden
    >
      {icon ?? initials(name)}
    </span>
  )
}

export function Spinner({ className }: { className?: string }) {
  return <Loader2 className={cn('size-4 animate-spin', className)} />
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn('animate-pulse rounded-lg bg-muted', className)} />
}

export function Kbd({ children }: { children: React.ReactNode }) {
  return (
    <kbd className="rounded border bg-muted px-1.5 font-mono text-[10px] text-muted-foreground">
      {children}
    </kbd>
  )
}

export function Card({ className, ...props }: React.ComponentProps<'div'>) {
  return <div className={cn('rounded-2xl border bg-card text-card-foreground', className)} {...props} />
}

interface EmptyStateProps {
  icon?: React.ReactNode
  title: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactNode
  className?: string
}

export function EmptyState({ icon, title, description, action, className }: EmptyStateProps) {
  return (
    <div className={cn('flex flex-col items-center justify-center gap-3 px-6 py-10 text-center', className)}>
      {icon && (
        <div className="flex size-12 items-center justify-center rounded-2xl bg-muted text-muted-foreground [&_svg]:size-6">
          {icon}
        </div>
      )}
      <div className="space-y-1">
        <p className="font-medium">{title}</p>
        {description && (
          <p className="mx-auto max-w-sm text-[13px] leading-relaxed text-muted-foreground">{description}</p>
        )}
      </div>
      {action}
    </div>
  )
}

export function Logo({ size = 32, className }: { size?: number; className?: string }) {
  return (
    <svg viewBox="0 0 512 512" width={size} height={size} className={className} aria-hidden>
      <defs>
        <linearGradient id="tactly-logo" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#ff8a5c" />
          <stop offset="1" stopColor="#f0436b" />
        </linearGradient>
      </defs>
      <rect width="512" height="512" rx="116" fill="url(#tactly-logo)" />
      <path
        d="M256 112c-90 0-162 60-162 136 0 41 21 78 56 103l-13 54c-2 9 8 16 16 11l62-36c13 3 27 4 41 4 90 0 162-60 162-136S346 112 256 112z"
        fill="#fff"
      />
      <path d="M256 168l16 46 46 16-46 16-16 46-16-46-46-16 46-16z" fill="#f0436b" />
      <circle cx="330" cy="186" r="12" fill="#ff8a5c" />
    </svg>
  )
}
