import { Link, useLocation } from 'react-router-dom'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../shared/AIIcon'

export function BottomNavBar({ criticalCount = 0 }) {
  const { pathname } = useLocation()
  const { t } = useI18n()

  const tabs = [
    { path: '/', label: t('nav.dashboard'), icon: 'dashboard' },
    { path: '/nodes', label: t('nav.nodes'), icon: 'dns' },
    { path: '/logs', label: t('nav.logs'), icon: 'warning', badge: criticalCount },
    { path: '/assistant', label: t('nav.assistant'), icon: 'ai' },
    { path: '/settings', label: t('nav.settings'), icon: 'settings' },
  ]

  const isActive = (path) => (path === '/' ? pathname === '/' : pathname.startsWith(path))

  return (
    <nav
      aria-label="Mobile navigation"
      className="md:hidden fixed bottom-0 left-0 right-0 z-40 bg-surface-container-lowest/95 backdrop-blur-md border-t border-outline-variant pb-[env(safe-area-inset-bottom)]"
    >
      <div className="grid grid-cols-5 h-16">
        {tabs.map((tab) => {
          const active = isActive(tab.path)
          return (
            <Link
              key={tab.path}
              to={tab.path}
              className={`relative flex flex-col items-center justify-center gap-0.5 min-h-[48px] text-[10px] font-medium transition-colors ${
                active ? 'text-primary' : 'text-on-surface-variant'
              }`}
            >
              {tab.icon === 'ai' ? (
                <AIIcon size={22} />
              ) : (
                <span
                  className="material-symbols-outlined text-[22px]"
                  style={active ? { fontVariationSettings: "'FILL' 1" } : undefined}
                >
                  {tab.icon}
                </span>
              )}
              <span className="truncate max-w-[68px]">{tab.label}</span>
              {tab.badge > 0 && (
                <span className="absolute top-1.5 right-4 min-w-[16px] h-4 px-1 rounded-full bg-error text-on-error text-[9px] font-bold flex items-center justify-center">
                  {tab.badge > 99 ? '99+' : tab.badge}
                </span>
              )}
            </Link>
          )
        })}
      </div>
    </nav>
  )
}
