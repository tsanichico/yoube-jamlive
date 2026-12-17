<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { ChatMessage } from '../api/protocol'
import { useMedia } from '../composables/media'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'

// active: this tab is the one on screen (v-show keeps the panel mounted).
const props = defineProps<{ active: boolean }>()

const room = useRoom()
const isLg = useMedia('(min-width: 1024px)')
const canSend = computed(() => room.can('chat'))

const draft = ref('')
// the server refuses faster sends; hold the text instead of losing it
let sentAt = 0
function submit() {
  const text = draft.value.trim()
  if (!text || !canSend.value) return
  if (!room.connected) return room.toast('Not connected to the server', 'error')
  if (Date.now() - sentAt < 600) return
  sentAt = Date.now()
  room.send('chat.send', { text })
  draft.value = ''
  follow = true
}

const clock = (at: number) => new Date(at).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
/** Name and time are shown once per run of messages from the same person. */
function startsRun(i: number): boolean {
  const m = room.chat[i]
  const prev = room.chat[i - 1]
  return !prev || prev.senderId !== m.senderId || m.at - prev.at > 5 * 60_000
}

function remove(m: ChatMessage) {
  room.send('chat.delete', { id: m.id })
}
function clearAll() {
  if (confirm('Delete all messages?')) room.send('chat.clear')
}

// --- stay at the newest message unless the reader scrolled up ---
// lg scrolls the list itself; on phones the whole page scrolls.
const list = ref<HTMLElement>()
let follow = true
const scroller = () => (isLg.value ? list.value : (document.scrollingElement as HTMLElement | null))

function onScroll() {
  const el = scroller()
  if (el && props.active) follow = el.scrollHeight - el.scrollTop - el.clientHeight < 80
}
watch(
  [() => props.active, isLg],
  ([active, lg], _old, onCleanup) => {
    if (!active || lg) return
    window.addEventListener('scroll', onScroll, { passive: true })
    onCleanup(() => window.removeEventListener('scroll', onScroll))
  },
  { immediate: true },
)

async function toBottom() {
  await nextTick()
  const el = scroller()
  if (el) el.scrollTop = el.scrollHeight
}
watch(
  () => props.active,
  (active) => {
    if (!active) return
    follow = true
    toBottom()
  },
  { immediate: true },
)
watch(
  () => room.chat.at(-1)?.id,
  () => props.active && follow && toBottom(),
)
</script>

<template>
  <div class="flex min-h-[calc(100dvh-16rem)] flex-col gap-3 lg:mx-auto lg:h-full lg:min-h-0 lg:max-w-[40rem]">
    <div v-if="room.isHost && room.chat.length" class="flex justify-end">
      <button
        type="button"
        class="press flex h-9 items-center gap-1.5 rounded-full bg-white/[0.07] px-3.5 text-[13px] font-medium text-muted hover:bg-white/10 hover:text-fg"
        @click="clearAll"
      >
        <Icon name="trash" :size="14" /> Delete all
      </button>
    </div>

    <div
      ref="list"
      class="flex min-h-0 flex-1 flex-col lg:overflow-y-auto"
      role="log"
      aria-label="Chat messages"
      tabindex="0"
      @scroll.passive="onScroll"
    >
      <p v-if="!room.chat.length" class="m-auto max-w-[26ch] text-center text-[13px] text-muted">
        No messages yet. Say hi to the others in this room.
      </p>
      <!-- mt-auto keeps a short history next to the composer -->
      <ul v-else class="mt-auto">
        <li
          v-for="(m, i) in room.chat"
          :key="m.id"
          class="group flex flex-col"
          :class="[room.isMine(m) ? 'items-end' : 'items-start', startsRun(i) ? 'mt-3 first:mt-0' : 'mt-0.5']"
        >
          <p v-if="startsRun(i)" class="mb-1 flex max-w-full items-center gap-1.5 px-1 text-[12px] font-medium text-muted">
            <span class="truncate">{{ room.isMine(m) ? 'You' : m.senderName }}</span>
            <Icon v-if="m.senderHost" name="crown" :size="12" aria-label="host" />
            <span class="shrink-0 tabular-nums text-faint">{{ clock(m.at) }}</span>
          </p>
          <div class="flex max-w-full items-center gap-1" :class="room.isMine(m) ? 'flex-row-reverse' : ''">
            <p
              class="min-w-0 max-w-[32ch] whitespace-pre-wrap break-words rounded-[18px] px-3.5 py-2 text-[15px] leading-snug [overflow-wrap:anywhere]"
              :class="room.isMine(m) ? 'bg-white/[0.16]' : 'fill-glass'"
            >
              {{ m.text }}
            </p>
            <button
              v-if="room.isHost"
              type="button"
              class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg focus-visible:opacity-100 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100"
              :aria-label="`Delete message from ${m.senderName}`"
              title="Delete message"
              @click="remove(m)"
            >
              <Icon name="trash" :size="16" />
            </button>
          </div>
        </li>
      </ul>
    </div>

    <div class="sticky bottom-[calc(10.5rem+env(safe-area-inset-bottom))] z-10 lg:static">
      <p v-if="!canSend" class="glass-dock flex h-12 items-center justify-center gap-1.5 rounded-full text-[13px] text-muted lg:fill-glass">
        <Icon name="lock" :size="12" /> The host locked chat.
      </p>
      <form v-else class="glass-dock flex items-center gap-1 rounded-full p-1 lg:fill-glass" @submit.prevent="submit">
        <input
          v-model="draft"
          maxlength="300"
          enterkeyhint="send"
          autocomplete="off"
          aria-label="Write a message"
          placeholder="Write a message"
          class="h-11 min-w-0 flex-1 rounded-full bg-transparent px-4 text-[16px] outline-none placeholder:text-muted focus:shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.7)] focus-visible:outline-none"
        />
        <button
          type="submit"
          class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
          aria-label="Send message"
          :disabled="!draft.trim()"
        >
          <Icon name="send" :size="18" />
        </button>
      </form>
    </div>
  </div>
</template>
