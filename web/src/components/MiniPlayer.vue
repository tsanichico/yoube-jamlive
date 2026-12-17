<script setup lang="ts">
import { computed, ref } from 'vue'
import { useTransport } from '../composables/transport'
import { useRoom } from '../stores/room'
import FestiveTrim from './FestiveTrim.vue'
import Icon from './Icon.vue'
import MarqueeText from './MarqueeText.vue'

const room = useRoom()
const emit = defineEmits<{ open: [] }>()
const { cur, status, duration, canPlay, canStart, toggle, next } = useTransport()
const pct = computed(() => (duration.value > 0 ? Math.min(100, (room.position / duration.value) * 100) : 0))

const openBtn = ref<HTMLButtonElement>()
defineExpose({ focus: () => openBtn.value?.focus() })
</script>

<template>
  <div class="glass-dock relative flex h-16 items-center gap-1 overflow-hidden rounded-[22px] pl-2 pr-1.5">
    <FestiveTrim cap />
    <button
      ref="openBtn"
      class="flex min-w-0 flex-1 items-center gap-3 self-stretch rounded-[16px] text-left"
      aria-label="Open the player"
      @click="emit('open')"
    >
      <span class="relative h-11 w-11 shrink-0 overflow-hidden rounded-[12px] bg-white/10">
        <img v-if="cur" :src="cur.thumb" alt="" class="h-full w-full scale-[1.35] object-cover" />
        <Icon v-else name="music" :size="20" class="absolute inset-0 m-auto text-muted" />
      </span>
      <span class="min-w-0 flex-1">
        <MarqueeText :text="cur?.title ?? 'Nothing playing'" class="text-[15px] font-medium leading-tight" />
        <span class="block truncate text-[13px] text-muted">
          {{ cur ? cur.channel || 'YouTube' : 'Tap to open the player' }}
        </span>
      </span>
    </button>
    <button
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-35"
      :disabled="!canStart"
      :aria-label="status === 'playing' ? 'Pause' : 'Play'"
      @click="toggle"
    >
      <span
        v-if="status === 'loading'"
        class="h-5 w-5 animate-spin rounded-full border-2 border-current border-t-transparent"
      />
      <Icon v-else :name="status === 'playing' ? 'pause' : 'play'" :size="24" />
    </button>
    <button
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-35"
      :disabled="!canPlay || !cur"
      aria-label="Next"
      @click="next"
    >
      <Icon name="next" :size="22" />
    </button>
    <span class="pointer-events-none absolute inset-x-4 bottom-0 h-[2px] overflow-hidden rounded-full bg-white/10">
      <span class="block h-full bg-accent" :style="{ width: pct + '%' }" />
    </span>
  </div>
</template>
