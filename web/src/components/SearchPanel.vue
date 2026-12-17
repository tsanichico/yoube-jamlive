<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { AddItem, ChannelHit, ChannelSort, PlaylistHit, PlaylistInfo, Video } from '../api/protocol'
import { channelRequest } from '../composables/channel'
import { useRoom } from '../stores/room'
import {
  channelMatches,
  fmtAgo,
  fmtCount,
  fmtTime,
  fmtViews,
  interleave,
  looksLikeChannel,
  looksLikePlaylist,
  looksLikeYouTube,
  toAddItem,
} from '../util'
import ChannelLink from './ChannelLink.vue'
import Icon from './Icon.vue'

const room = useRoom()
const root = ref<HTMLElement>()
const input = ref<HTMLInputElement>()
defineExpose({ focus: () => input.value?.focus() })
const q = ref('')
const results = ref<Video[]>([])
const loading = ref(false)
const error = ref('')
const playlist = ref<PlaylistInfo | null>(null)
const hits = ref<PlaylistHit[]>([])
const chans = ref<ChannelHit[]>([])
// the opened channel page (its videos are `results`); id '' until a pasted
// link is resolved
const channel = ref<ChannelHit | null>(null)
const sort = ref<ChannelSort>('popular')
const SORTS: { id: ChannelSort; label: string }[] = [
  { id: 'popular', label: 'Popular' },
  { id: 'latest', label: 'Newest' },
]
const isPlaylist = computed(() => !channel.value && looksLikePlaylist(q.value))
const isLink = computed(() => !looksLikePlaylist(q.value) && !looksLikeChannel(q.value) && looksLikeYouTube(q.value))
// channels the query names go on top, the others further down among the songs
const rows = computed(() => {
  if (channel.value || playlist.value) return interleave(results.value, [] as PlaylistHit[], [] as ChannelHit[])
  const named = chans.value.filter((c) => channelMatches(c.title, q.value))
  const other = chans.value.filter((c) => !named.includes(c))
  return interleave(results.value, hits.value, [...named, ...other], named.length)
})
const channelMeta = computed(() => {
  const c = channel.value
  if (!c) return ''
  return [c.handle, c.subs ? `${fmtCount(c.subs)} subscribers` : ''].filter(Boolean).join(' · ')
})
// result pages (server caps them at 8 x 12), for keyword search and channels
const PAGE = 12
const MAX_RESULTS = 96
let offset = 0
const more = ref(false)
const loadingMore = ref(false)
const moreError = ref('')
const capped = computed(() => !more.value && offset >= MAX_RESULTS)
// the query the shown results answer, so "no results" never shows while typing
const doneFor = ref('')
const playlistTotal = computed(() => results.value.reduce((s, v) => s + (v.duration || 0), 0))
const canAdd = computed(() => room.can('queue'))
// empty state: recently played, newest first, one per video
const recent = computed(() => {
  const seen = new Set<string>()
  return [...(room.state?.history ?? [])].reverse().filter((it) => !seen.has(it.videoId) && seen.add(it.videoId)).slice(0, 8)
})
const idle = computed(() => !channel.value && !results.value.length && !isLink.value && !q.value.trim())
const noResults = computed(() => !rows.value.length && !isLink.value && !!q.value.trim() && doneFor.value === q.value.trim())

let timer: number | undefined
let latest = 0

function resetPages() {
  offset = 0
  more.value = false
  loadingMore.value = false
  moreError.value = ''
}

async function run(query: string) {
  const mine = ++latest
  loading.value = true
  error.value = ''
  resetPages()
  const res = await room.search(query)
  if (mine !== latest) return
  loading.value = false
  results.value = res.items
  playlist.value = res.playlist ?? null
  hits.value = res.playlists ?? []
  chans.value = res.channels ?? []
  playlistAdded.value = false
  offset = PAGE
  more.value = !res.error && !res.playlist && !!res.more
  error.value = res.error ?? ''
  doneFor.value = query
  recheck()
}

