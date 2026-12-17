// Wire types. Mirror of server/internal/room/types.go — keep in sync.

export interface Item {
  id: string
  videoId: string
  title: string
  channel: string
  thumb: string
  duration: number // seconds, 0 = unknown/live
  addedBy: string
  views: number // 0 = unknown
  bpm?: number // detected tempo, absent = unknown
  channelId?: string // 'UC…': makes the channel name a link; absent = unknown
  uploaded?: number // upload time, unix seconds; absent = unknown
}

export interface Clock {
  pos: number // seconds
  at: number // server unix ms
  rate?: number // playback speed during a BPM-sync tempo shift, absent = 1
}

export type Status = 'idle' | 'loading' | 'playing' | 'paused'

/** A running crossfade from videoId into the current song. clock is the outgoing song's. */
export interface Mix {
  videoId: string
  clock: Clock
  startAt: number // server unix ms, 0 while the incoming song is loading
  durMs: number
}

export interface Volume {
  available: boolean
  level: number
  muted: boolean
}

export interface EQ {
  available: boolean
  presets: string[]
  preset: string
  bands: number[]
  freqs: number[]
  maxGain: number
  bypass: boolean
}

// DJ-mixer style 3-band EQ on the mpv decks (music only). Gains in dB,
// min..max; a killed band is silenced regardless of its gain.
export interface DJEQ {
  available: boolean
  low: number
  mid: number
  high: number
  killLow: boolean
  killMid: boolean
  killHigh: boolean
  min: number
  max: number
}

export interface Locks {
  playback: boolean
  queue: boolean
  volume: boolean
  eq: boolean
  sound: boolean
  chat: boolean
}
export type LockKey = keyof Locks

export interface AuditEntry {
  id: string
  at: number
  actorId: string
  actorName: string
  actorHost: boolean
  ip: string
  device: string
  action: string
  detail: string
  denied: boolean
}

export interface Member {
  id: string
  name: string
  isHost: boolean
}

// A guest's playback command waiting for approval (vote mode).
export interface Vote {
  id: string
  action: string // the command type, e.g. 'next'
  by: string
  title: string
  pos: number // seek target in seconds, 0 otherwise
  yes: string[] // member ids
  no: string[]
  needed: number
  expiresAt: number // server unix ms
}

export interface State {
  queue: Item[]
  current: Item | null
  status: Status
  clock: Clock
  volume: Volume
  eq: EQ
  dj: DJEQ
  locks: Locks
  members: Member[]
  history: Item[]
  crossfade: number // seconds between tracks, 0 = off
  bpmSync: boolean // beat-match the next track during auto crossfade
  nextSync: number | null // speed ratio the next item gets, null = no shift
  beatSync: boolean // the track coming in was lined up beat to beat with the one going out
  voteMode: boolean // guests' playback commands go through a vote
  vote: Vote | null
  christmas: boolean // room-wide Christmas theme (host switch)
  headless: boolean // the server has no sound of its own: every guest listens on their own device (no host volume or EQ)
  mix: Mix | null // the crossfade running now
}

export interface Video {
  videoId: string
  title: string
  channel: string
  channelId: string // 'UC…', '' = unknown
  thumb: string
  duration: number
  views: number // 0 = unknown
  uploaded: number // upload time, unix seconds, 0 = unknown; approximate in lists
}

export interface PlaylistInfo {
  id: string
  title: string
  count: number
}

// a playlist found by keyword search (not yet opened)
export interface PlaylistHit {
  id: string
  title: string
  channel: string
  thumb: string // '' = none
}

// a channel: found by keyword search, or the head of an opened channel page
export interface ChannelHit {
  id: string
  title: string
  handle: string // '@name', '' = none
  thumb: string // avatar, '' = none
  subs: number // 0 = unknown
}

// order of a channel page
export type ChannelSort = 'popular' | 'latest'

export interface SearchResult {
  items: Video[]
  playlist?: PlaylistInfo
  playlists?: PlaylistHit[]
  channels?: ChannelHit[] // channels matching a keyword search (first page)
  channel?: ChannelHit // reply to `channel`: the page's head (title '' = unknown)
  more?: boolean // another page of results can be fetched
  error?: string
}

export interface AddItem {
  videoId: string
  title: string
  channel: string
  channelId?: string
  duration: number
  views: number
  uploaded?: number
}

