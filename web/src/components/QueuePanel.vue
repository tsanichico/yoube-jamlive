<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import draggable from 'vuedraggable'
import type { Item } from '../api/protocol'
import { useRoom } from '../stores/room'
import { fmtAgo, fmtCount, fmtTime, fmtViews, toAddItem } from '../util'
import BpmTag from './BpmTag.vue'
import ChannelLink from './ChannelLink.vue'
import Icon from './Icon.vue'

const room = useRoom()
const emit = defineEmits<{ search: [] }>()
const canEdit = computed(() => room.can('queue'))
const canPlay = computed(() => room.can('playback'))

// Local copy so drag-and-drop feels instant; replaced by server state.
const list = ref<Item[]>([])
const dragging = ref(false)
watch(
  () => room.state?.queue,
  (q) => {
    if (!dragging.value) list.value = q ? [...q] : []
  },
  { immediate: true },
)

function onEnd(e: { oldIndex?: number; newIndex?: number }) {
  dragging.value = false
  const { oldIndex, newIndex } = e
  if (oldIndex === undefined || newIndex === undefined || oldIndex === newIndex) return
  const moved = list.value[newIndex]
  const afterId = newIndex > 0 ? list.value[newIndex - 1].id : ''
  room.send('queue.move', { id: moved.id, afterId })
}

const total = computed(() => list.value.reduce((s, it) => s + (it.duration || 0), 0))
const showHistory = ref(false)
const history = computed(() => [...(room.state?.history ?? [])].reverse())

function clearQueue() {
  if (confirm('Remove every song from the queue?')) room.send('queue.clear')
}
</script>

