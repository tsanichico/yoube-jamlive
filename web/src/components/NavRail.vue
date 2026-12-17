<script setup lang="ts">
// Desktop navigation rail (>=1024px): the app mark with the connection dot,
// the destinations, and who you are. On phones the header and the dock do this.
import { useRoom } from '../stores/room'
import FestiveTrim from './FestiveTrim.vue'
import Icon from './Icon.vue'
import TabBar, { type TabDef } from './TabBar.vue'

defineProps<{ tabs: TabDef[]; modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [id: string]; rename: [] }>()
const room = useRoom()
</script>

<template>
  <nav
    aria-label="Navigation"
    class="glass no-scrollbar relative flex min-h-0 flex-col items-center gap-3 overflow-y-auto overflow-x-hidden rounded-[28px] px-2 pb-3 pt-4"
  >
    <FestiveTrim cap />

    <div class="relative shrink-0">
      <div
        class="flex h-10 w-10 items-center justify-center rounded-[12px] bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3),0_6px_16px_-6px_rgb(var(--accent-fill-rgb)/0.8)]"
      >
        <Icon name="play" :size="18" />
        <span class="sr-only">Yoube Jam</span>
      </div>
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
      <span
        class="absolute -bottom-1 -right-1 h-3 w-3 rounded-full shadow-[0_0_0_2.5px_rgb(38_34_46)]"
        :class="room.connected ? 'bg-emerald-400' : 'animate-pulse bg-amber-400'"
        role="status"
        :aria-label="room.connected ? 'Connected' : 'Connecting…'"
        :title="room.connected ? 'Connected' : 'Connecting…'"
      />
    </div>

    <TabBar variant="rail" :tabs="tabs" :model-value="modelValue" @update:model-value="(id) => emit('update:modelValue', id)" />

    <div class="min-h-2 flex-1" />

    <span v-if="room.isHost" class="flex shrink-0 flex-col items-center text-[11px] font-medium text-muted">
      <Icon name="crown" :size="16" /> host
    </span>
    <button
      class="press fill-glass flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-[15px] font-semibold uppercase hover:bg-white/[0.12]"
      :aria-label="room.name ? `Change name, now ${room.name}` : 'Set your name'"
      :title="room.name ? `${room.name} · change name` : 'Set your name'"
      @click="emit('rename')"
    >
      {{ (room.name || '?').slice(0, 1) }}
    </button>
  </nav>
</template>
