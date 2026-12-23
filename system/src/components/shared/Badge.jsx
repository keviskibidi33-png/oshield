export function incidentStatusVariant(status) {
  if (status === 'resolved') return 'resolved'
  if (status === 'acknowledged') return 'acknowledged'
  if (status === 'awaiting_approval' || status === 'approved') return 'warning'
  if (status === 'rejected' || status === 'annulled' || status === 'cancelled') return 'offline'
  return 'critical'
}

export function Badge({ variant = 'default', children, className = '' }) {
  const variants = {
    critical: 'text-error',
    warning: 'text-tertiary',
    ok: 'text-success',
    acknowledged: 'text-secondary',
    resolved: 'text-success',
    offline: 'text-on-surface-variant',
    default: 'text-on-surface-variant',
  }

  return (
    <span className={`inline-flex items-center text-[11px] font-bold uppercase tracking-wider ${variants[variant] || variants.default} ${className}`}>
      {children}
    </span>
  )
}