<template>
  <div class="space-y-3 lg:mx-auto lg:max-w-3xl">
    <div class="flex items-end justify-between gap-3 px-1">
      <div class="min-w-0">
        <h2 class="text-[20px] font-semibold tracking-[-0.015em]">Up next</h2>
        <p class="text-[13px] text-muted">
          {{ list.length }} {{ list.length === 1 ? 'song' : 'songs' }}<span v-if="total"> · {{ fmtTime(total) }}</span>
          <span v-if="room.state?.locks.queue" class="ml-1 inline-flex items-center gap-0.5">
            · <Icon name="lock" :size="12" /> locked by the host
          </span>
        </p>
      </div>
      <button
        v-if="list.length && canEdit"
        class="press fill-glass h-8 shrink-0 rounded-full px-3 text-[13px] font-medium text-muted hover:text-fg"
        @click="clearQueue"
      >
        Clear
      </button>
    </div>

    <div v-if="!list.length" class="flex flex-col items-center gap-3 rounded-[22px] px-6 py-10 text-center">
      <span class="fill-glass flex h-14 w-14 items-center justify-center rounded-full text-muted">
        <Icon name="music" :size="26" />
      </span>
      <p class="text-[15px] text-muted">The queue is empty. Search for a song or paste a YouTube link.</p>
      <button
        class="press h-10 rounded-full bg-accent-fill px-5 text-sm font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]"
        @click="emit('search')"
      >
        Search for a song
      </button>
    </div>

    <draggable
      v-model="list"
      item-key="id"
      handle=".handle"
      :animation="200"
      :disabled="!canEdit"
      ghost-class="opacity-30"
      drag-class="drag-lift"
      tag="ul"
      class="space-y-0.5"
      @start="dragging = true"
      @end="onEnd"
    >
      <template #item="{ element, index }: { element: Item; index: number }">
        <li class="group relative flex items-center gap-2 rounded-[18px] p-1.5 transition-colors hover:bg-white/[0.06] focus-within:bg-white/[0.06]">
          <button
            v-if="canEdit"
            class="handle flex h-11 w-7 shrink-0 cursor-grab touch-none items-center justify-center text-faint hover:text-muted active:cursor-grabbing"
            aria-label="Drag to reorder"
          >
            <Icon name="grip" :size="18" />
          </button>
          <span v-else class="w-6 shrink-0 text-center text-xs tabular-nums text-faint">{{ index + 1 }}</span>
          <img :src="element.thumb" alt="" class="h-11 w-[72px] shrink-0 rounded-[10px] object-cover" loading="lazy" />
          <div class="min-w-0 flex-1">
            <p class="break-words text-[15px] font-medium leading-snug">{{ element.title }}</p>
            <!-- the video: whose it is and how old; the line below is about the queue -->
            <p v-if="element.channel || element.uploaded" class="flex min-w-0 flex-wrap items-center gap-x-2 text-[13px] text-muted">
              <ChannelLink v-if="element.channel" :name="element.channel" :id="element.channelId" />
              <span v-if="element.uploaded" class="shrink-0 tabular-nums" :title="fmtAgo(element.uploaded)">
                {{ fmtAgo(element.uploaded, true) }}
              </span>
            </p>
            <p class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] text-muted">
              <span class="shrink-0 tabular-nums">{{ element.duration ? fmtTime(element.duration) : 'LIVE' }}</span>
              <span v-if="element.views" class="flex shrink-0 items-center gap-1 tabular-nums" :title="fmtViews(element.views)">
                <Icon name="eye" :size="13" class="opacity-80" /><span class="sr-only">Views </span>{{ fmtCount(element.views) }}
              </span>
              <BpmTag v-if="element.bpm" :bpm="element.bpm" :shift="index === 0 ? room.state?.nextSync : null" />
              <span v-if="element.addedBy" class="max-w-full break-words">{{ element.addedBy }}</span>
            </p>
          </div>
          <div
            class="flex shrink-0 transition-opacity [@media(hover:hover)]:absolute [@media(hover:hover)]:inset-y-0 [@media(hover:hover)]:right-1 [@media(hover:hover)]:items-center [@media(hover:hover)]:rounded-r-[18px] [@media(hover:hover)]:bg-[linear-gradient(90deg,transparent,rgb(38_34_46)_28%)] [@media(hover:hover)]:pl-8 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-focus-within:opacity-100 [@media(hover:hover)]:group-hover:opacity-100"
          >
            <button
              v-if="canPlay"
              class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
              :aria-label="`Play now: ${element.title}`"
              title="Play now"
              @click="room.send('playNow', { id: element.id })"
            >
              <Icon name="play" :size="16" />
            </button>
            <button
              v-if="canEdit"
              class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
              :aria-label="`Remove: ${element.title}`"
              title="Remove"
              @click="room.send('queue.remove', { id: element.id })"
            >
              <Icon name="trash" :size="16" />
            </button>
          </div>
        </li>
      </template>
    </draggable>

    <div v-if="history.length" class="border-t border-line px-1 pt-3">
      <button
        class="press flex h-9 items-center gap-1 rounded-full text-[13px] font-medium text-muted hover:text-fg"
        :aria-expanded="showHistory"
        @click="showHistory = !showHistory"
      >
        {{ showHistory ? 'Hide' : 'Show' }} history ({{ history.length }})
        <Icon name="chevronDown" :size="16" class="transition-transform" :class="showHistory ? 'rotate-180' : ''" />
      </button>
      <ul v-if="showHistory" class="-mx-1 mt-1 space-y-0.5">
        <li
          v-for="(it, i) in history"
          :key="it.id + i"
          class="flex items-center gap-2 rounded-[18px] p-1.5 transition-colors hover:bg-white/[0.06]"
        >
          <img :src="it.thumb" alt="" class="h-9 w-14 shrink-0 rounded-[9px] object-cover opacity-70" loading="lazy" />
          <div class="min-w-0 flex-1">
            <p class="break-words text-sm leading-snug text-muted">{{ it.title }}</p>
            <p class="truncate text-xs text-faint">{{ it.addedBy }}</p>
          </div>
          <button
            v-if="canEdit"
            class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
            :aria-label="`Add to the queue again: ${it.title}`"
            title="Add to the queue again"
            @click="room.send('queue.add', toAddItem(it))"
          >
            <Icon name="plus" :size="18" />
          </button>
        </li>
      </ul>
    </div>
  </div>
</template>
