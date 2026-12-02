import {useId, useRef, useState} from 'react'
import {createPortal} from 'react-dom'
import {tr} from '../language'
import {useDialogFocus} from '../useDialogFocus'
import type {VKAccountController} from '../useVKAccount'

export default function VKCookiesDialog({vk, connected, onClose}: {vk: VKAccountController; connected: boolean; onClose: () => void}) {
  const [raw, setRaw] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const pending = useRef(false)
  const id = useId()
  const close = () => { if (!pending.current) { setRaw(''); onClose() } }
  const dialog = useDialogFocus(close)
  const submit = async () => {
    if (pending.current || !raw.trim()) return
    pending.current = true
    setSubmitting(true); setError('')
    try {
      await vk.importCookies(raw)
      setRaw('')
      onClose()
    } catch (e) {
      setError(String(e).replace(/^Error:\s*/, ''))
    } finally { pending.current = false; setSubmitting(false) }
  }
  return createPortal(<div className="modal-backdrop" onClick={close}>
    <div ref={dialog} className="modal vk-cookies-dialog" tabIndex={-1} role="dialog" aria-modal="true" aria-labelledby={id} aria-describedby={id+'-hint'} aria-busy={submitting} onClick={e => e.stopPropagation()}>
      <h2 id={id}>{tr('Ввести cookies вручную', 'Enter cookies manually')}</h2>
      <p id={id+'-hint'}>{tr('Вставьте строку Cookie из браузера, где вы вошли в VK, или содержимое vk_session.json. Перед сохранением проверим вход и загрузим профиль.', 'Paste a Cookie header from a browser signed in to VK, or the contents of vk_session.json. We will verify sign-in and load the profile before saving.')}</p>
      <label className="field">
        <span>{tr('Строка Cookie или JSON', 'Cookie header or JSON')}</span>
        <textarea value={raw} maxLength={65536} rows={5} autoComplete="off" autoCorrect="off" autoCapitalize="off" spellCheck={false}
          aria-invalid={!!error} aria-describedby={error ? id+'-error' : undefined} disabled={submitting}
          placeholder="remixsid=…; remixsid6=…"
          onInput={e => { setRaw(e.currentTarget.value); setError('') }} />
      </label>
      <details className="vk-cookies-help"><summary>{tr('Где взять cookies?', 'Where do I find cookies?')}</summary>
        <p>{tr('Откройте VK в своём браузере и войдите в аккаунт. В инструментах разработчика (F12) откройте «Сеть» / Network, обновите страницу и выберите запрос к VK. В заголовках запроса скопируйте значение Cookie целиком. Не копируйте Set-Cookie из ответа.', 'Open VK in your browser and sign in. In developer tools (F12), open Network, reload the page and select a VK request. Copy the full Cookie request header value, not the Set-Cookie response header.')}</p>
      </details>
      <p className="vk-cookies-warning">{tr('Cookies дают доступ к аккаунту. Используйте только свои и никому их не отправляйте. Поле очищается при закрытии.', 'Cookies grant access to your account. Use only your own and never share them. The field is cleared when closed.')}</p>
      {connected && <p className="vk-cookies-warning">{tr('При проверке текущее VPN-подключение будет остановлено.', 'Verification will stop the current VPN connection.')}</p>}
      {vk.account?.active && <p>{tr('При ошибке или отмене текущая привязка сохранится.', 'If verification fails or you cancel, the current account will be kept.')}</p>}
      {error && <div id={id+'-error'} className="notice error" role="alert">{error}</div>}
      <div className="modal-actions">
        <button className="btn" disabled={submitting} onClick={close}>{tr('Отмена', 'Cancel')}</button>
        <button className="btn primary" disabled={submitting || vk.busy || !raw.trim()} onClick={() => { void submit() }}>
          {submitting ? tr('Проверка…', 'Verifying…') : connected ? tr('Остановить VPN и проверить', 'Stop VPN and verify') : tr('Проверить и сохранить', 'Verify and save')}
        </button>
      </div>
    </div>
  </div>, document.body)
}
