import { useState, useRef, useEffect } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../../contexts/AuthContext'
import { useTheme } from '../../contexts/ThemeContext'
import { useI18n } from '../../contexts/I18nContext'
import { useNotifications } from '../../contexts/NotificationContext'
import { AIIcon } from '../shared/AIIcon'

export function TopNavBar({ onOpenChat, chatOpen = false }) {
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const { user, logout, isOwner } = useAuth()
  const { theme, setTheme } = useTheme()
  const { t, lang, setLang, formatRelativeTime } = useI18n()
  const { notifications, unreadCount, markAllRead, clearAll } = useNotifications()

  const [showNotif, setShowNotif] = useState(false)
  const [showUser, setShowUser] = useState(false)
  const notifRef = useRef(null)
  const userRef = useRef(null)

  useEffect(() => {
    const close = (e) => {
      if (notifRef.current && !notifRef.current.contains(e.target)) setShowNotif(false)
      if (userRef.current && !userRef.current.contains(e.target)) setShowUser(false)
    }
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [])

  const navItems = [
    { path: '/', label: t('nav.dashboard'), icon: 'dashboard' },
    { path: '/nodes', label: t('nav.nodes'), icon: 'dns' },
    { path: '/logs', label: t('nav.logs'), icon: 'warning' },
    { path: '/approvals', label: t('nav.approvals'), icon: 'verified_user' },
    { path: '/automations', label: t('nav.automations'), icon: 'schedule', ownerOnly: true },
    { path: '/teams', label: t('nav.teams'), icon: 'groups' },
    { path: '/settings', label: t('nav.settings'), icon: 'settings' },
  ].filter((item) => !item.ownerOnly || isOwner)

  const isActive = (path) => {
    if (path === '/') return pathname === '/'
    return pathname.startsWith(path)
  }

  return (
    <header className="fixed top-0 left-0 right-0 z-40 h-14 md:h-16 border-b border-outline-variant/75 bg-background/90 px-4 pt-[env(safe-area-inset-top)] backdrop-blur-xl md:px-7 flex items-center justify-between">
      <div className="flex min-w-0 items-center gap-4 xl:gap-8">
        <Link to="/" className="flex items-center gap-2.5">
          <div className="grid h-8 w-8 place-items-center rounded-[10px] border border-primary/20 bg-primary/10">
            <span className="material-symbols-outlined text-[18px] text-primary" style={{ fontVariationSettings: "'FILL' 1" }}>shield</span>
          </div>
          <span className="font-display text-[15px] font-bold tracking-tight text-on-surface">OzyShield</span>
        </Link>

        <nav className="hidden md:flex items-center gap-1">
          {navItems.map((item) => {
            const active = isActive(item.path)
            return (
              <Link
                key={item.path}
                to={item.path}
                aria-label={item.label}
                className={`relative px-2.5 py-2 rounded-lg text-[12px] font-semibold flex items-center gap-1.5 transition-colors ${
                  active
                    ? 'text-primary after:absolute after:inset-x-2 after:-bottom-[17px] after:h-[2px] after:rounded-full after:bg-primary'
                    : 'text-on-surface-variant hover:text-on-surface hover:bg-surface-container/70'
                }`}
              >
                <span className="material-symbols-outlined text-[18px]">{item.icon}</span>
                <span className="hidden lg:inline">{item.label}</span>
              </Link>
            )
          })}
        </nav>
      </div>

      <div className="flex items-center gap-2">
        {onOpenChat && (
          <button
            type="button"
            onClick={onOpenChat}
            aria-label={t('nav.assistant')}
            aria-expanded={chatOpen}
            title={t('nav.assistant')}
            className="flex min-h-[42px] min-w-[42px] items-center justify-center rounded-lg text-primary hover:bg-primary/10 transition-colors"
          >
            <AIIcon size={19} />
          </button>
        )}

        {/* Language toggle */}
        <button
          type="button"
          onClick={() => setLang(lang === 'es' ? 'en' : 'es')}
          aria-label={t('nav.language')}
          className="min-w-[42px] min-h-[42px] px-2 rounded-lg text-xs font-bold tracking-wide text-on-surface-variant hover:text-on-surface hover:bg-surface-container border border-outline-variant/70 transition-colors"
        >
          {lang.toUpperCase()}
        </button>

        {/* Notifications */}
        <div className="relative" ref={notifRef}>
          <button
            type="button"
            onClick={() => { setShowNotif(!showNotif); setShowUser(false); if (!showNotif) markAllRead() }}
            aria-label={t('nav.notifications')}
            className="relative min-w-[40px] min-h-[40px] rounded-lg flex items-center justify-center text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-colors"
          >
            <span className="material-symbols-outlined text-[20px]">notifications</span>
            {unreadCount > 0 && (
              <span className="absolute top-1.5 right-1.5 w-2 h-2 rounded-full bg-error animate-pulse" />
            )}
          </button>
          {showNotif && (
            <div className="absolute right-0 mt-2 w-80 max-w-[calc(100vw-2rem)] tonal-card rounded-xl shadow-xl p-3 z-50">
              <div className="flex items-center justify-between mb-2 pb-2 border-b border-outline-variant">
                <span className="text-xs font-semibold text-on-surface">{t('nav.notifications')}</span>
                {notifications.length > 0 && (
                  <button type="button" onClick={clearAll} className="text-[11px] text-primary hover:underline">
                    {t('nav.clearNotifications')}
                  </button>
                )}
              </div>
              {notifications.length === 0 ? (
                <p className="text-xs text-on-surface-variant py-4 text-center">{t('nav.noNotifications')}</p>
              ) : (
                <div className="space-y-2 max-h-64 overflow-y-auto custom-scrollbar">
                  {notifications.slice(0, 8).map((n) => (
                    <div key={n.id} className="p-2 rounded-lg bg-surface-container-low text-xs">
                      <div className="font-medium text-on-surface">{n.title}</div>
                      <div className="text-on-surface-variant text-[11px]">{formatRelativeTime(n.ts)}</div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* User & Theme Menu */}
        <div className="relative" ref={userRef}>
          <button
            type="button"
            onClick={() => { setShowUser(!showUser); setShowNotif(false) }}
            className="min-w-[40px] min-h-[40px] px-2 rounded-lg flex items-center gap-2 hover:bg-surface-container transition-colors"
          >
            <div className="w-8 h-8 rounded-full bg-primary/20 text-primary flex items-center justify-center text-xs font-bold border border-primary/30">
              {(user?.name || user?.email || 'O')[0].toUpperCase()}
            </div>
          </button>

          {showUser && (
            <div className="absolute right-0 mt-2 w-64 max-w-[calc(100vw-2rem)] tonal-card rounded-xl shadow-xl p-3 z-50 space-y-3">
              <div className="pb-2 border-b border-outline-variant">
                <div className="text-sm font-semibold text-on-surface truncate">{user?.name || 'Owner'}</div>
                <div className="text-xs text-on-surface-variant truncate">{user?.email || ''}</div>
                <span className="inline-block mt-1 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-primary/15 text-primary uppercase">
                  {isOwner ? t('nav.roleOwner') : t('nav.roleMember')}
                </span>
              </div>

              <div>
                <div className="text-[11px] font-semibold text-on-surface-variant uppercase mb-1.5">
                  {t('nav.appearance')}
                </div>
                <div className="grid grid-cols-3 gap-1 bg-surface-container-low p-1 rounded-lg">
                  {[
                    { id: 'dark', label: t('nav.themeDark'), icon: 'dark_mode' },
                    { id: 'light', label: t('nav.themeLight'), icon: 'light_mode' },
                    { id: 'system', label: t('nav.themeSystem'), icon: 'contrast' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setTheme(opt.id)}
                      className={`py-1.5 px-1 rounded-md text-[11px] font-medium flex flex-col items-center gap-0.5 transition-colors ${
                        theme === opt.id
                          ? 'bg-primary text-on-primary shadow-sm'
                          : 'text-on-surface-variant hover:text-on-surface'
                      }`}
                    >
                      <span className="material-symbols-outlined text-[15px]">{opt.icon}</span>
                      <span>{opt.label}</span>
                    </button>
                  ))}
                </div>
              </div>

              <div className="pt-1 border-t border-outline-variant space-y-1">
                <button
                  type="button"
                  onClick={() => { setShowUser(false); navigate('/teams') }}
                  className="w-full text-left px-2.5 py-2 rounded-lg text-xs text-on-surface hover:bg-surface-container flex items-center gap-2"
                >
                  <span className="material-symbols-outlined text-[16px]">groups</span>
                  {t('nav.teams')}
                </button>
                {isOwner && (
                  <button
                    type="button"
                    onClick={() => { setShowUser(false); navigate('/admin') }}
                    className="w-full text-left px-2.5 py-2 rounded-lg text-xs text-on-surface hover:bg-surface-container flex items-center gap-2"
                  >
                    <span className="material-symbols-outlined text-[16px]">manage_accounts</span>
                    {t('nav.admin')}
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => { setShowUser(false); navigate('/devices/enroll') }}
                  className="w-full text-left px-2.5 py-2 rounded-lg text-xs text-on-surface hover:bg-surface-container flex items-center gap-2"
                >
                  <span className="material-symbols-outlined text-[16px]">qr_code_scanner</span>
                  {t('nav.enrollDevice')}
                </button>
                <button
                  type="button"
                  onClick={() => { setShowUser(false); logout() }}
                  className="w-full text-left px-2.5 py-2 rounded-lg text-xs text-error hover:bg-error-container/20 flex items-center gap-2"
                >
                  <span className="material-symbols-outlined text-[16px]">logout</span>
                  {t('nav.logout')}
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </header>
  )
}
