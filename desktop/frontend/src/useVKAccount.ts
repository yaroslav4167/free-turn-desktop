import {useCallback, useEffect, useRef, useState} from 'react'
import {desktop, type VKAccount} from './desktop'

export interface VKAccountController {
  account: VKAccount | null
  busy: boolean
  error: string
  signIn: () => Promise<void>
  signOut: () => Promise<void>
}

export function useVKAccount(): VKAccountController {
  const [account, setAccount] = useState<VKAccount | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const revision = useRef(0)
  const mounted = useRef(true)
  const refresh = useCallback(async () => {
    const current = ++revision.current
    try {
      const next = await desktop().VKAccount()
      if (mounted.current && current === revision.current) setAccount(next)
    } catch { /* Older browser previews may not expose account APIs. */ }
  }, [])
  useEffect(() => {
    mounted.current = true
    void refresh()
    const timer = setInterval(() => { void refresh() }, 1500)
    return () => { mounted.current = false; revision.current++; clearInterval(timer) }
  }, [refresh])
  const run = async (action: () => Promise<void>) => {
    setBusy(true); setError(''); revision.current++
    try { await action() }
    catch (e) { if (mounted.current) setError(String(e)) }
    finally {
      if (mounted.current) { setBusy(false); await refresh() }
    }
  }
  return {
    account, busy: busy || !!account?.busy, error: error || account?.error || '',
    signIn: () => run(() => desktop().OpenVKLogin()),
    signOut: () => run(() => desktop().ClearVKSession()),
  }
}
