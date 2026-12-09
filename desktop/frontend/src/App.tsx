import {useEffect, useMemo, useRef, useState} from 'react'
import {createPortal} from 'react-dom'
import {
  backend,
  Connect,
  CoreVersion,
  DeleteServer,
  Disconnect,
  EventsOff,
  EventsOn,
  ListServers,
  SaveServer,
  Status,
} from './api'
import Sidebar from './components/Sidebar'
import ServerDetail from './components/ServerDetail'
import AddServerModal from './components/AddServerModal'
import LogConsole, {LogEntry} from './components/LogConsole'
import Navigation, {View} from './components/Navigation'
import Connection from './components/Connection'
import DesktopPreferences from './components/DesktopPreferences'
import {UpdateNotice} from './components/UpdatePreferences'
import {desktop} from './desktop'
import {desktopSettings} from './desktopSettings'
import {watchStatus} from './status'
import {EMPTY_TRAFFIC_HISTORY, recordTraffic} from './trafficHistory'
import {tr} from './language'
import {useVKAccount} from './useVKAccount'
import ConfirmDialog, {type Confirmation} from './components/ConfirmDialog'
import {relayProvider} from './relaySource'
import VKCallsDialog from './components/VKCallsDialog'
import {appendVKCall} from './vkCalls'

const MAX_LOG_LINES = 500

const IDLE_STATUS: backend.Status & {authRequired: boolean; provider: string} = {
  provider: '',
  state: 'idle',
  streams: 0,
  total: 0,
  errMsg: '',
  txRate: 0,
  rxRate: 0,
  txTotal: 0,
  rxTotal: 0,
  serverId: '',
  captchaUrl: '',
  authRequired: false,
}

function sameServer(a: backend.Server | null, b: backend.Server | null): boolean {
  if (a === b) return true
  if (!a || !b) return false
  return JSON.stringify(a) === JSON.stringify(b)
}

