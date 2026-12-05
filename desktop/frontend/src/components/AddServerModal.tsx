import Icon from './Icon'
import {useEffect, useState} from 'react'
import {backend, ImportLink, NewServer, ParseLink, SaveServer} from '../api'
import CreateServerWizard from './CreateServerWizard'
import {tr} from '../language'
import {useDialogFocus} from '../useDialogFocus'
import {selectRelaySource, relayLinkError, type RelaySource} from '../relaySource'
import RelaySourceChoice from './RelaySourceChoice'

interface Props {
  onClose: () => void
  onCreated: (s: backend.Server) => void
}

export default function AddServerModal({onClose, onCreated}: Props) {
  const dialog = useDialogFocus(onClose)
  const [tab, setTab] = useState<'link' | 'manual' | 'deploy'>('link')
  // null means "use the imported name"; an explicit edit belongs to the user.
  const [name, setName] = useState<string | null>(null)
  const [vkLink, setVkLink] = useState('')
  const [manualSource, setManualSource] = useState<RelaySource>('vk')
  const [otherCallLink, setOtherCallLink] = useState('')
  const [peer, setPeer] = useState('')
  const [linkText, setLinkText] = useState('')
  const [preview, setPreview] = useState<backend.ShareLink | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setPreview(null)
    setError('')
    if (tab !== 'link' || linkText.trim() === '') return
    let active = true
    const t = setTimeout(() => {
      ParseLink(linkText.trim())
        .then(value => { if (active) setPreview(value) })
        .catch((e) => { if (active) setError(String(e)) })
    }, 250)
    return () => { active = false; clearTimeout(t) }
  }, [linkText, tab])

  const includedVKLink = preview?.vkLink || ''
  const profileName = name ?? (tab === 'link' ? preview?.name || '' : '')
  const importSource = preview?.provider === 'workspace' ? 'workspace' : preview?.provider === 'direct' ? 'direct' : 'vk'
  const source = tab === 'manual' ? manualSource : importSource
  const linkError = relayLinkError({provider: source, relaySource: source, vkLinks: [tab === 'link' ? includedVKLink || vkLink : vkLink]})

  const submitLink = async () => {
    setBusy(true)
    setError('')
    try {
      let base = await NewServer()
      if (importSource === 'vk' || importSource === 'workspace') base = selectRelaySource(base, importSource)
      base.name = profileName
      if (vkLink.trim()) base.vkLinks = [vkLink.trim()]
      const saved = await ImportLink(linkText.trim(), base)
      onCreated(saved)
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy(false)
    }
  }

  const submitManual = async () => {
    setBusy(true)
    setError('')
    try {
      let base = await NewServer()
      base = selectRelaySource(base, manualSource)
      Object.assign(base, {otherRelayLinks: otherCallLink.trim() ? [otherCallLink.trim()] : []})
      base.name = profileName
      base.peer = peer.trim()
      if (vkLink.trim()) base.vkLinks = [vkLink.trim()]
      const saved = await SaveServer(base)
      onCreated(saved)
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div ref={dialog} tabIndex={-1} className={'modal'+(tab==='deploy'?' deployment-modal':'')} role="dialog" aria-modal="true" aria-labelledby="add-server-title" onClick={(e) => e.stopPropagation()}>
        <div className="modal-heading"><h2 id="add-server-title">{tr('Добавить сервер', 'Add server')}</h2><button type="button" className="btn ghost modal-close" aria-label={tr('Закрыть', 'Close')} onClick={onClose}><Icon name="close" size={18} /></button></div>
        <div className="tabs" role="group" aria-label={tr('Способ добавления сервера', 'How to add the server')}>
          <button type="button" className={'tab' + (tab === 'link' ? ' active' : '')} aria-pressed={tab==='link'} onClick={() => setTab('link')}>
            {tr('Вставить ссылку', 'Paste a link')}
          </button>
          <button type="button" className={'tab' + (tab === 'manual' ? ' active' : '')} aria-pressed={tab==='manual'} onClick={() => setTab('manual')}>
            {tr('Вручную', 'Manual')}
          </button>
          <button type="button" className={'tab' + (tab === 'deploy' ? ' active' : '')} aria-pressed={tab==='deploy'} onClick={() => setTab('deploy')}>
            {tr('Новый VPS', 'New VPS')}
          </button>
        </div>

        {tab === 'deploy' && <CreateServerWizard onCreated={onCreated} />}

        {tab !== 'deploy' && error && <div className="notice error">{error}</div>}

        {tab !== 'deploy' && (
          <div className="field">
            <label htmlFor="import-profile-name">{tr('Имя', 'Name')}</label>
            <input id="import-profile-name" type="text" value={profileName} onChange={(e) => setName(e.target.value)} placeholder={tr('Мой сервер', 'My server')} />
          </div>
        )}

        {tab === 'link' && (
          <>
            <div className="field">
              <label>{tr('freeturn:// ссылка от владельца сервера', 'freeturn:// link from the server owner')}</label>
              <textarea value={linkText} onChange={(e) => setLinkText(e.target.value)} placeholder="freeturn://..." />
            </div>
            {importSource !== 'direct' && <div className="field">
              <label htmlFor="import-vk-link">{importSource === 'workspace' ? tr('Гостевая ссылка VK Workspace', 'VK Workspace guest link') : includedVKLink ? tr('Ссылка на звонок VK Calls из профиля', 'VK Calls link included in the profile') : tr('Ваша ссылка на звонок VK Calls', 'Your VK Calls link')}</label>
              <input id="import-vk-link" type="text" value={includedVKLink || vkLink} readOnly={!!includedVKLink} aria-describedby={includedVKLink ? 'import-vk-note' : undefined} onChange={(e) => setVkLink(e.target.value)} placeholder={importSource === 'workspace' ? 'https://calls.myteam.mail.ru/join/...' : 'https://vk.ru/call/join/...'} />
              {includedVKLink && <p id="import-vk-note" className="settings-note">{tr('Владелец включил эту ссылку в профиль. Она будет сохранена при импорте; изменить её можно в настройках профиля.', 'The owner included this link in the profile. It will be saved on import; you can change it in the profile settings.')}</p>}
              <p className="settings-note">{importSource === 'workspace' ? tr('Гостевой вход Workspace: аккаунт VK и cookies не нужны.', 'Workspace guest access: no VK account or cookies needed.') : tr('Для VK Calls понадобится ваш аккаунт VK.', 'VK Calls will require your VK account.')}</p>
            </div>}
            {linkError && <p className="notice error" role="alert">{linkError}</p>}
            {preview && (
              <div className="notice info">
                peer {preview.peer}, {tr('обфускация', 'obfuscation')} {preview.obfProfile || 'none'}
                {preview.name ? tr(', имя владельца: {name}', {name: preview.name}) : ''}
                <br />
                {preview.wgConf
                  ? tr('В ссылке есть WireGuard-конфиг — после импорта подключение в один клик (встроенный VPN).', 'The link includes a WireGuard configuration — connect with one click after import (built-in VPN).')
                  : tr('WireGuard-конфига в ссылке нет — будет режим реле (нужен отдельный WireGuard/AmneziaWG-клиент).', 'No WireGuard configuration in the link — relay mode requires a separate WireGuard/AmneziaWG client.')}
              </div>
            )}
            <div className="modal-actions">
              <button className="btn" onClick={onClose}>
                {tr('Отмена', 'Cancel')}
              </button>
              <button className="btn primary" disabled={!preview || busy || !!linkError} onClick={submitLink}>
                {tr('Импортировать', 'Import')}
              </button>
            </div>
          </>
        )}
        {tab === 'manual' && (
          <>
            <div className="field">
              <label>{tr('Адрес сервера (peer), host:port', 'Server address (peer), host:port')}</label>
              <input type="text" value={peer} onChange={(e) => setPeer(e.target.value)} placeholder="1.2.3.4:56000" />
            </div>
            <RelaySourceChoice source={manualSource} disabled={busy} onChange={kind => {
              if (kind !== manualSource) { setOtherCallLink(vkLink); setVkLink(otherCallLink); setManualSource(kind) }
            }} />
            <div className="field">
              <label>{manualSource === 'workspace' ? tr('Гостевая ссылка VK Workspace', 'VK Workspace guest link') : tr('Ссылка на звонок VK Calls', 'VK Calls link')}</label>
              <input type="text" value={vkLink} onChange={(e) => setVkLink(e.target.value)} placeholder={manualSource === 'workspace' ? 'https://calls.myteam.mail.ru/join/...' : 'https://vk.ru/call/join/...'} />
            </div>
            {linkError && <p className="notice error" role="alert">{linkError}</p>}
            <div className="modal-actions">
              <button className="btn" onClick={onClose}>
                {tr('Отмена', 'Cancel')}
              </button>
              <button className="btn primary" disabled={!peer.trim() || busy || !!linkError} onClick={submitManual}>
                {tr('Создать', 'Create')}
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
