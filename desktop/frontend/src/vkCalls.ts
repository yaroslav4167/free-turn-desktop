import {relayProvider, type RelayFields} from './relaySource.ts'
import {tr} from './language.ts'

export function appendVKCall<T extends RelayFields>(profile: T, link: string): T {
  if (relayProvider(profile) !== 'vk') throw new Error('VK Calls source required')
  const links = (profile.vkLinks || []).filter(s => s.trim())
  return {...profile, vkLinks: links.some(s => s.trim() === link) ? links : [...links, link]}
}

// Stop on the first failure. Never retry a mutating request: the server may
// already have created a call even when its response was lost.
export async function createVKCalls(count: number, create: () => Promise<string>,
  accept: (link: string) => Promise<void>, stopped: () => boolean,
  progress: (done: number) => void): Promise<number> {
  if (!Number.isInteger(count) || count < 1 || count > 12) throw new Error('Invalid call count')
  let done = 0
  const created = new Set<string>()
  for (; done < count && !stopped(); ) {
    const link = await create()
    if (created.has(link)) throw new Error(tr('VK вернул уже созданную ссылку. Создание остановлено.', 'VK returned an existing link. Creation stopped.'))
    // Preserve a completed request even if cancellation was requested meanwhile.
    await accept(link)
    created.add(link)
    progress(++done)
  }
  return done
}
