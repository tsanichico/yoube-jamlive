<script setup lang="ts">
// "More" (phones): the destinations that do not get a dock tab of their own.
// On desktop each of them is a rail item, so this page is never shown there.
import { computed } from 'vue'
import { unseenCount } from '../composables/news'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'

const emit = defineEmits<{ open: [id: 'audio' | 'people' | 'settings'] }>()
const room = useRoom()
const people = computed(() => room.state?.members.length ?? 0)

const rows = computed(() => [
  // a room without a host speaker has no volume or EQ, only the crossfade
  { id: 'audio' as const, icon: 'sliders', label: 'Audio', hint: room.state?.headless ? 'Crossfade, BPM sync' : 'Volume host, crossfade, DJ EQ', badge: 0 },
  {
    id: 'people' as const,
    icon: 'users',
    label: 'People',
    hint: room.isHost ? `${people.value} here, join QR, host controls` : `${people.value} here, join QR`,
    badge: 0,
  },
  { id: 'settings' as const, icon: 'settings', label: 'Settings', hint: 'Name, lyrics, appearance on this device', badge: unseenCount.value },
])
</script>

<template>
  <nav aria-label="More">
    <ul class="fill-glass divide-y divide-line overflow-hidden rounded-[22px]">
      <li v-for="r in rows" :key="r.id">
        <button
          class="flex min-h-[72px] w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-white/[0.06] focus-visible:-outline-offset-2 active:bg-white/[0.1]"
          @click="emit('open', r.id)"
        >
          <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-[12px] bg-white/10 text-muted">
            <Icon :name="r.icon" :size="22" />
          </span>
          <span class="min-w-0 flex-1">
            <span class="block text-[17px] font-semibold">{{ r.label }}</span>
            <span class="block text-[13px] text-muted">{{ r.hint }}</span>
          </span>
          <span
            v-if="r.badge"
            class="min-w-5 shrink-0 rounded-full bg-white px-1.5 text-center text-[11px] font-semibold leading-5 text-[#16141c] tabular-nums"
          >
            {{ r.badge }}<span class="sr-only"> new</span>
          </span>
          <Icon name="chevronRight" :size="20" class="shrink-0 text-muted" />
        </button>
      </li>
    </ul>
  </nav>
</template>
