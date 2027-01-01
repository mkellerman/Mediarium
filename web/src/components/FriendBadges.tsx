import { useEffect, useState } from 'react'
import { api, isAdmin, type FriendAvailability, type FriendLink, type FriendQuery } from '../api'
import { useAuth } from '../AuthContext'
import Icon from './Icon'

export function useFriendAvailability({ kind, title, tmdbId, year, author, asin, seriesId }: FriendQuery) {
  const { user } = useAuth()
  const owner = isAdmin(user) ? user?.id : undefined
  const key = JSON.stringify([owner, kind, title, tmdbId, year, author, asin, seriesId])
  const [result, setResult] = useState<{ key: string; data: FriendAvailability }>()

  useEffect(() => {
    if (!owner || (kind === 'episode' && !seriesId)) return
    let active = true
    let timer: ReturnType<typeof setTimeout>
    async function refresh() {
      let data: FriendAvailability
      try {
        data = await api.friendAvailability({ kind, title, tmdbId, year, author, asin, seriesId })
      } catch {
        data = { state: 'unavailable' }
      }
      if (!active) return
      setResult({ key, data })
      if (data.state === 'checking' || data.state === 'unavailable') {
        timer = setTimeout(refresh, data.state === 'checking' ? 4000 : 60000)
      }
    }
    void refresh()
    return () => { active = false; clearTimeout(timer) }
  }, [owner, kind, title, tmdbId, year, author, asin, seriesId, key])

  return result?.key === key ? result.data : undefined
}

export function FriendStatus({ data }: { data?: FriendAvailability }) {
  if (data?.state !== 'checking' && data?.state !== 'unavailable') return null
  return <p role="status" className="added-by">
    {data.state === 'checking' ? 'Checking shared libraries…' : 'Shared availability could not be verified. Retrying shortly.'}
  </p>
}

export function FriendLinks({ links, audio = false }: { links?: FriendLink[]; audio?: boolean }) {
  if (!links?.length) return null
  const service = audio ? 'Audiobookshelf' : 'Plex'
  return (
    <div className="title-links" role="group" aria-label="Available from friends" style={{ display: 'flex', flexWrap: 'wrap', gap: 6, margin: '6px 0' }}>
      {links.map(link => (
        <a key={link.url} className="link-pill" href={link.url} target="_blank" rel="noopener noreferrer"
          aria-label={`Open in ${service} on ${link.name} (new tab)`} style={{ whiteSpace: 'normal', overflowWrap: 'anywhere' }}>
          <Icon name={audio ? 'headphones' : 'play'} size={13} />
          <bdi>{link.name}</bdi> · Open in {service} <Icon name="external" size={12} />
        </a>
      ))}
    </div>
  )
}

export function FriendBadges(query: FriendQuery) {
  const data = useFriendAvailability(query)
  return <>
    <FriendStatus data={data} />
    <FriendLinks links={data?.links} audio={query.kind === 'audiobook'} />
  </>
}
