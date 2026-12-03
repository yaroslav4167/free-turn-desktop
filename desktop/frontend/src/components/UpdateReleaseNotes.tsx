import {useEffect, useState} from 'react'
import {desktop, type ReleaseHistoryEntry, type UpdateState} from '../desktop'
import {tr} from '../language'
import {HistoryEntry} from './ReleaseHistoryDialog'

export default function UpdateReleaseNotes({state}: {state: UpdateState}) {
  const [entries, setEntries] = useState<ReleaseHistoryEntry[] | null>(null)
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    let active = true
    setEntries(null); setLoading(true); setFailed(false)
    Promise.resolve().then(() => desktop().UpdateReleaseHistory())
      .then(value => {
        if (!Array.isArray(value) || !value.length) throw Error('empty history')
        if (active) setEntries(value)
      })
      .catch(() => { if (active) setFailed(true) })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [state.repository, state.currentVersion, state.latestVersion, attempt])
  const displayed = entries || [{version: state.latestVersion, publishedAt: '', notes: state.releaseNotes || ''}]
  return <section className="update-release-notes" tabIndex={0} aria-label={tr('Изменения обновления', 'Update changes')} aria-busy={loading}>
    {state.currentKnown && <p className="settings-note">{tr('Изменения после {current} до {latest}', {current: state.currentVersion, latest: state.latestVersion})}</p>}
    {loading && <p role="status">{tr('Загрузка изменений всех версий…', 'Loading changes for all versions…')}</p>}
    {failed && <p className="notice info" role="status">
      {tr('Не удалось загрузить все версии. Ниже — изменения последнего релиза.', 'Could not load all versions. Showing the latest release notes below.')}
      {' '}<button className="btn small" onClick={() => setAttempt(value => value + 1)}>{tr('Повторить', 'Retry')}</button>
    </p>}
    {displayed.map(entry => <HistoryEntry key={entry.version} entry={entry} />)}
  </section>
}
