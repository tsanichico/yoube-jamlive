<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { AuditEntry } from '../api/protocol'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const room = useRoom()
const query = ref('')
const onlyDenied = ref(false)
const closeBtn = ref<HTMLButtonElement | null>(null)

const SHOWN = 300

const verbs: Record<string, (d: string) => string> = {
  join: (d) => 'joined as ' + d,
  leave: () => 'left',
  'queue.add': (d) => 'added ' + d,
  'queue.remove': (d) => 'removed ' + d,
  'queue.move': (d) => 'moved ' + d,
  'queue.clear': (d) => 'cleared the queue (' + d + ')',
  playNow: (d) => 'played now ' + d,
  play: (d) => 'played ' + d,
  pause: (d) => 'paused ' + d,
  next: () => 'skipped to the next song',
  prev: () => 'went back to the previous song',
  seek: (d) => 'jumped to ' + d,
  'volume.set': (d) => 'volume ' + d,
  'volume.mute': (d) => (d === 'on' ? 'mute' : 'unmute'),
  'crossfade.set': (d) => 'crossfade ' + d,
  'bpmSync.set': (d) => 'BPM sync ' + d,
  'eq.preset': (d) => 'preset EQ ' + d,
  'eq.bands': () => 'changed the EQ bands',
  'eq.bypass': (d) => 'bypass EQ ' + d,
  'sound.play': (d) => 'played sound ' + d,
  'sound.stop': () => 'stopped the soundboard',
  'lyrics.set': (d) =>
    d === 'no lyrics' ? 'marked the song as having no lyrics' : d === 'automatic' ? 'set the lyrics back to automatic' : 'chose lyrics ' + d,
  'lyrics.offset': (d) => {
    const v = parseFloat(d) // server sends "+1.5 s"
    return !v ? 'reset the lyrics timing' : 'shifted the lyrics ' + d.replace('-', '−')
  },
  'jumpscare.send': (d) => 'sent a jumpscare to ' + d,
  'reload.all': (d) => 'reloaded the web page for ' + d,
  'vote.start': (d) => 'proposed a vote: ' + (attempts[d] ?? d),
  'vote.cast': (d) => 'voted ' + d,
  'voteMode.set': (d) => 'vote mode ' + d,
  'christmas.set': (d) => 'Christmas theme ' + d,
  'lock.set': (d) => {
    const [key, v] = d.split('=')
    return (v === 'on' ? 'locked ' : 'unlocked ') + key
  },
  kick: (d) => 'kicked ' + d,
  'audit.clear': () => 'cleared the log',
}

// a denied attempt carries no detail (nothing ran), so name the action only
const attempts: Record<string, string> = {
  'jumpscare.send': 'send a jumpscare',
  'queue.add': 'add a song',
  'queue.remove': 'remove a song',
  'queue.move': 'move a song',
  'queue.clear': 'clear the queue',
  playNow: 'play a song now',
  play: 'play',
  pause: 'pause',
  seek: 'seek',
  next: 'skip to the next song',
  prev: 'go back to the previous song',
  'volume.set': 'change the volume',
  'volume.mute': 'mute',
  'crossfade.set': 'change the crossfade',
  'bpmSync.set': 'change BPM sync',
  'eq.preset': 'change the EQ preset',
  'eq.bands': 'change the EQ bands',
  'eq.bypass': 'bypass EQ',
  'sound.play': 'play a sound',
  'sound.stop': 'stop the soundboard',
  'lyrics.set': 'change the lyrics',
  'lyrics.offset': 'sync the lyrics',
  'vote.cast': 'vote',
  'voteMode.set': 'change vote mode',
  'christmas.set': 'change the Christmas theme',
}

function describe(e: AuditEntry): string {
  if (e.denied) return 'tried to ' + (attempts[e.action] ?? e.action)
  const f = verbs[e.action]
  return f ? f(e.detail) : e.action
}

const timeFmt = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
const dayFmt = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })
function clock(at: number): string {
  return timeFmt.format(new Date(at)).replaceAll('.', ':')
}
function day(at: number): string {
  const d = new Date(at)
  return new Date().toDateString() === d.toDateString() ? '' : dayFmt.format(d)
}

const deniedCount = computed(() => room.audit.filter((e) => e.denied).length)

/** Newest first, filtered. */
const rows = computed(() => {
  const q = query.value.trim().toLowerCase()
  const out: { e: AuditEntry; text: string }[] = []
  for (let i = room.audit.length - 1; i >= 0 && out.length < SHOWN; i--) {
    const e = room.audit[i]
    if (onlyDenied.value && !e.denied) continue
    const text = describe(e)
    if (q && ![e.actorName, text, e.ip, e.device].join(' ').toLowerCase().includes(q)) continue
    out.push({ e, text })
  }
  return out
})

function clear() {
  if (confirm('Clear the whole activity log?')) room.send('audit.clear')
}

