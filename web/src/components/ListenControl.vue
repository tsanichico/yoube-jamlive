<script setup lang="ts">
import { computed } from 'vue'
import { audioLoading, listening, localVolume } from '../composables/listen'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'

// compact: the desktop bar at narrow widths, an icon button and a short slider
defineProps<{ compact?: boolean }>()

const room = useRoom()
// every song can be listened to: when the YouTube IFrame cannot play it, the
// host sends the audio itself (VideoPane)
const show = computed(() => !!room.state?.current)
</script>

<template>
  <div v-if="show" class="flex items-center gap-2">
    <button
      class="press flex h-11 shrink-0 items-center justify-center gap-2 rounded-full text-[14px] font-semibold"
      :class="[
        compact ? 'w-11' : 'px-4',
        listening
          ? 'bg-white text-[#16141c] shadow-[0_6px_16px_-8px_rgb(0_0_0/0.6)]'
          : 'fill-glass text-fg hover:bg-white/[0.12]',
      ]"
      :aria-pressed="listening"
      :aria-label="compact ? 'Listen here' : undefined"
      :title="listening ? 'Turn off sound on this device' : 'Also play sound on this device'"
      @click="listening = !listening"
    >
      <Icon name="headphones" :size="18" />
      <template v-if="!compact">{{ listening ? (audioLoading ? 'Memuat…' : 'Mendengar di sini') : 'Dengar di sini' }}</template>
    </button>
    <input
      v-if="listening"
      v-model.number="localVolume"
      type="range"
      min="0"
      max="100"
      class="slider min-w-0"
      :class="compact ? 'w-20' : 'flex-1 lg:w-24 lg:flex-none'"
      :style="{ '--pct': localVolume + '%' }"
      aria-label="Volume on this device"
    />
  </div>
</template>
