<script setup lang="ts">
// Host volume (wpctl): mute + slider. Local value while dragging.
// compact: the desktop bar at narrow widths, a short slider without the percent.
import { computed, ref } from 'vue'
import { useRoom } from '../stores/room'
import { throttle } from '../util'
import Icon from './Icon.vue'

defineProps<{ compact?: boolean }>()

const room = useRoom()
const vol = computed(() => room.state?.volume)
const canVol = computed(() => room.can('volume') && !!vol.value?.available)

const drag = ref<number | null>(null)
let release: number | undefined
const shown = computed(() => drag.value ?? vol.value?.level ?? 0)
const send = throttle((level: number) => room.send('volume.set', { level }), 80)
function onInput(e: Event) {
  const v = Number((e.target as HTMLInputElement).value)
  drag.value = v
  send(v)
  window.clearTimeout(release)
  release = window.setTimeout(() => (drag.value = null), 1200)
}
</script>

<template>
  <div class="flex items-center gap-2">
    <button
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-40"
      :disabled="!canVol"
      :aria-label="vol?.muted ? 'Unmute the host' : 'Mute the host'"
      @click="room.send('volume.mute', { muted: !vol?.muted })"
    >
      <Icon :name="vol?.muted ? 'mute' : 'volume'" :class="vol?.muted ? 'text-accent' : 'text-muted'" />
    </button>
    <input
      type="range"
      min="0"
      max="100"
      :value="shown"
      :disabled="!canVol"
      class="slider min-w-0"
      :class="compact ? 'w-24' : 'flex-1'"
      :style="{ '--pct': shown + '%' }"
      aria-label="Volume host"
      :aria-valuetext="`${shown}%`"
      :title="compact ? `Volume host ${shown}%` : undefined"
      @input="onInput"
    />
    <span v-if="!compact" class="w-11 text-right text-[13px] tabular-nums text-muted">{{ shown }}%</span>
  </div>
</template>