export default function App() {
  const vk = useVKAccount()
  const [servers, setServers] = useState<backend.Server[]>([])
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [draft, setDraft] = useState<backend.Server | null>(null)
  const [status, setStatus] = useState<backend.Status>(IDLE_STATUS)
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [version, setVersion] = useState('')
  const [connectError, setConnectError] = useState('')
  const [creatingCalls, setCreatingCalls] = useState(false)
  const [profileDialogOpen, setProfileDialogOpen] = useState(false)
  const callProfile = useRef<backend.Server | null>(null)
  const [recoveryNotice, setRecoveryNotice] = useState('')
  const connectionRequest = useRef(0)
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null)
  const confirmationRef = useRef<Confirmation | null>(null)
  const confirm = (message: string, label = tr('Продолжить', 'Continue'), danger = false): Promise<boolean> => {
    if (confirmationRef.current) return Promise.resolve(false)
    return new Promise(resolve => {
      const request = {message, label, danger, resolve}
      confirmationRef.current = request
      setConfirmation(request)
    })
  }
  const answerConfirmation = (accepted: boolean) => {
    const request = confirmationRef.current
    confirmationRef.current = null
    setConfirmation(null)
    request?.resolve(accepted)
  }
  useEffect(() => () => { confirmationRef.current?.resolve(false) }, [])
  const [showAdd, setShowAdd] = useState(false)
  const [view, setView] = useState<View>('connect')
  const [settingsOpened, setSettingsOpened] = useState(false)
  const [settingsDialogOpen, setSettingsDialogOpen] = useState(false)
  const [pendingServerId, setPendingServerId] = useState<string | null>(null)
  const pending = pendingServerId !== null
  const [trafficHistory, setTrafficHistory] = useState(EMPTY_TRAFFIC_HISTORY)

  useEffect(() => {
    setTrafficHistory((history) => recordTraffic(history, status, performance.now()))
  }, [status])

  useEffect(() => {
    desktop().ProfileRecoveryNotice().then(setRecoveryNotice).catch(() => {})
    Promise.all([ListServers(), desktopSettings.load().catch(() => null)])
      .then(([list, settings]) => {
        setServers(list)
        const last = settings?.autoConnect ? settings.autoConnectServerId : localStorage.getItem('freeturn:selected-server')
        if (list.length > 0) setSelectedId(list.find((s) => s.id === last)?.id ?? list[0].id)
        if (settings?.autoConnectError) setConnectError(settings.autoConnectError)
      })
      .catch((e) => setConnectError(String(e)))
    CoreVersion().then(setVersion)
    const offStartupError = EventsOn('desktop:startup-error', (message: string) => setConnectError(message))
    const offState = watchStatus(
      Status,
      (listener) => {
        const offLifecycle = EventsOn('core:state', (status: backend.Status) => listener(status))
        const offStats = EventsOn('core:stats', (status: backend.Status) => listener(status, true))
        return () => {
          offLifecycle()
          offStats()
        }
      },
      setStatus,
    )
    const offLog = EventsOn('core:log', (l: LogEntry) =>
      setLogs((prev) => {
        const next = [...prev, l]
        return next.length > MAX_LOG_LINES ? next.slice(next.length - MAX_LOG_LINES) : next
      }),
    )
    return () => {
      offState()
      offStartupError()
      offLog()
      EventsOff('core:state', 'core:stats', 'core:log', 'core:captcha')
    }
  }, [])

  useEffect(() => {
    const saved = servers.find((s) => s.id === selectedId) ?? null
    // Preserve runtime profile fields not yet present in generated bindings.
    setDraft(saved ? {...saved, ...backend.Server.createFrom(saved)} as backend.Server : null)
  }, [selectedId, servers])

  const savedSelected = useMemo(() => servers.find((s) => s.id === selectedId) ?? null, [servers, selectedId])
  const dirty = !sameServer(draft, savedSelected)
  const accountConnectionSource = pending ? relayProvider(servers.find(s => s.id === pendingServerId) || savedSelected)
    : (status as backend.Status & {provider?:string}).provider || relayProvider(servers.find(s => s.id === status.serverId))

  const selectServer = async (id: string) => {
    if (id === selectedId) return true
    if (dirty && !await confirm(tr('Несохранённые изменения будут потеряны. Продолжить?', 'Unsaved changes will be lost. Continue?'))) return false
    setConnectError('')
    setSelectedId(id)
    localStorage.setItem('freeturn:selected-server', id)
    return true
  }

  const handleSave = async () => {
    if (!draft) return
    const saved = await SaveServer(draft)
    setServers((prev) => prev.map((s) => (s.id === saved.id ? saved : s)))
    setDraft(saved)
  }

  const handleDelete = async (id = draft?.id) => {
    const target = servers.find(server => server.id === id)
    if (!target || pending || (status.serverId === id && !['idle','error'].includes(status.state))) return
    if (!await confirm(tr('Удалить локальный профиль «{name}»? Сервер на VPS и его пользователи не будут удалены.', {name: target.name || target.peer}), tr('Удалить профиль', 'Delete profile'), true)) return
    try {
      await DeleteServer(target.id)
      setServers(prev => prev.filter(server => server.id !== target.id))
      if (selectedId === target.id) {
        setSelectedId(null)
        localStorage.removeItem('freeturn:selected-server')
      }
    } catch (e) { setConnectError(String(e)) }
  }

  const handleImport = async () => {
    if (dirty && !await confirm(tr('Несохранённые изменения будут потеряны. Продолжить?', 'Unsaved changes will be lost. Continue?'))) return false
    try {
      const imported = await desktop().ImportProfiles()
      if (!imported.length) return
      setServers(await ListServers())
      setSelectedId(imported[0].id)
      setRecoveryNotice('')
    } catch (e) { setConnectError(String(e)) }
  }

  const handleConnect = async (id = draft?.id, createdProfile?: backend.Server) => {
    // Creation may finish before React commits the last saved profile update.
    // Continue with the exact persisted result, never an older empty draft.
    const target = createdProfile || (id === draft?.id ? draft : servers.find(server => server.id === id))
    if (!target || pending || (relayProvider(target) === 'vk' && vk.busy)) return
    if (relayProvider(target) === 'vk' && vk.account && !vk.account.active) {
      await vk.signIn()
      return
    }
    if (id !== selectedId && !await selectServer(target.id)) return
    if (relayProvider(target) === 'vk' && !target.vkLinks?.some(link => link.trim())) {
      callProfile.current = target
      setCreatingCalls(true)
      return
    }
    const request = ++connectionRequest.current
    setConnectError('')
    setPendingServerId(target.id)
    try {
      if (!createdProfile && target.id === draft?.id && dirty) await handleSave()
      if (request !== connectionRequest.current) return
      // Connect always force-stops whatever was running first (a different
      // server, or a stuck half-failed attempt on this one), so no need to
      // orchestrate a separate Disconnect from here.
      await Connect(target.id)
    } catch (e) {
      if (request === connectionRequest.current) setConnectError(String(e))
    } finally {
      if (request === connectionRequest.current) setPendingServerId(null)
    }
  }

  const handleDisconnect = () => {
    connectionRequest.current++
    setPendingServerId(null)
    void Disconnect().catch(e => setConnectError(String(e)))
  }

  const changeView = (next: View) => {
    if (next === 'settings') setSettingsOpened(true)
    setView(next)
  }

  return (
    <div className="app-shell">
      <Navigation view={view} onChange={changeView} version={version} />
      <main className="workspace">
        {createPortal(<div className="notification-stack">
          {connectError && (
            <div className="app-error notice error" role="alert">
              <span>{connectError}</span>
              <button className="btn small ghost" onClick={() => setConnectError('')} aria-label={tr('Закрыть сообщение', 'Dismiss message')}>
                ×
              </button>
            </div>
          )}
          {recoveryNotice && <div className="notice info" role="status">
            <span>{recoveryNotice === 'recovered' ? tr('Профили восстановлены из резервной копии. Повреждённый файл сохранён отдельно.', 'Profiles recovered from backup. The damaged file was preserved separately.') : tr('Файл профилей повреждён. Исходные данные сохранены; откройте настройки восстановления.', 'Profile file damaged. Original data preserved; open recovery settings.')}</span>
            <button className="btn small" onClick={()=>changeView('settings')}>{tr('Настройки', 'Settings')}</button>
            <button className="btn small" onClick={()=>setRecoveryNotice('')} aria-label={tr('Закрыть сообщение', 'Dismiss message')}>×</button>
          </div>}
        </div>, document.body)}
        {view === 'connect' && (
          <Connection
            vkAccount={vk}
            servers={servers}
            selected={savedSelected}
            status={status}
            pending={pending}
            pendingServerId={pendingServerId}
            trafficHistory={trafficHistory}
            onSelect={selectServer}
            onConnect={() => { void handleConnect() }}
            onDisconnect={handleDisconnect}
            onAdd={() => setShowAdd(true)}
            onEdit={() => setView('servers')}
          />
        )}
        {settingsOpened && <DesktopPreferences vkAccount={vk} connected={(!['idle','error'].includes(status.state)||pending) && accountConnectionSource === 'vk'} version={version} active={view === 'settings'} servers={servers} selectedServerId={selectedId||undefined} onDialogChange={setSettingsDialogOpen} onProfilesRestored={async()=>{
          const list = await ListServers()
          setServers(list)
          setSelectedId(list.find(s=>s.id===selectedId)?.id ?? list[0]?.id ?? null)
          setRecoveryNotice('')
        }} />}
        {view === 'logs' && (
          <section className="logs-page">
            <header className="page-heading">
              <div>
                <span className="eyebrow">{tr('ДИАГНОСТИКА', 'DIAGNOSTICS')}</span>
                <h1>{tr('Журнал событий', 'Event log')}</h1>
              </div>
              <span className="muted">{tr('Последние {count} записей', {count: MAX_LOG_LINES})}</span>
            </header>
            <LogConsole lines={logs} onClear={() => setLogs([])} />
          </section>
        )}
        {view === 'servers' && (
          <div className="profiles-page">
            <Sidebar
              servers={servers}
              selectedId={selectedId}
              activeState={status.state}
              activeServerId={status.serverId}
              onSelect={selectServer}
              onAdd={() => setShowAdd(true)}
              onImport={handleImport}
              pendingServerId={pendingServerId}
              onConnect={id => { void handleConnect(id) }}
              onDisconnect={handleDisconnect}
              onDelete={id => { void handleDelete(id) }}
              onExport={id => { void desktop().ExportProfile(id).catch(e => setConnectError(String(e))) }}
            />
            <div className="main">
              {!draft ? (
                <div className="empty-state">
                  <p>{tr('Выберите сервер слева или добавьте новый, чтобы подключиться через free-turn-proxy.', 'Select a server on the left or add a new one to connect via free-turn-proxy.')}</p>
                </div>
              ) : (
                <ServerDetail
                  onDialogChange={setProfileDialogOpen}
                  server={draft}
                  dirty={dirty}
                  status={status}
                  isActive={status.serverId === draft.id}
                  pendingServerId={pendingServerId}
                  logs={logs}
                  onChange={setDraft}
                  onSave={() => {
                    handleSave().catch((e) => setConnectError(String(e)))
                  }}
                  onDelete={() => {
                    handleDelete().catch((e) => setConnectError(String(e)))
                  }}
                  onConnect={() => { void handleConnect() }}
                  onDisconnect={handleDisconnect}
                  onClearLogs={() => setLogs([])}
                />
              )}
            </div>
          </div>
        )}
      </main>
      <UpdateNotice onOpen={() => changeView('settings')} blocked={!!confirmation || showAdd || creatingCalls || profileDialogOpen || settingsDialogOpen || vk.busy || status.state === 'auth_required' || pending} />
      {confirmation && <ConfirmDialog request={confirmation} onAnswer={answerConfirmation} />}
      {creatingCalls && <VKCallsDialog forConnection onClose={() => {
        setCreatingCalls(false)
        callProfile.current = null
      }} onSuccess={() => {
        const saved = callProfile.current
        setCreatingCalls(false)
        callProfile.current = null
        if (saved) void handleConnect(saved.id, saved)
      }} onLink={async link => {
        const target = callProfile.current
        if (!target) throw new Error('Profile unavailable')
        const updated = appendVKCall(target, link)
        const saved = await SaveServer(updated)
        callProfile.current = saved
        setServers(prev => prev.map(s => s.id === saved.id ? saved : s))
        setDraft(saved)
      }} />}
      {showAdd && (
        <AddServerModal
          onClose={() => setShowAdd(false)}
          onCreated={(s) => {
            setServers((prev) => [...prev, s])
            setSelectedId(s.id)
            localStorage.setItem('freeturn:selected-server', s.id)
            setShowAdd(false)
          }}
        />
      )}
    </div>
  )
}
