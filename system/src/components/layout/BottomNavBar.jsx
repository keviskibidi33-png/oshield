import { Link, useLocation } from 'react-router-dom'
import { useI18n } from '../../contexts/I18nContext'
import { useAuth } from '../../contexts/AuthContext'

export function BottomNavBar({ criticalCount = 0 }) {
  const { pathname } = useLocation()
  const { t } = useI18n()
  const { isOwner } = useAuth()

  const tabs = [
    { path: '/', label: t('nav.dashboard'), icon: 'dashboard' },
    { path: '/nodes', label: t('nav.nodes'), icon: 'dns' },
    { path: '/logs', label: t('nav.logs'), icon: 'warning', badge: criticalCount },
    { path: '/approvals', label: t('nav.approvals'), icon: 'verified_user' },
    { path: '/automations', label: t('nav.automations'), icon: 'schedule', ownerOnly: true },
    { path: '/settings', label: t('nav.settings'), icon: 'settings' },
  ].filter((tab) => !tab.ownerOnly || isOwner)

  const isActive = (path) => (path === '/' ? pathname === '/' : pathname.startsWith(path))

  return (
    <nav
      aria-label="Mobile navigation"
      className="md:hidden fixed bottom-0 left-0 right-0 z-40 bg-surface-container-lowest/95 backdrop-blur-md border-t border-outline-variant pb-[env(safe-area-inset-bottom)]"
    >
      <div className={`grid ${isOwner ? 'grid-cols-6' : 'grid-cols-5'} h-[68px] mobile-nav-safe`}>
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
              <span
                className="material-symbols-outlined text-[22px]"
                style={active ? { fontVariationSettings: "'FILL' 1" } : undefined}
              >
                {tab.icon}
              </span>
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
