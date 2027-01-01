import type { FriendsFirst, PlexHealth, PlexPolicy, PlexServerRule } from '../../api'
import Switch from '../../components/Switch'

interface Props {
  health: FriendsFirst['health']
  policy: PlexPolicy
  busy: boolean
  dirty: boolean
  edit: (policy?: PlexPolicy) => void
  save: (policy: PlexPolicy) => void
}

function summary(row?: PlexHealth) {
  if (!row) return 'Checking…'
  if (row.state === 'online') return row.count + ' checked'
  if (row.state === 'excluded') return 'No selected libraries'
  return row.state
}

export default function PlexSources({ health, policy, busy, dirty, edit, save }: Props) {
  const movies = health?.movie ?? []
  const shows = health?.episode ?? []
  const ids = [...new Set([...movies, ...shows].map(row => row.id))]
  return <>
    <label>Preferred Plex libraries
      <select value={policy.language} disabled={busy} onChange={e => edit({ ...policy, language: e.target.value })}>
        <option value="">Any language</option>
        <option value="en">English first</option>
        <option value="fr">French first</option>
        <option value="en-only">English only</option>
        <option value="fr-only">French only</option>
      </select>
    </label>
    <p>Matches are ordered by library language, then priority (1 first, 100 by default). Language comes from library labels, not verified audio tracks. “Only” excludes unlabelled libraries.</p>
    {ids.map(id => {
      const m = movies.find(row => row.id === id)
      const e = shows.find(row => row.id === id)
      const name = m?.name || e?.name || id
      const hint = m?.download ?? e?.download
      const rule = policy.servers?.[id] ?? {}
      const patch = (v: PlexServerRule) => edit({ ...policy, servers: { ...policy.servers, [id]: { ...rule, ...v } } })
      const libs = [...(m?.libraries ?? []), ...(e?.libraries ?? [])]
      return <fieldset key={id} className="group folders">
        <legend><bdi>{name}</bdi> · {id.slice(-6)}</legend>
        <Switch label="Use this server" checked={!rule.disabled} disabled={busy} onChange={v => patch(v ? { disabled: false } : { disabled: true, autoMovies: false, autoEpisodes: false })} />
        {!rule.disabled && <>
          <p>Movies · {summary(m)}<br />TV · {summary(e)}<br />Plex download hint · {hint == null ? 'Unknown' : hint ? 'Allowed' : 'Denied'}</p>
          <Switch label="Allow manual imports of authorized Plex videos" checked={!!rule.imports} disabled={busy || (!rule.imports && hint !== true)} onChange={v => patch(v ? { imports: true } : { imports: false, autoMovies: false, autoEpisodes: false })} />
          {rule.imports && <>
            <Switch label="Automatically import missing movies" checked={!!rule.autoMovies} disabled={busy || (!rule.autoMovies && (!m?.verified || m.download !== true))} onChange={v => patch({ autoMovies: v })} />
            <Switch label="Automatically import missing episodes" checked={!!rule.autoEpisodes} disabled={busy || (!rule.autoEpisodes && (!e?.verified || e.download !== true))} onChange={v => patch({ autoEpisodes: v })} />
            <p>Each switch unlocks after a manual import of that type from this server. Only monitored, missing titles are eligible during scheduled searches.</p>
          </>}
          <label>Priority
            <input type="number" min={1} max={999} value={rule.priority ?? 100} disabled={busy}
              onChange={ev => patch({ priority: Math.max(1, Math.min(999, Math.trunc(Number(ev.target.value)))) })} />
          </label>
          <Switch label="Continue to other sources if this server cannot be checked" disabled={busy} checked={!!rule.skipOffline} onChange={v => patch({ skipOffline: v })} />
          {libs.map(lib => {
            const current = rule.libraries?.[lib.id] ?? {}
            const update = (v: typeof current) => patch({ libraries: { ...rule.libraries, [lib.id]: { ...current, ...v } } })
            return <div key={lib.id} style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
              <Switch label={lib.name} disabled={busy} checked={!current.disabled} onChange={v => update({ disabled: !v })} />
              <select aria-label={'Language for ' + lib.name} value={current.language ?? ''} disabled={busy || current.disabled} onChange={ev => update({ language: ev.target.value })}>
                <option value="">From name</option>
                <option value="en">English</option>
                <option value="fr">French</option>
                <option value="unknown">Unspecified</option>
              </select>
            </div>
          })}
        </>}
      </fieldset>
    })}
    <div className="title-links">
      <button type="button" className={dirty ? 'primary' : ''} disabled={busy} onClick={() => save(policy)}>{dirty ? 'Save and check Plex' : 'Check now'}</button>
      {dirty && <button type="button" disabled={busy} onClick={() => edit()}>Cancel</button>}
    </div>
    <p>Checking reads metadata only. Enable imports only where the server owner allows local copies.</p>
  </>
}
