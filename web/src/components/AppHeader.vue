<script setup lang="ts">
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'

const room = useRoom()
const emit = defineEmits<{ rename: [] }>()
</script>

<template>
  <div class="flex h-14 items-center gap-2.5">
    <div
      class="relative flex h-8 w-8 items-center justify-center rounded-[10px] bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3),0_6px_16px_-6px_rgb(var(--accent-fill-rgb)/0.8)]"
    >
      <Icon name="play" :size="15" />
      <!-- Christmas: a Santa hat on the app mark -->
      <svg
        v-if="room.state?.christmas"
        class="pointer-events-none absolute -right-[9px] -top-[11px] h-[18px] w-[22px] rotate-[16deg]"
        viewBox="0 0 22 18"
        aria-hidden="true"
      >
        <path d="M2.5 13.5C3 7.5 7.5 2.5 12.5 2.5c3.6 0 5.8 3 6.5 8L16.5 13.5Z" fill="var(--xmas-red)" />
        <path d="M12.5 2.5c3.6 0 5.8 3 6.5 8l-2.3 1.6C16.4 8 15 4.4 12.5 2.5Z" fill="rgb(0 0 0 / 0.18)" />
        <rect x="1" y="12" width="16.5" height="5" rx="2.5" fill="var(--snow)" />
        <circle cx="19" cy="11" r="2.7" fill="var(--snow)" />
      </svg>
    </div>
    <span class="text-[17px] font-semibold tracking-[-0.01em]">Yoube Jam</span>
    <span
      class="ml-0.5 h-2 w-2 rounded-full"
      :class="room.connected ? 'bg-emerald-400 shadow-[0_0_0_3px_rgb(52_211_153/0.18)]' : 'animate-pulse bg-amber-400'"
      role="status"
      :aria-label="room.connected ? 'Connected' : 'Connecting…'"
      :title="room.connected ? 'Connected' : 'Connecting…'"
    />
    <div class="flex-1" />
    <span v-if="room.isHost" class="hidden items-center gap-1 text-xs font-medium text-muted sm:flex">
      <Icon name="crown" :size="14" /> host
    </span>
    <button
      class="press fill-glass flex h-9 items-center gap-2 rounded-full py-1 pl-1 pr-3 text-sm font-medium hover:bg-white/[0.12]"
      aria-label="Change name"
      @click="emit('rename')"
    >
      <span class="flex h-7 w-7 items-center justify-center rounded-full bg-white/[0.12] text-xs font-semibold uppercase">
        {{ (room.name || '?').slice(0, 1) }}
      </span>
      <span class="max-w-28 truncate">{{ room.name || 'Name' }}</span>
    </button>
  </div>
</template>
