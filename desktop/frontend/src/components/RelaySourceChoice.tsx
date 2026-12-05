import {tr} from '../language'
import type {RelaySource} from '../relaySource'

export default function RelaySourceChoice({source, onChange, disabled = false}: {source: string; onChange: (source: RelaySource) => void; disabled?: boolean}) {
  return <div className="relay-source-control">
    <div className="relay-source-choice" role="group" aria-label={tr('Источник TURN', 'TURN source')}>
      <button type="button" aria-pressed={source === 'vk'} disabled={disabled} onClick={() => onChange('vk')}>VK Calls</button>
      <button type="button" aria-pressed={source === 'workspace'} disabled={disabled} onClick={() => onChange('workspace')}>VK Workspace</button>
    </div>
    <span className={'relay-source-caption'+(source === 'workspace' ? ' guest' : '')}>{source === 'workspace' ? tr('Без аккаунта VK', 'No VK account needed') : tr('Нужен аккаунт VK', 'VK account required')}</span>
  </div>
}
