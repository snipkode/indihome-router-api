import type { ReactNode } from 'react'
import { AlertTriangle } from 'lucide-react'

export function Panel({
  title,
  subtitle,
  badge,
  tools,
  children,
  className = '',
  testId,
}: {
  title: string
  subtitle?: string
  badge?: ReactNode
  tools?: ReactNode
  children: ReactNode
  className?: string
  testId?: string
}) {
  return (
    <section className={`panel ${className}`} data-testid={testId}>
      <header className="panel-head">
        <div>
          <h2>{title}</h2>
          {subtitle && <p className="muted small">{subtitle}</p>}
        </div>
        <div className="head-tools">
          {badge}
          {tools}
        </div>
      </header>
      <div className="panel-body">{children}</div>
    </section>
  )
}

export function Chip({
  children,
  tone = '',
  className = '',
}: {
  children: ReactNode
  tone?: string
  className?: string
}) {
  return <span className={`chip ${tone ? `chip-${tone}` : ''} ${className}`}>{children}</span>
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>
}

export function KV({
  label,
  value,
  mono = false,
}: {
  label: string
  value: ReactNode
  mono?: boolean
}) {
  return (
    <div className="kv">
      <div className="k">{label}</div>
      <div className={`v${mono ? ' mono' : ''}`}>{value}</div>
    </div>
  )
}

export function StatTile({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="stat-tile">
      <div className="k">{label}</div>
      <div className="v">{value}</div>
    </div>
  )
}

export function Meter({
  width,
  tone = 'ok',
  large = false,
}: {
  width: number
  tone?: 'ok' | 'warn' | 'err'
  large?: boolean
}) {
  return (
    <div className={`meter${large ? ' lg' : ''}${tone !== 'ok' ? ` meter-${tone}` : ''}`}>
      <span style={{ width: `${Math.max(2, Math.min(100, width)).toFixed(1)}%` }} />
    </div>
  )
}

export function Warning({
  children,
  className = '',
  testId,
}: {
  children: ReactNode
  className?: string
  testId?: string
}) {
  return (
    <div className={`alert alert-warn ${className}`} data-testid={testId}>
      <AlertTriangle size={17} aria-hidden="true" />
      <span>{children}</span>
    </div>
  )
}

export function Subhead({ children }: { children: ReactNode }) {
  return <div className="subhead">{children}</div>
}
