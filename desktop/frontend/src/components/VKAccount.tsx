import {useEffect, useState} from 'react'
import type {VKAccountController} from '../useVKAccount'
import {tr} from '../language'
import Icon from './Icon'
import ConfirmDialog from './ConfirmDialog'
import InfoTip from './InfoTip'
import VKCookiesDialog from './VKCookiesDialog'

export function VKAuthBanner({vk, expired = false}: {vk: VKAccountController; expired?: boolean}) {
  if (!vk.account || (vk.account.active && !expired)) return null
  return <div className={'vk-auth-banner' + (expired ? ' expired' : '')} role="status">
    <span className="vk-auth-mark" aria-hidden="true">VK</span>
    <div><strong>{expired ? tr('Сессия VK истекла', 'VK session expired') : tr('Войдите в VK', 'Sign in to VK')}</strong>
      <p>{tr('Для подключения через VK нужен аккаунт.', 'A VK account is required to connect through VK.')}</p></div>
    <button className="btn" title={tr('Войти через отдельное окно VK.', 'Sign in using a separate VK window.')} onClick={() => { void vk.signIn() }}>
      {vk.busy ? tr('Продолжить вход', 'Continue sign-in') : tr('Войти в VK', 'Sign in to VK')}
    </button>
  </div>
}

export default function VKAccountCard({vk, connected, onDialogChange}: {vk: VKAccountController; connected: boolean; onDialogChange?: (open: boolean) => void}) {
  const [confirm, setConfirm] = useState<'logout' | 'login' | null>(null)
  const [manual, setManual] = useState(false)
  useEffect(() => {
    onDialogChange?.(!!confirm || manual)
    return () => onDialogChange?.(false)
  }, [confirm, manual, onDialogChange])
  const account = vk.account
  const active = !!account?.active
  const avatar = active && account?.avatar?.startsWith('data:image/png;base64,') ? account.avatar : ''
  const name = active && account?.displayName || tr('Аккаунт VK', 'VK account')
  return <section className="settings-card vk-account-card">
    <div className="vk-account-top">
      <div className="vk-account-heading">
      <span className={'vk-avatar' + (active ? ' authorized' : '')}>
        {avatar ? <img src={avatar} alt="" /> : <Icon name="user" size={26} />}
      </span>
      <div className="vk-account-identity"><h2>{name}</h2>
        {active && (account?.screenName || (account?.userId && name !== 'id'+account.userId)) && <p className="vk-account-handle">{account.screenName ? '@'+account.screenName : 'id'+account.userId}</p>}
        <span className={'vk-session-pill' + (active ? ' authorized' : '')}>
          {active ? tr('Аккаунт подключён', 'Account linked') : tr('Вход не выполнен', 'Not signed in')}
        </span>
      </div>
      </div>
    <div className="vk-account-actions">
      <div className="vk-account-primary-actions">
      <button className="btn" disabled={!account} title={tr('Вход через окно VK. При отмене текущий аккаунт сохранится.', 'Sign in using the VK window. Cancelling keeps the current account.')} onClick={() => {
        if (connected && !vk.busy) setConfirm('login')
        else void vk.signIn()
      }}>{vk.busy ? tr('Открыть окно входа', 'Show sign-in window') : active ? tr('Войти заново', 'Sign in again') : tr('Войти в VK', 'Sign in to VK')}</button>
      {active && <button className="btn danger" title={tr('Остановить подключение и удалить сессию с устройства.', 'Stop the connection and remove the session from this device.')} disabled={vk.busy} onClick={() => setConfirm('logout')}>{tr('Выйти из VK', 'Sign out of VK')}</button>}
      </div>
      <div className="vk-account-secondary-actions">
        <button className="vk-cookies-action" disabled={!account || vk.busy} title={tr('Вставить cookies из браузера вместо входа через окно VK.', 'Paste cookies from your browser instead of using the VK sign-in window.')} onClick={() => setManual(true)}>{tr('Ввести cookies вручную', 'Enter cookies manually')}</button>
        <InfoTip label={tr('О способах входа в VK', 'About VK sign-in methods')}>
          <p>{tr('Войти заново — открыть окно VK. При отмене аккаунт сохранится.', 'Sign in again — open the VK window. Cancelling keeps your account.')}</p>
          <p>{tr('Cookies — альтернативный вход из своего браузера, с проверкой перед сохранением.', 'Cookies — an alternative sign-in from your browser, verified before saving.')}</p>
          <p>{tr('Выйти — остановить подключение и удалить локальную сессию.', 'Sign out — stop the connection and delete the local session.')}</p>
        </InfoTip>
      </div>
    </div>
    </div>
    <p className="settings-note vk-account-note">{tr('Аккаунт нужен только для VK Calls. VK Workspace работает без него. Сессия хранится на этом устройстве.', 'The account is only needed for VK Calls. VK Workspace works without it. The session is stored on this device.')}</p>
    {vk.error && <div className="notice error vk-account-error" role="alert">
      <span>{vk.error}</span>
      <button className="vk-error-dismiss" aria-label={tr('Закрыть', 'Dismiss')} onClick={vk.dismissError}><Icon name="close" size={16} /></button>
    </div>}
    {manual && <VKCookiesDialog vk={vk} connected={connected} onClose={() => setManual(false)} />}
    {confirm && <ConfirmDialog request={{
      message: confirm === 'logout'
        ? connected ? tr('Выйти из VK? Текущее подключение будет остановлено, сессия и данные аккаунта будут удалены с устройства.', 'Sign out of VK? The current connection will stop, and the session and account details will be removed from this device.')
          : tr('Выйти из VK и удалить локальную сессию? Профили и подключение Workspace не изменятся.', 'Sign out of VK and remove the local session? Profiles and Workspace connections will not change.')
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
