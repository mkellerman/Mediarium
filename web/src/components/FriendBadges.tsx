import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useFocusTrap } from '../useFocusTrap'
import { t } from '../i18n'
import { MediaServerMark } from './mediaServerBrand'
import { copyText } from './CopyBox'
import { useToast } from './Toast'
import { api, isAdmin, type FriendAvailability, type FriendLink, type FriendQuery } from '../api'
import { useAuth } from '../AuthContext'
import { useConfirm } from './ConfirmProvider'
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

function PlaybackOptions({ link, book, onClose }: { link: FriendLink; book?: string; onClose: () => void }) {
  const box = useRef<HTMLDivElement>(null)
  const toast = useToast()
  useFocusTrap(box)
  useEffect(() => {
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose() }
    window.addEventListener('keydown', escape)
    return () => window.removeEventListener('keydown', escape)
  }, [onClose])
  const audio = book !== undefined
  const heading = audio ? t('Audiobook options') : t('Watch on Apple TV with AirPlay')
  async function copyTitle() {
    if (book && await copyText(book)) toast.success(t('Copied.'))
    else toast.error(t('Select the title and copy it manually.'))
  }
  return createPortal(
    <div className="modal-backdrop" onMouseDown={e => e.target === e.currentTarget && onClose()}>
      <div className="modal share-dialog" role="dialog" aria-modal="true" aria-label={heading} tabIndex={-1} ref={box} style={{ maxWidth: 480 }}>
        <div className="share-head">
          <MediaServerMark kind={audio ? 'audiobookshelf' : 'plex'} size={22} />
          <div><h2>{heading}</h2><p><bdi>{link.name}</bdi></p></div>
          <button type="button" className="icon-btn" style={{ minWidth: 44, minHeight: 44 }} onClick={onClose} aria-label={t('Close')}><Icon name="x" size={18} /></button>
        </div>
        <div style={{ padding: 16, overflowWrap: 'anywhere' }}>
          {audio ? <>
            <p><strong>{book}</strong></p>
            <p>{t('The app opens your current library. Choose the server above and search for this title, or open this book directly in your browser.')}</p>
          </> : <>
            <ol>
              <li>{t('Connect your iPhone and Apple TV to the same Wi-Fi network.')}</li>
              <li>{t('Open Plex and start the video on your iPhone.')}</li>
              <li>{t('Tap AirPlay in the player and choose your Apple TV. If unavailable, try Screen Mirroring in Control Center.')}</li>
            </ol>
            <p>{t('If Plex opens Home, try the browser link below.')}</p>
          </>}
          <div className="title-links" style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            {book && <button type="button" style={{ minHeight: 44 }} onClick={() => void copyTitle()}>{t('Copy title')}</button>}
            <a href={link.appUrl} className="btn-link primary-look" style={{ minHeight: 44 }} rel="noreferrer">{audio ? t('Open Audiobookshelf') : t('Open Plex')}</a>
            <a className="btn-link" style={{ minHeight: 44 }} href={link.url} target="_blank" rel="noopener noreferrer">{t('Open in browser')} <Icon name="external" size={13} /></a>
          </div>
        </div>
      </div>
    </div>, document.body,
  )
}

function ImportButton({ link, movieId, episodeId }: { link: FriendLink; movieId?: number; episodeId?: number }) {
  const confirm = useConfirm()
  const toast = useToast()
  const [state, setState] = useState<'ready' | 'checking' | 'queued'>('ready')
  async function start() {
    if (!link.server || !link.item || state !== 'ready') return
    if (!await confirm({ title: t('Import from {name}?', { name: link.name }), body: t('Save the original video in your local library. Continue only if you have permission to keep a copy.'), confirmLabel: t('Import') })) return
    setState('checking')
    try {
      await api.importPlex({ movieId, episodeId, server: link.server, item: link.item })
      setState('queued')
      toast.success(t('Plex import queued.'))
    } catch (err) {
      setState('ready')
      toast.error(err instanceof Error ? err.message : t('Could not queue Plex import.'))
    }
  }
  return <button type="button" className="btn-sm" disabled={state !== 'ready'} onClick={() => void start()} aria-label={t('Import from {name}', { name: link.name })}>
    {state === 'ready' ? t('Import') : state === 'queued' ? t('Queued') : t('Checking…')}
  </button>
}

export function FriendLinks({ links, book, movieId, episodeId }: { links?: FriendLink[]; book?: string; movieId?: number; episodeId?: number }) {
  const [selected, setSelected] = useState<string>()
  if (!links?.length) return null
  const audio = book !== undefined
  const service = audio ? 'Audiobookshelf' : 'Plex'
  const iphone = /iPhone|iPod/.test(navigator.userAgent)
  const active = links.find(link => link.url === selected)
  return (
    <div className="title-links" role="group" aria-label={t('Available from friends')} style={{ display: 'flex', flexWrap: 'wrap', gap: 6, margin: '6px 0' }}>
      {links.map(link => {
        const app = iphone && link.appUrl
        return <div key={link.url} style={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 4, maxWidth: '100%' }}>
          <a className="link-pill" href={app || link.url} target={app ? undefined : '_blank'} rel="noopener noreferrer"
            aria-label={app ? t('Open {service} for {name}', { service, name: link.name }) : t('Open {service} for {name} in a new tab', { service, name: link.name })}
            style={{ whiteSpace: 'normal', overflowWrap: 'anywhere', minHeight: iphone ? 44 : undefined }}>
            <MediaServerMark kind={audio ? 'audiobookshelf' : 'plex'} size={16} />
            <bdi>{link.name}</bdi>{link.language && ' · ' + link.language.toUpperCase()} · {t('Open {service}', { service })} <Icon name="external" size={12} />
          </a>
          {link.server && link.item && !!(movieId || episodeId) && <ImportButton link={link} movieId={movieId} episodeId={episodeId} />}
          {app && <button type="button" className="icon-btn" aria-haspopup="dialog"
            aria-label={audio ? t('Audiobook and browser options for {name}', { name: link.name }) : t('Apple TV and browser options for {name}', { name: link.name })}
            style={{ minWidth: 44, minHeight: 44 }} onClick={() => setSelected(link.url)}>
            <Icon name={audio ? 'more' : 'tv'} size={18} />
          </button>}
        </div>
      })}
      {active && <PlaybackOptions link={active} book={book} onClose={() => setSelected(undefined)} />}
    </div>
  )
}

export function FriendBadges(query: FriendQuery & { movieId?: number }) {
  const data = useFriendAvailability(query)
  return <>
    <FriendStatus data={data} />
    <FriendLinks movieId={query.movieId} links={data?.links} book={query.kind === 'audiobook' ? query.title : undefined} />
  </>
}
