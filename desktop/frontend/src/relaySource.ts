import {tr} from './language.ts'

export type RelaySource = 'vk' | 'workspace'
export interface RelayFields {
  provider: string
  vkLinks: string[]
  relaySource?: string
  otherRelayLinks?: string[]
}

export function workspaceHost(raw: string): boolean {
  try {
    const url = new URL(raw.trim())
    return url.protocol === 'https:' && url.hostname === 'calls.myteam.mail.ru'
  } catch { return false }
}

export function workspaceInvite(raw: string): boolean {
  try {
    const url = new URL(raw.trim())
    return workspaceHost(raw) && !url.username && !url.password &&
      /^https:\/\/calls\.myteam\.mail\.ru(?:[/?#]|$)/i.test(raw.trim()) &&
      /^\/join\/[a-zA-Z0-9_-]+$/.test(url.pathname)
  } catch { return false }
}

export function relayProvider(profile: RelayFields | null | undefined): string {
  if (!profile) return ''
  if (profile.provider === 'direct') return 'direct'
  if (profile.relaySource === 'vk' || profile.relaySource === 'workspace') return profile.relaySource
  if (profile.provider === 'workspace') return 'workspace'
  if (profile.provider && profile.provider !== 'vk') return profile.provider
  const links = (profile.vkLinks || []).map(s => s.trim()).filter(Boolean)
  if (links.length && links.every(workspaceHost)) return 'workspace'
  return profile.provider || 'vk'
}

export function requiresVKAccount(profile: RelayFields | null | undefined): boolean {
  return !!profile && relayProvider(profile) === 'vk'
}

export function selectRelaySource<T extends RelayFields>(profile: T, source: RelaySource): T {
  const changed = relayProvider(profile) !== source
  return {...profile, provider: source, relaySource: source,
    vkLinks: [...(changed ? profile.otherRelayLinks || [] : profile.vkLinks || [])],
    otherRelayLinks: [...(changed ? profile.vkLinks || [] : profile.otherRelayLinks || [])]}
}

export function relayLinkError(profile: RelayFields): string {
  const links = (profile.vkLinks || []).map(s => s.trim()).filter(Boolean)
  const provider = relayProvider(profile)
  if (provider === 'direct') return ''
  if (provider === 'workspace' && links.some(link => !workspaceInvite(link))) {
    return tr('Для Workspace нужны гостевые ссылки calls.myteam.mail.ru/join/… Не смешивайте их с VK Calls.', 'Workspace requires guest links at calls.myteam.mail.ru/join/… Do not mix them with VK Calls.')
  }
  if (provider === 'vk' && links.some(workspaceHost)) {
    return tr('Это ссылка Workspace. Выберите VK Workspace; ссылки двух источников нельзя смешивать.', 'This is a Workspace link. Select VK Workspace; do not mix the two sources.')
  }
  return ''
}

export function relayLabel(provider: string): string {
  return provider === 'workspace' ? 'VK Workspace' : provider === 'direct' ? tr('Напрямую', 'Direct') : 'VK Calls'
}
