import {useEffect, useState} from 'react'
import type {VKAccountController} from '../useVKAccount'
import {tr} from '../language'
import Icon from './Icon'
import ConfirmDialog from './ConfirmDialog'

export function VKAuthBanner({vk, expired = false}: {vk: VKAccountController; expired?: boolean}) {
  if (!vk.account || (vk.account.active && !expired)) return null
  return <div className={'vk-auth-banner' + (expired ? ' expired' : '')} role="status">
    <Icon name="user" size={23} />
    <div><strong>{expired ? tr('Сессия VK истекла', 'VK session expired') : tr('Войдите в VK', 'Sign in to VK')}</strong>
      <p>{tr('Для подключения через VK нужен аккаунт.', 'A VK account is required to connect through VK.')}</p></div>
    <button className="btn" onClick={() => { void vk.signIn() }}>
      {vk.busy ? tr('Открыть окно', 'Show window') : tr('Войти', 'Sign in')}
    </button>
  </div>
}

export default function VKAccountCard({vk, connected, onDialogChange}: {vk: VKAccountController; connected: boolean; onDialogChange?: (open: boolean) => void}) {
  const [confirm, setConfirm] = useState<'logout' | 'login' | null>(null)
  useEffect(() => {
    onDialogChange?.(!!confirm)
    return () => onDialogChange?.(false)
  }, [confirm, onDialogChange])
  const account = vk.account
  const active = !!account?.active
  const avatar = active && account?.avatar?.startsWith('data:image/png;base64,') ? account.avatar : ''
  const name = active && account?.displayName || tr('Аккаунт VK', 'VK account')
  return <section className="settings-card vk-account-card">
    <div className="vk-account-heading">
      <span className={'vk-avatar' + (active ? ' authorized' : '')}>
        {avatar ? <img src={avatar} alt="" /> : <Icon name="user" size={26} />}
      </span>
      <div><h2>{name}</h2>
        {active && (account?.screenName || account?.userId) && <p className="vk-account-handle">{account.screenName ? '@'+account.screenName : 'id'+account.userId}</p>}
        <span className={'vk-session-pill' + (active ? ' authorized' : '')}>
          {active ? tr('Вы вошли в VK', 'Signed in to VK') : tr('Вход не выполнен', 'Not signed in')}
        </span>
      </div>
    </div>
    <p className="settings-note">{tr('Аккаунт используется для подключения через VK. Сессия хранится только на этом устройстве.', 'Your account is used to connect through VK. The session is stored only on this device.')}</p>
    {vk.error && <div className="notice error vk-account-error" role="alert">
      <span>{vk.error}</span>
      <button className="vk-error-dismiss" aria-label={tr('Закрыть', 'Dismiss')} onClick={vk.dismissError}><Icon name="close" size={16} /></button>
    </div>}
    <div className="vk-account-actions">
      <button className="btn" disabled={!account} onClick={() => {
        if (connected && !vk.busy) setConfirm('login')
        else void vk.signIn()
      }}>{vk.busy ? tr('Открыть окно входа', 'Show sign-in window') : active ? tr('Войти заново', 'Sign in again') : tr('Войти в VK', 'Sign in to VK')}</button>
      {active && <button className="btn danger" disabled={vk.busy} onClick={() => setConfirm('logout')}>{tr('Выйти из VK', 'Sign out of VK')}</button>}
    </div>
    {confirm && <ConfirmDialog request={{
      message: confirm === 'logout'
        ? tr('Выйти из VK? Текущее подключение будет остановлено, сессия и данные аккаунта будут удалены с устройства.', 'Sign out of VK? The current connection will stop, and the session and account details will be removed from this device.')
        : tr('Для повторного входа подключение будет остановлено. Продолжить?', 'Signing in again will stop the current connection. Continue?'),
      label: confirm === 'logout' ? tr('Выйти из VK', 'Sign out of VK') : tr('Продолжить', 'Continue'),
      danger: confirm === 'logout',
    }} onAnswer={accepted => {
      const action = confirm
      setConfirm(null)
      if (accepted) void (action === 'logout' ? vk.signOut() : vk.signIn())
    }} />}
  </section>
}
