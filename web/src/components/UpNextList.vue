<script setup lang="ts">
// The next few songs, at the foot of the desktop "Sedang diputar" column.
// Reading only: reordering and removing live on the Antrian page.
// max 0 leaves the heading with its count and the link (short screens with lyrics open).
import { computed } from 'vue'
import { useRoom } from '../stores/room'
import { fmtTime } from '../util'
import BpmTag from './BpmTag.vue'
import MarqueeText from './MarqueeText.vue'

const props = defineProps<{ max: number }>()
const emit = defineEmits<{ queue: [] }>()

const room = useRoom()
const queue = computed(() => room.state?.queue ?? [])
const shown = computed(() => queue.value.slice(0, props.max))
const rest = computed(() => queue.value.length - shown.value.length)
</script>

<template>
  <section aria-labelledby="upnext-title">
    <div class="flex h-11 items-center justify-between gap-2 pl-1">
      <h2 id="upnext-title" class="text-[15px] font-semibold">
        Up next
        <span v-if="queue.length" class="font-normal tabular-nums text-muted">{{ queue.length }}</span>
      </h2>
      <button
        class="press -mr-1 h-11 shrink-0 rounded-full px-3 text-[13px] font-medium text-muted hover:bg-white/10 hover:text-fg"
        @click="emit('queue')"
      >
        {{ queue.length ? 'See all' : 'Open the queue' }}
      </button>
    </div>

    <p v-if="!queue.length" class="px-1 pb-1 text-[13px] text-muted">The queue is empty. Add songs from Search.</p>
    <ul v-else-if="shown.length" class="space-y-0.5">
      <li v-for="(it, i) in shown" :key="it.id" class="flex items-center gap-3 rounded-[14px] py-1.5 pl-1">
        <img :src="it.thumb" alt="" class="h-10 w-16 shrink-0 rounded-[10px] object-cover" loading="lazy" />
        <div class="min-w-0 flex-1">
          <MarqueeText :text="it.title" class="text-[14px] font-medium leading-tight" />
          <p class="mt-0.5 flex items-center gap-2 text-[12px] text-muted">
            <span class="tabular-nums">{{ it.duration ? fmtTime(it.duration) : 'LIVE' }}</span>
            <BpmTag v-if="it.bpm" :bpm="it.bpm" :shift="i === 0 ? room.state?.nextSync : null" />
          </p>
        </div>
      </li>
    </ul>
    <p v-if="rest > 0 && shown.length" class="px-1 pt-1 text-[12px] tabular-nums text-faint">and {{ rest }} more {{ rest === 1 ? 'song' : 'songs' }}</p>
  </section>
</template>
