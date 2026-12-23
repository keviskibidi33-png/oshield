import { useState, useCallback } from 'react'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useAuth } from '../../contexts/AuthContext'
import { useI18n } from '../../contexts/I18nContext'

export function TeamsView() {
  const { isOwner } = useAuth()
  const { t } = useI18n()
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  const fetchTeams = useCallback(() => api.get('/teams'), [])
  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: teams, loading, refetch } = usePolling(fetchTeams, 8000)
  const { data: incidents } = usePolling(fetchIncidents, 8000)

  const teamList = teams || []
  const incList = incidents || []

  async function handleCreate(e) {
    e.preventDefault()
    if (!name.trim() || busy) return
    setBusy(true)
    try {
      await api.post('/teams', { name: name.trim(), members: [] })
      setName('')
      await refetch()
    } finally {
      setBusy(false)
    }
  }

  async function handleDelete(id) {
    if (busy) return
    setBusy(true)
    try {
      await api.del(`/teams/${id}`)
      await refetch()
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 pb-12 space-y-6">
      <div>
        <h1 className="text-2xl md:text-3xl font-bold text-on-surface tracking-tight">{t('teams.title')}</h1>
        <p className="text-xs md:text-sm text-on-surface-variant mt-0.5">{t('teams.subtitle')}</p>
      </div>

      {isOwner && (
        <form onSubmit={handleCreate} className="flex flex-col gap-3 border-b border-outline-variant/80 py-4 sm:flex-row">
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('teams.namePlaceholder')}
            className="flex-1 min-h-[44px] px-3.5 py-2 rounded-xl bg-background border border-outline-variant text-sm text-on-surface outline-none focus:border-primary"
          />
          <button
            type="submit"
            disabled={busy || !name.trim()}
            className="min-h-[44px] px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold flex items-center justify-center gap-1.5 disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[18px]">group_add</span>
            {t('teams.create')}
          </button>
        </form>
      )}

      {loading && !teams ? (
        <div className="p-8 text-center text-xs text-on-surface-variant">{t('common.loading')}</div>
      ) : teamList.length === 0 ? (
        <div className="tonal-card p-8 rounded-2xl text-center text-xs text-on-surface-variant">{t('teams.noTeams')}</div>
      ) : (
        <div className="divide-y divide-outline-variant/80 border-y border-outline-variant/80">
          {teamList.map((team) => {
            const teamIncs = incList.filter((i) => i.assigned_team === team.name)
            const active = teamIncs.filter((i) => i.status !== 'resolved' && i.status !== 'annulled' && i.status !== 'rejected').length
            const resolved = teamIncs.filter((i) => i.status === 'resolved').length
            return (
              <div key={team.id} className="py-5 space-y-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <div className="w-10 h-10 rounded-xl bg-primary/10 text-primary flex items-center justify-center">
                      <span className="material-symbols-outlined">group</span>
                    </div>
                    <div>
                      <h2 className="text-base font-semibold text-on-surface">{team.name}</h2>
                      <p className="text-xs text-on-surface-variant">
                        {t('teams.membersCount', { count: (team.members || []).length })}
                      </p>
                    </div>
                  </div>
                  {isOwner && (
                    <button
                      type="button"
                      onClick={() => handleDelete(team.id)}
                      aria-label={t('teams.delete')}
                      className="grid min-h-10 min-w-10 place-items-center rounded-lg text-on-surface-variant hover:text-error hover:bg-error-container/20 focus-visible:ring-2 focus-visible:ring-error/40"
                    >
                      <span className="material-symbols-outlined text-[18px]">delete</span>
                    </button>
                  )}
                </div>

                <div className="grid grid-cols-2 gap-2 pt-3 border-t border-outline-variant/70 text-xs">
                  <div className="flex items-center gap-1.5 text-on-surface-variant">
                    <span className="material-symbols-outlined text-[16px] text-error">warning</span>
                    <span>{t('teams.activeIncidents')}: <strong className="text-on-surface">{active}</strong></span>
                  </div>
                  <div className="flex items-center gap-1.5 text-on-surface-variant">
                    <span className="material-symbols-outlined text-[16px] text-success">task_alt</span>
                    <span>{t('teams.resolvedIncidents')}: <strong className="text-on-surface">{resolved}</strong></span>
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
