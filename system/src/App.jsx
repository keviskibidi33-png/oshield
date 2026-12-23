import { useEffect, useState } from 'react'
import { BrowserRouter, Routes, Route, Navigate, useNavigate } from 'react-router-dom'
import { TopNavBar } from './components/layout/TopNavBar'
import { BottomNavBar } from './components/layout/BottomNavBar'
import { LoginView } from './components/login/LoginView'
import { DashboardView } from './components/dashboard/DashboardView'
import { NodesView } from './components/nodes/NodesView'
import { LogsView } from './components/logs/LogsView'
import { IncidentView } from './components/logs/IncidentView'
import { SettingsView } from './components/settings/SettingsView'
import { TeamsView } from './components/teams/TeamsView'
import { EnrollDeviceView } from './features/devices/EnrollDeviceView'
import { ContingencyView } from './features/contingency/ContingencyView'
import { AssistantView } from './features/chat/AssistantView'
import { ChatDrawer } from './features/chat/ChatDrawer'
import { ApprovalsView } from './features/approvals/ApprovalsView'
import { AdminView } from './components/admin/AdminView'
import { AutomationsView } from './features/automations/AutomationsView'
import { AuthProvider, useAuth } from './contexts/AuthContext'
import { NotificationProvider } from './contexts/NotificationContext'
import { checkServerHealth, getApiBase } from './lib/api'
import { initPushNotifications } from './lib/push'

function ProtectedRoute({ children }) {
  const { user, loading, token } = useAuth()
  if (loading) return (
    <div className="min-h-screen bg-background flex items-center justify-center">
      <span className="material-symbols-outlined text-primary animate-spin" style={{ fontSize: 32 }}>progress_activity</span>
    </div>
  )
  if (!token || !user) return <Navigate to="/login" replace />
  return children
}

function AppShell() {
  const { user } = useAuth()
  const navigate = useNavigate()
  const [contingency, setContingency] = useState(false)
  const [chatOpen, setChatOpen] = useState(false)
  const [chatContext, setChatContext] = useState(null)

  useEffect(() => {
    if (!getApiBase()) return undefined
    let active = true
    checkServerHealth(4000).then((ok) => {
      if (active && !ok) setContingency(true)
    })
    const onUnreachable = () => setContingency(true)
    window.addEventListener('ozyshield:server-unreachable', onUnreachable)
    return () => {
      active = false
      window.removeEventListener('ozyshield:server-unreachable', onUnreachable)
    }
  }, [])

  useEffect(() => {
    if (!user) return
    initPushNotifications({
      onIncidentPush: (id) => navigate(`/incidents/${id}`),
      onVMDownPush: () => setContingency(true),
    })
  }, [user, navigate])

  useEffect(() => {
    const onActionQueued = () => {
      if (window.innerWidth >= 768) {
        setChatOpen(true)
      } else if (window.location.pathname !== '/assistant') {
        navigate('/assistant')
      }
    }
    window.addEventListener('ozyshield:action-queued', onActionQueued)
    return () => window.removeEventListener('ozyshield:action-queued', onActionQueued)
  }, [navigate])

  if (contingency) {
    return <ContingencyView onRecovered={() => setContingency(false)} />
  }

  return (
    <Routes>
      <Route path="/login" element={<LoginView />} />
      <Route path="/*" element={
        <ProtectedRoute>
          <div className="min-h-screen bg-background text-on-surface flex flex-col">
            <TopNavBar onOpenChat={() => setChatOpen((v) => !v)} chatOpen={chatOpen} />
            <div className="flex-1 flex min-w-0 pt-14 md:pt-16 pb-20 md:pb-0 bg-background">
              <main className="flex-1 min-w-0">
                <Routes>
                  <Route path="/" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 pb-12 min-h-full"><DashboardView /></div>} />
                  <Route path="/nodes" element={<NodesView />} />
                  <Route path="/nodes/:id" element={<NodesView />} />
                  <Route path="/logs" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 min-h-full"><LogsView /></div>} />
                  <Route path="/approvals" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 min-h-full"><ApprovalsView /></div>} />
                  <Route path="/admin" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 min-h-full"><AdminView /></div>} />
                  <Route path="/automations" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 min-h-full"><AutomationsView /></div>} />
                  <Route path="/incidents/:id" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 min-h-full"><IncidentView onOpenChat={(ctx) => { setChatContext(ctx || null); setChatOpen(true) }} /></div>} />
                  <Route path="/assistant" element={<AssistantView />} />
                  <Route path="/devices/enroll" element={<div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 min-h-full"><EnrollDeviceView /></div>} />
                  <Route path="/teams" element={<div className="min-h-full"><TeamsView /></div>} />
                  <Route path="/teams/:id" element={<div className="min-h-full"><TeamsView /></div>} />
                  <Route path="/settings" element={<SettingsView />} />
                </Routes>
              </main>
              <ChatDrawer open={chatOpen} onClose={() => setChatOpen(false)} incidentContext={chatContext} />
            </div>
            <BottomNavBar />
          </div>
        </ProtectedRoute>
      } />
    </Routes>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <NotificationProvider>
          <AppShell />
        </NotificationProvider>
      </AuthProvider>
    </BrowserRouter>
  )
}
