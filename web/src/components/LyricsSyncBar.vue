<script setup lang="ts">
// Sync mode controls, floating at the bottom of the lyrics pane: nudge the
// room's lyrics timing earlier or later, back to 0, or finish. Tapping a line
// (handled by LyricsPane) does the coarse jump; these do the fine tuning.
import { fmtOffset, OFFSET_STEP } from '../composables/lyrics'
import Icon from './Icon.vue'

// flat: the pane sits inside glass (desktop column), so the bar is a solid fill, never a second glass
defineProps<{ value: number; flat?: boolean }>()
const emit = defineEmits<{ step: [dir: 1 | -1]; reset: []; close: [] }>()

const step = String(OFFSET_STEP).replace('.', ',')
</script>

<template>
  <div
    class="absolute bottom-3 left-1/2 z-20 flex max-w-[calc(100%-1rem)] -translate-x-1/2 items-center gap-0.5 rounded-full p-1"
    :class="flat ? 'bg-[#2a2733] shadow-[inset_0_1px_0_rgb(255_255_255/0.14),inset_0_0_0_0.5px_rgb(255_255_255/0.12),0_10px_24px_-10px_rgb(0_0_0/0.6)]' : 'glass-clear'"
    role="group"
    aria-label="Lyrics sync"
  >
    <button
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-fg hover:bg-white/[0.12]"
      :aria-label="`Lyrics ${step} seconds earlier`"
      title="Lyrics earlier"
      @click="emit('step', -1)"
    >
      <Icon name="minus" :size="20" />
    </button>
    <output
      class="min-w-[4.75rem] text-center text-[13px] font-semibold tabular-nums text-fg"
      aria-live="polite"
      :title="value > 0 ? 'Lyrics shifted later' : value < 0 ? 'Lyrics shifted earlier' : 'Original timing'"
    >
      {{ fmtOffset(value) }}
    </output>
    <button
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-fg hover:bg-white/[0.12]"
      :aria-label="`Lyrics ${step} seconds later`"
      title="Lyrics later"
      @click="emit('step', 1)"
    >
      <Icon name="plus" :size="20" />
    </button>
    <button
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted hover:bg-white/[0.12] hover:text-fg disabled:opacity-40 disabled:hover:bg-transparent"
      aria-label="Reset to the original timing"
      title="Reset to the original timing"
      :disabled="value === 0"
      @click="emit('reset')"
    >
      <Icon name="refresh" :size="18" />
    </button>
    <button
      class="press ml-0.5 h-11 shrink-0 rounded-full bg-accent-fill px-4 text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]"
      @click="emit('close')"
    >
      Done
    </button>
  </div>
</template>
