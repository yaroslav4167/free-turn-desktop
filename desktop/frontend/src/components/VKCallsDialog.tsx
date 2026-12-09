import {useEffect, useId, useRef, useState} from 'react'
import {createPortal} from 'react-dom'
import {desktop} from '../desktop'
import {tr} from '../language'
import {useDialogFocus} from '../useDialogFocus'
import {createVKCalls} from '../vkCalls'

interface Props {
  onLink: (link: string) => Promise<void>
  onClose: () => void
  onSuccess?: () => void
  forConnection?: boolean
}

export default function VKCallsDialog({onLink, onClose, onSuccess, forConnection = false}: Props) {
  const id = useId()
  const [count, setCount] = useState(1)
  const [busy, setBusy] = useState(false)
  const [started, setStarted] = useState(false)
  const [done, setDone] = useState(0)
  const [error, setError] = useState('')
  const [unsavedLink, setUnsavedLink] = useState('')
  const [stopping, setStopping] = useState(false)
  const stop = useRef(false)
  const running = useRef(false)
  const mounted = useRef(true)
  const close = () => {
    if (running.current) { stop.current = true; setStopping(true) }
    else onClose()
  }
  const dialog = useDialogFocus(close)
  useEffect(() => {
    mounted.current = true
    stop.current = false
    return () => { mounted.current = false; stop.current = true }
  }, [])
  const start = async () => {
    if (running.current || started) return
    running.current = true
    setBusy(true); setStarted(true)
    let completed = false
    try {
      const created = await createVKCalls(count, () => desktop().CreateVKCall(), async link => {
        try { await onLink(link) }
        catch {
          if (mounted.current) setUnsavedLink(link)
          throw new Error(tr('Звонок создан, но ссылка не сохранена. Скопируйте её ниже.', 'The call was created, but its link could not be saved. Copy it below.'))
        }
      }, () => stop.current, n => { if (mounted.current) setDone(n) })
      completed = created === count && !stop.current
    } catch (e) {
      if (mounted.current) setError(String(e))
    } finally {
      running.current = false
      if (mounted.current) setBusy(false)
    }
    if (completed && mounted.current) (onSuccess || onClose)()
  }
  return createPortal(<div className="modal-backdrop profile-confirm-backdrop" onClick={close}>
    <div ref={dialog} className="modal vk-calls-dialog" tabIndex={-1} role="dialog" aria-modal="true" aria-labelledby={id} onClick={e => e.stopPropagation()}>
      <h2 id={id}>{tr('Создать звонки VK Calls', 'Create VK Calls')}</h2>
      {forConnection && <p>{tr('Для подключения нужен хотя бы один звонок. Приложение автоматически создаст выбранное количество звонков и продолжит подключение. Больше звонков может увеличить пропускную способность, но повышает риск того, что VK сочтёт активность подозрительной.', 'Connecting requires at least one call. The app will automatically create the selected number of calls and continue connecting. More calls may increase throughput, but also increase the risk of VK flagging the activity as suspicious.')}</p>}
      <p>{tr('Звонки создаются от имени вашего аккаунта VK. Новые ссылки добавятся к существующим. Не завершайте созданные звонки в VK.', 'Calls are created using your VK account. New links are appended to existing links. Do not end the created calls in VK.')}</p>
      <label htmlFor={`${id}-count`}>{tr('Количество звонков', 'Number of calls')}: <strong>{count}</strong></label>
      <input id={`${id}-count`} type="range" min={1} max={12} step={1} value={count} disabled={started} onChange={e => setCount(Number(e.target.value))} />
      {started && <p role="status" aria-live="polite">{tr('Добавлено ссылок', 'Links added')}: {done} / {count}{busy ? '…' : ''}</p>}
      {stopping && busy && <p>{tr('Остановка после текущего запроса…', 'Stopping after the current request…')}</p>}
      {error && <p className="notice error" role="alert">{error}</p>}
      {unsavedLink && <textarea readOnly aria-label={tr('Несохранённая ссылка', 'Unsaved link')} value={unsavedLink} />}
      <div className="modal-actions">
        <button type="button" className="btn" disabled={busy && stopping} onClick={close}>{busy ? tr('Отменить оставшиеся', 'Cancel remaining') : tr('Закрыть', 'Close')}</button>
        {!started && <button type="button" className="btn primary" onClick={() => void start()}>{tr('Создать', 'Create')}</button>}
      </div>
    </div>
  </div>, document.body)
}