function onKey(ev: KeyboardEvent) {
  if (ev.key === 'Escape') emit('close')
}
watch(
  () => props.open,
  async (o) => {
    if (o) {
      window.addEventListener('keydown', onKey)
      await nextTick()
      closeBtn.value?.focus()
    } else {
      window.removeEventListener('keydown', onKey)
    }
  },
)
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Transition
    enter-from-class="opacity-0"
    leave-to-class="opacity-0"
    enter-active-class="transition duration-300"
    leave-active-class="transition duration-200"
  >
    <div
      v-if="open"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-3 sm:p-6"
      @click.self="emit('close')"
    >
      <div
        class="glass-thick flex max-h-[min(46rem,calc(100dvh-1.5rem))] w-full max-w-4xl flex-col overflow-hidden rounded-[28px]"
        role="dialog"
        aria-modal="true"
        aria-labelledby="audit-title"
      >
        <header class="flex items-start gap-3 px-5 pb-3 pt-5">
          <div class="min-w-0 flex-1">
            <h2 id="audit-title" class="text-[20px] font-semibold tracking-[-0.015em]">Activity log</h2>
            <p class="mt-0.5 text-[13px] text-muted">Who did what, from which device. Only the host sees this.</p>
          </div>
          <button
            ref="closeBtn"
            class="press -mr-2 -mt-1 flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
            aria-label="Close activity log"
            @click="emit('close')"
          >
            <Icon name="x" :size="20" />
          </button>
        </header>

        <div class="flex flex-wrap items-center gap-2 px-5 pb-3">
          <label class="relative min-w-0 flex-1 basis-56">
            <Icon name="search" :size="18" class="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted" />
            <input
              v-model="query"
              type="search"
              placeholder="Search name, action, IP or device"
              aria-label="Search log"
              class="fill-glass h-12 w-full rounded-full pl-11 pr-4 text-[16px] outline-none placeholder:text-muted focus:shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.7)] focus-visible:outline-none"
            />
          </label>
          <button
            class="press h-9 shrink-0 rounded-full px-4 text-[14px] font-medium tabular-nums"
            :class="!onlyDenied ? 'bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]' : 'fill-glass text-muted hover:text-fg'"
            :aria-pressed="!onlyDenied"
            @click="onlyDenied = false"
          >
            All {{ room.audit.length }}
          </button>
          <button
            class="press h-9 shrink-0 rounded-full px-4 text-[14px] font-medium tabular-nums"
            :class="onlyDenied ? 'bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]' : 'fill-glass text-muted hover:text-fg'"
            :aria-pressed="onlyDenied"
            @click="onlyDenied = true"
          >
            Denied {{ deniedCount }}
          </button>
          <button
            v-if="room.audit.length"
            class="press fill-glass h-9 shrink-0 rounded-full px-4 text-[14px] font-medium text-muted hover:text-fg"
            @click="clear"
          >
            Clear log
          </button>
        </div>

        <div class="hidden gap-4 border-t border-line px-5 pb-2 pt-3 text-[12px] font-medium text-faint sm:grid sm:grid-cols-[5.5rem_minmax(0,1fr)_minmax(0,1.5fr)_8rem_minmax(0,1fr)]">
          <span>Time</span><span>Who</span><span>Action</span><span>IP</span><span>Device</span>
        </div>

        <p v-if="!rows.length" class="border-t border-line px-5 py-10 text-center text-[15px] text-muted sm:border-t-0">
          {{
            room.audit.length
              ? 'Nothing matches this filter.'
              : 'No activity yet. Guest and host actions show up here.'
          }}
        </p>
        <ul v-else class="min-h-0 flex-1 divide-y divide-line overflow-y-auto border-t border-line px-5 sm:border-t-0" role="log" aria-live="polite">
          <li
            v-for="{ e, text } in rows"
            :key="e.id"
            class="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-0.5 py-3 text-[14px] sm:grid-cols-[5.5rem_minmax(0,1fr)_minmax(0,1.5fr)_8rem_minmax(0,1fr)] sm:items-baseline"
          >
            <span class="order-2 text-right text-[12px] font-medium tabular-nums text-faint sm:order-none sm:text-left">
              {{ clock(e.at) }}<span v-if="day(e.at)" class="block">{{ day(e.at) }}</span>
            </span>
            <span class="order-1 min-w-0 font-semibold sm:order-none">
              {{ e.actorName }}<span v-if="e.actorHost" class="ml-1.5 text-[12px] font-medium text-muted">host</span>
            </span>
            <span class="order-3 col-span-2 min-w-0 sm:order-none sm:col-span-1" :class="e.denied ? 'text-amber-300' : 'text-muted'">
              {{ text }}<span v-if="e.denied" class="ml-1 text-[12px] font-medium">· denied, locked</span>
            </span>
            <span class="order-4 col-span-2 text-[13px] tabular-nums text-faint sm:order-none sm:col-span-1 sm:text-[14px] sm:text-muted">
              {{ e.ip || '-' }}<span class="sm:hidden"> · {{ e.device || 'unknown device' }}</span>
            </span>
            <span class="hidden min-w-0 text-muted sm:block">{{ e.device || '-' }}</span>
          </li>
        </ul>
        <p v-if="room.audit.length > SHOWN && rows.length >= SHOWN" class="border-t border-line px-5 py-2.5 text-[12px] text-faint">
          Showing the latest {{ SHOWN }} actions.
        </p>
      </div>
    </div>
  </Transition>
</template>
