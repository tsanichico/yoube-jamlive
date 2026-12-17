import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import type { AuditEntry, ChannelSort, ChatMessage, CommandType, Commands, LockKey, ServerMessage, State, SearchResult, ToastKind } from '../api/protocol'
import { Socket, wsURL } from '../api/ws'
import { noticeFestive } from '../composables/festive'
import { receiveScare } from '../composables/jumpscare'
import { startPresence } from '../composables/presence'
import { pushViz } from '../composables/viz'

const NAME_KEY = 'yj:name'

function loadName(): string {
  try {
    return localStorage.getItem(NAME_KEY) ?? ''
  } catch {
    return ''
  }
}

export interface Toast {
  id: number
  msg: string
  kind: ToastKind
}

export const useRoom = defineStore('room', () => {
  const state = ref<State | null>(null)
  const memberId = ref('')
  const isHost = ref(false)
  const connected = ref(false)
  const kicked = ref(false)
  /** Why the connection was ended for good: removed by the host, or the same IP joined elsewhere. */
  const kickReason = ref<'host' | 'replaced'>('host')
  const name = ref(loadName())
  /** Name the server last rejected because another member uses it ('' = none). */
  const nameTaken = ref('')
  /** Our name before the pending setName, restored if the server rejects it. */
  let namePrev: string | undefined
  function storeName(n: string) {
    name.value = n
    try {
      localStorage.setItem(NAME_KEY, n)
    } catch {
      /* private mode */
    }
  }
  /** The server now serves a newer frontend than the one this page runs: offer a reload. */
  const updateReady = ref(false)
  // build id from the first welcome of this page load; index.html is never cached, so it is ours
  let loadedBuild: string | undefined
  const toasts = ref<Toast[]>([])
  // bumped by the server's lyricsChanged: whoever shows lyrics for videoId refetches
  const lyricsRev = ref({ videoId: '', n: 0 })
  // latest room-wide lyrics timing shift (lyricsOffset), applied without a refetch
  const lyricsOffset = ref({ videoId: '', id: 0, offset: 0, n: 0 })
  /** Host-only action log; stays empty for everyone else. */
  const audit = ref<AuditEntry[]>([])
  /** Host-only: memberId -> their window has focus. */
  const focus = ref<Record<string, boolean>>({})
  /** Host-only: memberId -> IP address. */
  const ips = ref<Record<string, string>>({})

  // --- chat: history is the server's; unread and preview are this device's ---
  const chat = ref<ChatMessage[]>([])
  const chatUnread = ref<string[]>([])
  const chatPreview = ref<ChatMessage | null>(null)
  /** The chat tab is on screen (set by App). */
  let chatVisible = false
  let previewTimer: number | undefined
  // member ids change on every reconnect; remember ours to recognise old messages
  const myIds = new Set<string>()
  const isMine = (m: ChatMessage) => m.senderId === memberId.value || myIds.has(m.senderId)

  function setChatVisible(visible: boolean) {
    chatVisible = visible
    if (!visible) return
    chatUnread.value = []
    chatPreview.value = null
  }
  function receiveChat(m: ChatMessage) {
    chat.value = [...chat.value, m].slice(-100)
    if (chatVisible || isMine(m)) return
    chatUnread.value = [...chatUnread.value, m.id].slice(-100)
    chatPreview.value = m
    window.clearTimeout(previewTimer)
    previewTimer = window.setTimeout(() => (chatPreview.value = null), 3000)
  }
  /** Full history (join, delete, clear): forget unread messages that are gone. */
  function replaceChat(log: ChatMessage[]) {
    chat.value = log
    const ids = new Set(log.map((m) => m.id))
    chatUnread.value = chatUnread.value.filter((id) => ids.has(id))
    if (chatPreview.value && !ids.has(chatPreview.value.id)) chatPreview.value = null
  }

  // --- clock sync: serverTime ≈ Date.now() + offset ---
  const offset = ref(0)
  let bestRtt = Infinity
  const now = ref(Date.now())
  window.setInterval(() => (now.value = Date.now()), 250)
  const serverNow = () => Date.now() + offset.value

  const socket = new Socket(wsURL())

  function send<T extends CommandType>(type: T, ...payload: Commands[T] extends undefined ? [] : [Commands[T]]) {
    if (!socket.send(type, ...payload)) toast('Not connected to the server', 'error')
  }

  let toastSeq = 0
  function toast(msg: string, kind: ToastKind = 'info') {
    const id = ++toastSeq
    toasts.value = [...toasts.value.slice(-3), { id, msg, kind }]
    window.setTimeout(() => (toasts.value = toasts.value.filter((t) => t.id !== id)), kind === 'error' ? 5000 : 3000)
  }

  function ping(n: number) {
    for (let i = 0; i < n; i++) window.setTimeout(() => socket.send('ping', { t0: Date.now() }), i * 150)
  }

  // --- search results are routed to whoever asked ---
  let reqSeq = 0
  const pending = new Map<number, (r: SearchResult) => void>()
  function ask(send: (reqId: number) => boolean): Promise<SearchResult> {
    const reqId = ++reqSeq
    return new Promise((resolve) => {
      pending.set(reqId, resolve)
      if (!send(reqId)) {
        pending.delete(reqId)
        resolve({ items: [], error: 'Not connected' })
      }
    })
  }
  function search(q: string, offset = 0): Promise<SearchResult> {
    return ask((reqId) => socket.send('search', { q, reqId, offset }))
  }
  /** One page of a channel's videos; ref is a channel id or a pasted channel link. */
  function channel(ref: string, sort: ChannelSort, offset = 0): Promise<SearchResult> {
    return ask((reqId) => socket.send('channel', { ref, sort, reqId, offset }))
  }

  const reportPresence = startPresence((focused) => socket.send('presence', { focused }))

  socket.onOpen = () => {
    connected.value = true
    bestRtt = Infinity
    ping(5)
  }
  socket.onClose = () => (connected.value = false)
  socket.onMessage = (m: ServerMessage) => {
    switch (m.type) {
      case 'welcome':
        memberId.value = m.payload.memberId
        myIds.add(m.payload.memberId)
        isHost.value = m.payload.isHost
        namePrev = undefined
        if (name.value) socket.send('join', { name: name.value })
        reportPresence()
        {
          // '' = unknown (no built frontend, older server); the Vite dev page never matches a build
          const build = m.payload.build ?? ''
          loadedBuild ??= build
          updateReady.value = !import.meta.env.DEV && !!build && !!loadedBuild && build !== loadedBuild
        }
        break
      case 'state':
        state.value = m.payload
        break
      case 'patch':
        if (state.value) {
          noticeFestive(state.value, m.payload, name.value)
          state.value = { ...state.value, ...m.payload }
        }
        break
      case 'pong': {
        const t1 = Date.now()
        const rtt = t1 - m.payload.t0
        if (rtt <= bestRtt) {
          bestRtt = rtt
          offset.value = m.payload.serverTime - (m.payload.t0 + rtt / 2)
        }
        break
      }
      case 'searchResult': {
        const cb = pending.get(m.payload.reqId)
        pending.delete(m.payload.reqId)
        cb?.(m.payload)
        break
      }
      case 'toast':
        toast(m.payload.msg, m.payload.kind)
        break
      case 'viz':
        pushViz(m.payload.bands)
        break
      case 'chatLog':
        replaceChat(m.payload)
        break
      case 'chatMessage':
        receiveChat(m.payload)
        break
      case 'auditLog':
        audit.value = m.payload
        break
      case 'auditEntry':
        audit.value = [...audit.value, m.payload].slice(-500)
        break
      case 'focus':
        focus.value = m.payload
        break
      case 'ips':
        ips.value = m.payload
        break
      case 'jumpscare':
        receiveScare(m.payload.image, m.payload.sound)
        break
      case 'reload':
        location.reload()
        break
      case 'lyricsChanged':
        lyricsRev.value = { videoId: m.payload.videoId, n: lyricsRev.value.n + 1 }
        break
      case 'lyricsOffset':
        lyricsOffset.value = { ...m.payload, n: lyricsOffset.value.n + 1 }
        break
      case 'nameTaken':
        // a rename falls back to the old name; a stored name on (re)join is dropped
        storeName(namePrev ?? '')
        namePrev = undefined
        nameTaken.value = m.payload.name
        break
      case 'kicked':
      case 'replaced':
        kickReason.value = m.type === 'kicked' ? 'host' : 'replaced'
        kicked.value = true
        socket.stop()
        break
    }
  }

  // re-measure clock offset periodically; reconnect fast when tab returns
  window.setInterval(() => {
    bestRtt *= 1.5 // let newer samples win over time
    ping(3)
  }, 30_000)
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') socket.nudge()
  })

  function connect() {
    socket.connect()
  }

  /** Another member already uses n (case-insensitive). The server re-checks. */
  function isNameTaken(n: string): boolean {
    const want = n.trim().slice(0, 32).toLocaleLowerCase()
    // our own name may still sit on our old connection after a reconnect; the server knows better
    if (!want || want === name.value.toLocaleLowerCase()) return false
    return !!state.value?.members.some((m) => m.id !== memberId.value && m.name.trim().toLocaleLowerCase() === want)
  }

  function setName(n: string) {
    nameTaken.value = ''
    namePrev = name.value
    storeName(n.trim().slice(0, 32))
    if (name.value) socket.send('join', { name: name.value })
  }

  /** Expected playback position (seconds). Pass `now` to make it reactive. */
  function positionAt(clientNow: number): number {
    const s = state.value
    if (!s || !s.current) return 0
    let p = s.clock.pos
    if (s.status === 'playing') p += ((clientNow + offset.value - s.clock.at) / 1000) * (s.clock.rate || 1)
    const d = s.current.duration
    return Math.max(0, d > 0 ? Math.min(p, d) : p)
  }
  const position = computed(() => positionAt(now.value))

  /** Tempo of the current song as heard now: BPM-sync speeds it up or down for a while. */
  const tempo = computed(() => {
    const s = state.value
    const native = s?.current?.bpm
    if (!s || !native) return null
    const rate = s.status === 'playing' ? s.clock.rate || 1 : 1
    return { native, now: native * rate, syncing: Math.abs(rate - 1) > 0.001 }
  })

  const can = (k: LockKey) => isHost.value || !state.value?.locks[k]

  return {
    state,
    memberId,
    isHost,
    connected,
    kicked,
    kickReason,
    name,
    nameTaken,
    isNameTaken,
    toasts,
    updateReady,
    lyricsRev,
    lyricsOffset,
    audit,
    focus,
    ips,
    chat,
    chatUnread,
    chatPreview,
    isMine,
    setChatVisible,
    position,
    positionAt,
    tempo,
    serverNow,
    clockOffset: offset,
    connect,
    send,
    search,
    channel,
    setName,
    toast,
    can,
  }
})

