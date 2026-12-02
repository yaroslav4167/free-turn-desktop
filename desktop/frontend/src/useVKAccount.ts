import {useCallback, useEffect, useRef, useState} from 'react'
import {desktop, type VKAccount} from './desktop'

export interface VKAccountController {
  account: VKAccount | null
  busy: boolean
  error: string
  dismissError: () => void
  signIn: () => Promise<void>
  signOut: () => Promise<void>
  importCookies: (raw: string) => Promise<void>
}

export function useVKAccount(): VKAccountController {
  const [account, setAccount] = useState<VKAccount | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [dismissedError, setDismissedError] = useState('')
  const revision = useRef(0)
  const actions = useRef(0)
  const mounted = useRef(true)
  const refresh = useCallback(async () => {
    const current = ++revision.current
    try {
      const next = await desktop().VKAccount()
      if (mounted.current && current === revision.current) setAccount(previous =>
        previous && (Object.keys(next) as (keyof VKAccount)[]).every(key => previous[key] === next[key]) ? previous : next)
    } catch { /* Older browser previews may not expose account APIs. */ }
  }, [])
  useEffect(() => {
    mounted.current = true
    void refresh()
    const timer = setInterval(() => { void refresh() }, 1500)
    return () => { mounted.current = false; revision.current++; clearInterval(timer) }
  }, [refresh])
  const currentError = error || account?.error || ''
  const dismissError = useCallback(() => {
    setError('')
    setDismissedError(currentError)
  }, [currentError])
  useEffect(() => {
    if (!currentError) { setDismissedError(''); return }
    const timer = setTimeout(dismissError, 8000)
    return () => clearTimeout(timer)
  }, [currentError, dismissError])
  const run = async (action: () => Promise<void>, reportError = true) => {
    actions.current++
    setBusy(true); setError(''); setDismissedError(''); revision.current++
    try { await action() }
    catch (e) {
      if (!reportError) throw e // Manual-input errors belong only to its dialog.
      if (mounted.current) setError(String(e).replace(/^Error:\s*/, ''))
    }
    finally {
      actions.current--
      if (mounted.current) { setBusy(actions.current > 0); await refresh() }
    }
  }
  return {
    account, busy: busy || !!account?.busy, error: currentError === dismissedError ? '' : currentError, dismissError,
    signIn: () => run(() => desktop().OpenVKLogin()),
    signOut: () => run(() => desktop().ClearVKSession()),
    importCookies: raw => run(() => desktop().ImportVKCookies(raw), false),
  }
}