// first page of the open channel in the chosen order; ref is its id, or the
// pasted link while the id is still unknown
async function loadChannel(ref: string) {
  const mine = ++latest
  window.clearTimeout(timer)
  loading.value = true
  error.value = ''
  resetPages()
  results.value = []
  hits.value = []
  chans.value = []
  playlist.value = null
  const res = await room.channel(ref, sort.value)
  if (mine !== latest) return
  loading.value = false
  results.value = res.items
  // the reply's head fills in what the tapped row did not know, and the other way round
  const c = channel.value
  const r = res.channel
  if (c && r) {
    channel.value = {
      id: r.id || c.id,
      title: r.title || c.title,
      handle: r.handle || c.handle,
      thumb: r.thumb || c.thumb,
      subs: r.subs || c.subs,
    }
  }
  offset = PAGE
  more.value = !res.error && !!res.more
  error.value = res.error ?? ''
  recheck()
}

// next page of the same list; a newer search or view makes the reply stale
async function loadMore() {
  if (!more.value || loading.value || loadingMore.value || isPlaylist.value) return
  const mine = latest
  const ch = channel.value
  const query = q.value.trim()
  loadingMore.value = true
  moreError.value = ''
  const res = ch ? await room.channel(ch.id, sort.value, offset) : await room.search(query, offset)
  // typing restarts paging (latest only moves once the debounce fires)
  if (mine !== latest || (!ch && query !== q.value.trim())) return
  loadingMore.value = false
  if (res.error) {
    moreError.value = res.error
    return
  }
  const seen = new Set(results.value.map((v) => v.videoId))
  results.value = [...results.value, ...res.items.filter((v) => !seen.has(v.videoId) && seen.add(v.videoId))]
  offset += PAGE
  more.value = !!res.more
  recheck()
}

// load the next page while the end of the list is within 300px of view;
// works for the phone's page scroll and the desktop panel's own scroll
const sentinel = ref<HTMLElement>()
const io = new IntersectionObserver((entries) => {
  if (entries.some((e) => e.isIntersecting)) loadMore()
}, { rootMargin: '0px 0px 300px 0px' })
watch(sentinel, (el, old) => {
  if (old) io.unobserve(old)
  if (el) io.observe(el)
})
// re-observing fires a fresh callback, so a short list that still shows the
// sentinel keeps loading instead of waiting for a scroll that cannot happen
function recheck() {
  nextTick(() => {
    const el = sentinel.value
    if (!el) return
    io.unobserve(el)
    io.observe(el)
  })
}
onBeforeUnmount(() => io.disconnect())

// ---- views to go back to: opening a playlist or a channel keeps what was shown ----
interface View {
  q: string
  results: Video[]
  hits: PlaylistHit[]
  chans: ChannelHit[]
  playlist: PlaylistInfo | null
  channel: ChannelHit | null
  sort: ChannelSort
  offset: number
  more: boolean
  error: string
  doneFor: string
  playlistAdded: boolean
  scroll: number
}
const stack: View[] = []
const backLabel = ref('') // names the view below; '' = nothing to go back to
const backBtn = ref<HTMLButtonElement>()

function labelOf(v: View): string {
  if (v.channel) return v.channel.title || 'Channel'
  if (v.playlist) return v.playlist.title || 'Playlist'
  return v.q.trim() ? 'Search results' : 'Back'
}

// what scrolls the panel: its own box on desktop, the page on a phone
function scroller(): Element | null {
  for (let el = root.value?.parentElement; el; el = el.parentElement) {
    const oy = getComputedStyle(el).overflowY
    if ((oy === 'auto' || oy === 'scroll') && el.scrollHeight > el.clientHeight) return el
  }
  return document.scrollingElement
}

function push() {
  if (loading.value) return // nothing is on screen yet: back goes to the view before
  stack.push({
    q: q.value,
    results: results.value,
    hits: hits.value,
    chans: chans.value,
    playlist: playlist.value,
    channel: channel.value,
    sort: sort.value,
    offset,
    more: more.value,
    error: error.value,
    doneFor: doneFor.value,
    playlistAdded: playlistAdded.value,
    // while another tab is in front, the page's scroll is not this panel's
    scroll: root.value?.offsetParent ? (scroller()?.scrollTop ?? 0) : 0,
  })
  if (stack.length > 20) stack.shift()
  backLabel.value = labelOf(stack[stack.length - 1])
}

function clearStack() {
  stack.length = 0
  backLabel.value = ''
}