// room chat; kept in server memory only, not part of State
export interface ChatMessage {
  id: string
  at: number // unix ms
  senderId: string
  senderName: string
  senderHost: boolean
  text: string
}

export type ToastKind = 'info' | 'success' | 'error'

// lyrics.set: pick = use an LRCLIB record, none = no lyrics, auto = match automatically
export type LyricsMode = 'pick' | 'none' | 'auto'

export type ServerMessage =
  // build: id of the frontend the server serves ('' = unknown), compared across reconnects
  | { type: 'welcome'; payload: { memberId: string; isHost: boolean; build?: string } }
  | { type: 'state'; payload: State }
  | { type: 'patch'; payload: Partial<State> }
  | { type: 'searchResult'; payload: SearchResult & { reqId: number } }
  | { type: 'pong'; payload: { t0: number; serverTime: number } }
  | { type: 'toast'; payload: { msg: string; kind: ToastKind } }
  | { type: 'viz'; payload: { bands: number[] } } // 8 levels 0..100, bass to treble, ~30/s while playing
  | { type: 'kicked'; payload?: undefined }
  | { type: 'replaced'; payload?: undefined } // same IP joined again elsewhere; one connection per IP
  | { type: 'nameTaken'; payload: { name: string } } // join rejected: another member already uses this name
  | { type: 'chatLog'; payload: ChatMessage[] } // on join and after delete/clear
  | { type: 'chatMessage'; payload: ChatMessage }
  | { type: 'auditLog'; payload: AuditEntry[] } // host only
  | { type: 'auditEntry'; payload: AuditEntry } // host only
  | { type: 'focus'; payload: Record<string, boolean> } // host only: memberId -> window focused
  | { type: 'ips'; payload: Record<string, string> } // host only: memberId -> IP, on every join/leave
  | { type: 'reload'; payload?: undefined } // host asked every guest to reload the page
  | { type: 'jumpscare'; payload: { image: string; sound: string } } // sent to the targets only; sound '' = silent
  | { type: 'lyricsChanged'; payload: { videoId: string } } // someone changed the lyrics choice: refetch /api/lyrics
  | { type: 'lyricsOffset'; payload: { videoId: string; id: number; offset: number } } // synced line i shows at t + offset (record id only)

export interface Commands {
  join: { name: string }
  // offset: keyword results to skip (search paging)
  search: { q: string; reqId: number; offset?: number }
  // one page of a channel's videos; ref = channel id or a pasted channel link. Answered with searchResult
  channel: { ref: string; sort: ChannelSort; reqId: number; offset?: number }
  'queue.add': { input?: string; videoId?: string; title?: string; channel?: string; channelId?: string; duration?: number; views?: number; uploaded?: number; next?: boolean }
  'queue.addMany': { items: AddItem[]; next?: boolean }
  'queue.remove': { id: string }
  'queue.move': { id: string; afterId: string }
  'queue.clear': undefined
  playNow: { id: string }
  play: undefined
  pause: undefined
  seek: { pos: number }
  next: undefined
  prev: undefined
  'vote.cast': { id: string; yes: boolean }
  'voteMode.set': { on: boolean }
  'christmas.set': { on: boolean }
  'volume.set': { level: number }
  'volume.mute': { muted: boolean }
  'crossfade.set': { seconds: number }
  'bpmSync.set': { on: boolean }
  'eq.preset': { name: string }
  'eq.bands': { bands: number[] }
  'eq.bypass': { on: boolean }
  'dj.set': { low: number; mid: number; high: number; killLow: boolean; killMid: boolean; killHigh: boolean }
  'sound.play': { path: string; title: string }
  'sound.stop': undefined
  // room-wide lyrics choice for the playing video: pick = LRCLIB record id,
  // none = no lyrics, auto = automatic match again (id ignored)
  'lyrics.set': { videoId: string; mode: LyricsMode; id: number }
  'lyrics.offset': { videoId: string; id: number; offset: number }
  'lock.set': { key: LockKey; value: boolean }
  kick: { memberId: string }
  'audit.get': undefined
  'audit.clear': undefined
  presence: { focused: boolean }
  // host only, empty target = all non-hosts, empty sound = silent
  'jumpscare.send': { target: string; image: string; sound: string }
  'reload.all': undefined
  'chat.send': { text: string }
  // delete and clear are host only
  'chat.delete': { id: string }
  'chat.clear': undefined
  ping: { t0: number }
}
export type CommandType = keyof Commands
