<script setup lang="ts">
// Tempo of a song, plus the speed change it will get when it is crossfaded in
// (shift = playback ratio, 0.96 -> "−4%").
import { computed } from 'vue'

const props = defineProps<{ bpm: number; shift?: number | null }>()

const shiftText = computed(() => {
  if (!props.shift) return ''
  const pct = (props.shift - 1) * 100
  const n = Math.abs(pct).toLocaleString('en-US', { maximumFractionDigits: Math.abs(pct) < 1 ? 1 : 0 })
  return `${pct < 0 ? '−' : '+'}${n}%`
})
const label = computed(() =>
  shiftText.value
    ? `${Math.round(props.bpm)} BPM, tempo adjusted ${shiftText.value} during the crossfade`
    : `${Math.round(props.bpm)} BPM`,
)
</script>

<template>
  <span class="inline-flex shrink-0 items-center gap-1.5 tabular-nums" :title="label">
    <span aria-hidden="true">{{ Math.round(bpm) }} BPM</span>
    <span v-if="shiftText" aria-hidden="true" class="fill-glass rounded-full px-1.5 text-[11px] font-medium leading-[18px] text-fg">
      {{ shiftText }}
    </span>
    <span class="sr-only">{{ label }}</span>
  </span>
</template>