function back() {
  const v = stack.pop()
  if (!v) return
  backLabel.value = stack.length ? labelOf(stack[stack.length - 1]) : ''
  window.clearTimeout(timer)
  latest++
  setQ(v.q, { quiet: true })
  results.value = v.results
  hits.value = v.hits
  chans.value = v.chans
  playlist.value = v.playlist
  channel.value = v.channel
  sort.value = v.sort
  offset = v.offset
  more.value = v.more
  error.value = v.error
  doneFor.value = v.doneFor
  playlistAdded.value = v.playlistAdded
  loading.value = false
  loadingMore.value = false
  moreError.value = ''
  recheck()
  nextTick(() => scroller()?.scrollTo({ top: v.scroll }))
}

// the new view starts at its top, with focus on the way back
function toTop() {
  nextTick(() => {
    root.value?.scrollIntoView({ block: 'start' })
    backBtn.value?.focus({ preventScroll: true })
  })
}

// ---- the search box ----
// How the q watcher treats a change made by code. The watcher runs after the
// assignment, so it reads the flags then; they are set only when q really
// changes, or they would be left for the user's next keystroke.
interface Nav {
  quiet?: boolean // a view was restored: do nothing
  keep?: boolean // a row was opened: the views to go back to stay
  instant?: boolean // search now, without the typing delay
}
let nav: Nav = {}
function setQ(v: string, how: Nav): boolean {
  if (q.value === v) return false
  nav = how
  q.value = v
  return true
}

watch(q, (v) => {
  window.clearTimeout(timer)
  const how = nav
  nav = {}
  if (how.quiet) return
  if (!how.keep) clearStack()
  hits.value = []
  chans.value = []
  channel.value = null
  playlist.value = null
  resetPages()
  const s = v.trim()
  if (s && looksLikeChannel(s)) {
    openLink(s) // a pasted link: no need to wait for more typing
    return
  }
  if (s && looksLikePlaylist(s)) {
    run(s)
    return
  }
  if (!s || looksLikeYouTube(s)) {
    latest++
    loading.value = false
    results.value = []
    error.value = ''
    return
  }
  if (how.instant) run(s)
  else timer = window.setTimeout(() => run(s), 450)
})

function openPlaylist(h: PlaylistHit) {
  push()
  const url = `https://www.youtube.com/playlist?list=${h.id}`
  if (!setQ(url, { keep: true })) run(url)
  toTop()
}

function openChannel(c: { id: string; title: string; handle?: string; thumb?: string; subs?: number }) {
  if (channel.value?.id !== c.id) {
    push()
    channel.value = { id: c.id, title: c.title, handle: c.handle ?? '', thumb: c.thumb ?? '', subs: c.subs ?? 0 }
    sort.value = 'popular'
    playlistAdded.value = false
    loadChannel(c.id)
  }
  toTop()
}

// a pasted channel link: the host finds out which channel it is
function openLink(link: string) {
  channel.value = { id: '', title: '', handle: '', thumb: '', subs: 0 }
  sort.value = 'popular'
  loadChannel(link)
}

function setSort(s: ChannelSort) {
  const c = channel.value
  if (!c || sort.value === s) return
  sort.value = s
  loadChannel(c.id || q.value.trim())
}

// a keyword search started by a tap (an "Artist - Topic" name, a failed channel)
function searchFor(s: string) {
  window.clearTimeout(timer)
  push()
  if (!setQ(s, { keep: true, instant: true })) {
    channel.value = null
    playlist.value = null
    run(s)
  }
  toTop()
}

// a channel name was tapped somewhere (here, the queue, the playing song)
watch(channelRequest, (r) => {
  if (!r) return
  if (r.kind === 'channel') openChannel(r)
  else searchFor(r.q)
})

function submit() {
  const s = q.value.trim()
  if (!s) return
  if (isLink.value) {
    addLink(false)
    return
  }
  window.clearTimeout(timer)
  clearStack()
  if (looksLikeChannel(s)) {
    openLink(s)
    return
  }
  channel.value = null
  run(s)
}

function addLink(next: boolean) {
  room.send('queue.add', { input: q.value.trim(), next })
  q.value = ''
}

const added = ref(new Set<string>())
function add(v: Parameters<typeof toAddItem>[0], next: boolean) {
  room.send('queue.add', { ...toAddItem(v), next })
  added.value = new Set(added.value).add(v.videoId)
}

const playlistAdded = ref(false)
function addAll(next: boolean) {
  const items: AddItem[] = results.value.map(toAddItem)
  room.send('queue.addMany', { items, next })
  playlistAdded.value = true
  added.value = new Set([...added.value, ...items.map((it) => it.videoId)])
}

// avatars that failed to load fall back to the icon
const broken = ref(new Set<string>())
function avatarFailed(url: string) {
  broken.value = new Set(broken.value).add(url)
}
</script>

<template>
  <div ref="root" class="scroll-mt-24 space-y-3 lg:scroll-mt-2">
    <form class="relative" role="search" @submit.prevent="submit">
      <Icon name="search" :size="18" class="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted" />
      <input
        ref="input"
        v-model="q"
        type="search"
        enterkeyhint="search"
        aria-label="Search songs or channels, or paste a YouTube link"
        placeholder="Search songs, channels or a link"
        class="fill-glass h-12 w-full rounded-full pl-11 pr-4 text-[16px] outline-none transition-shadow placeholder:text-muted focus:shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.7)] focus-visible:outline-none"
      />
    </form>

    <p v-if="!canAdd" class="flex items-center gap-1 px-1 text-[13px] text-muted">
      <Icon name="lock" :size="12" /> The host locked the queue. You can still search.
    </p>

    <div v-if="isLink" class="fill-glass flex items-center gap-2 rounded-[22px] p-2 pl-4">
      <Icon name="link" class="text-muted" />
      <span class="min-w-0 flex-1 truncate text-sm">YouTube link detected</span>
      <button
        class="press h-10 rounded-full px-3.5 text-sm font-medium text-muted hover:bg-white/10 hover:text-fg disabled:opacity-40"
        :disabled="!canAdd"
        @click="addLink(true)"
      >
        Play next
      </button>
      <button
        class="press h-10 rounded-full bg-accent-fill px-4 text-sm font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
        :disabled="!canAdd"
        @click="addLink(false)"
      >
        Add
      </button>
    </div>

    <button
      v-if="backLabel"
      ref="backBtn"
      type="button"
      class="press flex h-11 max-w-full items-center gap-1 rounded-full pl-2 pr-3.5 text-sm font-medium text-muted hover:bg-white/10 hover:text-fg"
      @click="back"
    >
      <Icon name="chevronLeft" :size="18" class="shrink-0" /><span class="truncate">{{ backLabel }}</span>
    </button>

    <!-- a pasted link that names no channel has no head: only the error below -->
    <section
      v-if="channel && (channel.id || loading)"
      class="fill-glass flex flex-col gap-3 rounded-[22px] p-3"
      aria-label="Channel"
    >
      <div class="flex items-center gap-3">
        <span class="flex h-12 w-12 shrink-0 items-center justify-center overflow-hidden rounded-full bg-white/[0.08] text-muted">
          <img
            v-if="channel.thumb && !broken.has(channel.thumb)"
            :src="channel.thumb"
            alt=""
            class="h-full w-full object-cover"
            referrerpolicy="no-referrer"
            @error="avatarFailed(channel.thumb)"
          />
          <Icon v-else name="users" :size="20" />
        </span>
        <div class="min-w-0 flex-1">
          <h2 class="break-words text-[15px] font-semibold leading-snug">
            {{ channel.title || (loading ? 'Opening channel…' : 'Channel') }}
          </h2>
          <p v-if="channelMeta" class="truncate text-[13px] tabular-nums text-muted">{{ channelMeta }}</p>
        </div>
      </div>
      <div v-if="channel.id" class="flex gap-2" role="group" aria-label="Video order">
        <button
          v-for="o in SORTS"
          :key="o.id"
          type="button"
          class="press relative h-9 rounded-full px-3.5 text-sm font-medium after:absolute after:inset-x-0 after:-inset-y-1"
          :class="
            o.id === sort
              ? 'bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]'
              : 'bg-white/[0.07] text-muted shadow-[inset_0_0_0_0.5px_rgb(255_255_255/0.1)] hover:text-fg'
          "
          :aria-pressed="o.id === sort"
          @click="setSort(o.id)"
        >
          {{ o.label }}
        </button>
      </div>
    </section>

    <div
      v-if="loading"
      class="space-y-1 xl:grid xl:grid-cols-2 xl:gap-x-3 xl:gap-y-1 xl:space-y-0"
      aria-busy="true"
      :aria-label="channel ? 'Loading channel videos' : isPlaylist ? 'Loading playlist' : 'Searching'"
    >
      <p v-if="isPlaylist" class="flex items-center gap-1.5 px-1 text-[13px] text-muted xl:col-span-2">
        <Icon name="list" :size="14" /> Loading playlist…
      </p>
      <div v-for="i in 5" :key="i" class="flex animate-pulse gap-3 p-1.5">
        <div class="h-12 w-20 rounded-[10px] bg-white/[0.08]" />
        <div class="flex-1 space-y-2 py-1.5">
          <div class="h-3 w-3/4 rounded-full bg-white/[0.08]" />
          <div class="h-3 w-1/3 rounded-full bg-white/[0.08]" />
        </div>
      </div>
    </div>

    <div v-else-if="error && channel" class="fill-glass flex flex-wrap items-center gap-x-3 gap-y-2 rounded-[18px] p-3">
      <p class="min-w-0 flex-1 basis-48 text-sm text-muted">Could not open the channel: {{ error }}</p>
      <button
        v-if="channel.title"
        type="button"
        class="press h-11 max-w-full shrink-0 truncate rounded-full bg-white/[0.07] px-4 text-[13px] font-medium text-muted hover:bg-white/10 hover:text-fg"
        @click="searchFor(channel.title)"
      >
        Search “{{ channel.title }}”
      </button>
    </div>

    <p v-else-if="error" class="fill-glass rounded-[18px] p-3 text-sm text-muted">
      {{ isPlaylist ? 'Could not open the playlist' : 'Search failed' }}: {{ error }}
    </p>

    <div v-else-if="idle" class="space-y-2 pt-1">
      <template v-if="recent.length">
        <h2 class="px-1 text-[15px] font-semibold">Recently played</h2>
        <ul class="space-y-0.5 xl:grid xl:grid-cols-2 xl:gap-x-3 xl:gap-y-0.5 xl:space-y-0">
          <li
            v-for="it in recent"
            :key="it.videoId"
            class="flex items-center gap-3 rounded-[18px] p-1.5 transition-colors hover:bg-white/[0.06]"
          >
            <img :src="it.thumb" alt="" class="h-12 w-20 shrink-0 rounded-[10px] object-cover" loading="lazy" />
            <div class="min-w-0 flex-1">
              <p class="break-words text-[15px] font-medium leading-snug">{{ it.title }}</p>
              <p class="flex min-w-0 flex-wrap items-center gap-x-2 text-[13px] text-muted">
                <ChannelLink v-if="it.channel" :name="it.channel" :id="it.channelId" />
                <span v-if="it.uploaded" class="shrink-0 tabular-nums" :title="fmtAgo(it.uploaded)">{{ fmtAgo(it.uploaded, true) }}</span>
              </p>
            </div>
            <button
              class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full transition disabled:opacity-40"
              :class="added.has(it.videoId) ? 'text-accent' : 'text-fg hover:bg-white/10'"
              :aria-label="`Add to the queue again: ${it.title}`"
              title="Add to the queue again"
              :disabled="!canAdd"
              @click="add(it, false)"
            >
              <Icon :name="added.has(it.videoId) ? 'check' : 'plus'" :size="20" />
            </button>
          </li>
        </ul>
      </template>
      <p v-else class="px-1 py-6 text-center text-[15px] text-muted">Type a title or artist, or paste a link.</p>
    </div>

    <p v-else-if="channel && !results.length" class="fill-glass rounded-[18px] p-3 text-sm text-muted">
      No videos in this order yet.
    </p>

    <div v-else-if="playlist && !results.length" class="fill-glass rounded-[18px] p-3 text-sm text-muted">
      This playlist is empty or all its videos are private.
    </div>

    <p v-else-if="noResults" class="px-1 py-6 text-center text-[15px] text-muted">
      No results for “{{ q.trim() }}”.
    </p>

    <template v-else>
    <section
      v-if="playlist"
      class="fill-glass flex flex-col gap-3 rounded-[22px] p-3"
      aria-label="Playlist"
    >
      <div class="flex items-start gap-3">
        <img :src="results[0].thumb" alt="" class="h-12 w-20 shrink-0 rounded-[10px] object-cover" />
        <div class="min-w-0 flex-1">
          <h2 class="break-words text-[15px] font-semibold leading-snug">{{ playlist.title || 'Playlist' }}</h2>
          <p class="text-[13px] tabular-nums text-muted">
            {{ results.length }} {{ results.length === 1 ? 'song' : 'songs' }}<span v-if="playlistTotal"> · {{ fmtTime(playlistTotal) }}</span>
          </p>
        </div>
      </div>
      <div class="flex gap-2">
        <button
          class="press h-11 flex-1 whitespace-nowrap rounded-full px-3.5 text-sm font-medium text-muted hover:bg-white/10 hover:text-fg disabled:opacity-40"
          :disabled="!canAdd || playlistAdded"
          @click="addAll(true)"
        >
          Play next
        </button>
        <button
          class="press flex h-11 flex-1 items-center justify-center gap-1.5 whitespace-nowrap rounded-full bg-accent-fill px-4 text-sm font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]"
          :class="{ 'opacity-40': !canAdd }"
          :disabled="!canAdd || playlistAdded"
          @click="addAll(false)"
        >
          <Icon :name="playlistAdded ? 'check' : 'plus'" :size="18" />
          {{ playlistAdded ? 'Added' : 'Add all' }}
        </button>
      </div>
    </section>

    <ul class="space-y-0.5 xl:grid xl:grid-cols-2 xl:gap-x-3 xl:gap-y-0.5 xl:space-y-0">
      <li
        v-for="row in rows"
        :key="'list' in row ? 'pl:' + row.list.id : 'chan' in row ? 'ch:' + row.chan.id : row.song.videoId"
        class="rounded-[18px] transition-colors hover:bg-white/[0.06]"
      >
        <button
          v-if="'list' in row"
          class="press flex w-full items-center gap-3 rounded-[18px] p-1.5 text-left"
          :aria-label="`Open playlist: ${row.list.title}`"
          @click="openPlaylist(row.list)"
        >
          <div class="relative h-12 w-20 shrink-0 overflow-hidden rounded-[10px] bg-white/[0.08]">
            <img v-if="row.list.thumb" :src="row.list.thumb" alt="" class="h-full w-full object-cover" loading="lazy" />
            <Icon v-else name="list" :size="22" class="absolute inset-0 m-auto text-muted" />
          </div>
          <div class="min-w-0 flex-1">
            <p class="break-words text-[15px] font-medium leading-snug">{{ row.list.title }}</p>
            <p class="flex min-w-0 items-center gap-1.5 text-[13px] text-muted">
              <Icon name="list" :size="13" class="opacity-80" /><span class="shrink-0">Playlist</span>
              <span v-if="row.list.channel" class="truncate">· {{ row.list.channel }}</span>
            </p>
          </div>
          <Icon name="chevronRight" :size="20" class="mr-2 shrink-0 text-muted" />
        </button>
        <button
          v-else-if="'chan' in row"
          class="press flex w-full items-center gap-3 rounded-[18px] p-1.5 text-left"
          :aria-label="`Open channel: ${row.chan.title}`"
          @click="openChannel(row.chan)"
        >
          <!-- as wide as a thumbnail, so the names line up with the song titles -->
          <span class="flex h-12 w-20 shrink-0 items-center justify-center">
            <span class="flex h-12 w-12 items-center justify-center overflow-hidden rounded-full bg-white/[0.08] text-muted">
              <img
                v-if="row.chan.thumb && !broken.has(row.chan.thumb)"
                :src="row.chan.thumb"
                alt=""
                class="h-full w-full object-cover"
                loading="lazy"
                referrerpolicy="no-referrer"
                @error="avatarFailed(row.chan.thumb)"
              />
              <Icon v-else name="users" :size="20" />
            </span>
          </span>
          <div class="min-w-0 flex-1">
            <p class="break-words text-[15px] font-medium leading-snug">{{ row.chan.title }}</p>
            <p class="flex min-w-0 items-center gap-1.5 text-[13px] text-muted">
              <span class="shrink-0">Channel</span>
              <span v-if="row.chan.subs" class="truncate tabular-nums">· {{ fmtCount(row.chan.subs) }} subscriber</span>
            </p>
          </div>
          <Icon name="chevronRight" :size="20" class="mr-2 shrink-0 text-muted" />
        </button>
        <div v-else class="flex items-center gap-3 p-1.5">
        <div class="relative shrink-0">
          <img :src="row.song.thumb" alt="" class="h-12 w-20 rounded-[10px] object-cover" loading="lazy" />
          <span
            v-if="row.song.duration"
            class="absolute bottom-1 right-1 rounded-md bg-black/70 px-1 text-[10px] font-medium tabular-nums text-white"
          >
            {{ fmtTime(row.song.duration) }}
          </span>
        </div>
        <div class="min-w-0 flex-1">
          <p class="break-words text-[15px] font-medium leading-snug">{{ row.song.title }}</p>
          <p class="flex min-w-0 flex-wrap items-center gap-x-2 text-[13px] text-muted">
            <!-- on a channel's own page every row would repeat its name -->
            <ChannelLink v-if="!channel && row.song.channel" :name="row.song.channel" :id="row.song.channelId" />
            <span v-if="row.song.views" class="flex shrink-0 items-center gap-1 tabular-nums" :title="fmtViews(row.song.views)">
              <Icon name="eye" :size="13" class="opacity-80" /><span class="sr-only">Views </span>{{ fmtCount(row.song.views) }}
            </span>
            <span v-if="row.song.uploaded" class="shrink-0 tabular-nums" :title="fmtAgo(row.song.uploaded)">
              {{ fmtAgo(row.song.uploaded, true) }}
            </span>
          </p>
        </div>
        <div class="flex shrink-0 items-center">
          <button
            class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg disabled:opacity-40"
            :aria-label="`Play next: ${row.song.title}`"
            title="Play next"
            :disabled="!canAdd"
            @click="add(row.song, true)"
          >
            <Icon name="playnext" :size="18" />
          </button>
          <button
            class="press flex h-11 w-11 items-center justify-center rounded-full transition disabled:opacity-40"
            :class="added.has(row.song.videoId) ? 'text-accent' : 'text-fg hover:bg-white/10'"
            :aria-label="`Add to the queue: ${row.song.title}`"
            title="Add to the queue"
            :disabled="!canAdd"
            @click="add(row.song, false)"
          >
            <Icon :name="added.has(row.song.videoId) ? 'check' : 'plus'" :size="20" />
          </button>
        </div>
        </div>
      </li>
    </ul>

    <template v-if="!playlist && results.length">
      <div v-if="loadingMore" class="space-y-1 xl:grid xl:grid-cols-2 xl:gap-x-3 xl:gap-y-1 xl:space-y-0" aria-busy="true" aria-label="Loading more results">
        <div v-for="i in 2" :key="i" class="flex animate-pulse gap-3 p-1.5">
          <div class="h-12 w-20 rounded-[10px] bg-white/[0.08]" />
          <div class="flex-1 space-y-2 py-1.5">
            <div class="h-3 w-3/4 rounded-full bg-white/[0.08]" />
            <div class="h-3 w-1/3 rounded-full bg-white/[0.08]" />
          </div>
        </div>
      </div>
      <div v-else-if="moreError" class="fill-glass flex items-center gap-3 rounded-[18px] p-3">
        <p class="min-w-0 flex-1 text-sm text-muted">Could not load more results: {{ moreError }}</p>
        <button
          class="press h-9 shrink-0 rounded-full bg-white/[0.07] px-3.5 text-[13px] font-medium text-muted hover:bg-white/10 hover:text-fg"
          @click="loadMore"
        >
          Try again
        </button>
      </div>
      <p v-else-if="!more" class="px-1 py-3 text-center text-[13px] text-muted">
        <template v-if="channel">{{ capped ? 'That is the top 96 videos. Search a title for the rest.' : 'No more videos.' }}</template>
        <template v-else>{{ capped ? 'Not found yet? Try other keywords.' : 'No more results.' }}</template>
      </p>
      <div v-if="more" ref="sentinel" aria-hidden="true" class="h-px" />
    </template>
    </template>
  </div>
</template>
