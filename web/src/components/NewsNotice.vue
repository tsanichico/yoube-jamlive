<script setup lang="ts">
// Once-per-release notice in the toast area. It leaves on its own after a
// while so it never sits over the page for long; that does not count as seen,
// so it returns on the next load and the "Yang baru" row keeps its badge.
import { onBeforeUnmount, onMounted } from 'vue'
import { hideNotice, markSeen, unseenCount } from '../composables/news'
import Icon from './Icon.vue'

const emit = defineEmits<{ open: [] }>()

const STAY_MS = 10_000
let timer: number | undefined
function hold() {
  window.clearTimeout(timer)
}
function arm() {
  hold()
  timer = window.setTimeout(hideNotice, STAY_MS)
}
onMounted(arm)
onBeforeUnmount(hold)
</script>

<template>
  <div
    class="glass-thick pointer-events-auto flex w-full max-w-sm items-center gap-1 rounded-[22px] py-1.5 pl-4 pr-1.5"
    @pointerenter="hold"
    @pointerleave="arm"
    @focusin="hold"
    @focusout="arm"
  >
    <Icon name="gift" :size="18" class="mr-1.5 text-muted" />
    <p class="min-w-0 flex-1">
      <span class="block text-sm font-medium">What's new</span>
      <span class="block text-[12px] tabular-nums text-muted">{{ unseenCount }} new</span>
    </p>
    <button
      type="button"
      class="press fill-glass h-11 shrink-0 rounded-full px-4 text-[13px] font-medium hover:bg-white/[0.12]"
      aria-label="See what's new"
      @click="emit('open')"
    >
      View
    </button>
    <button
      type="button"
      class="press flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
      aria-label="Dismiss the update notice"
      @click="markSeen"
    >
      <Icon name="x" :size="18" />
    </button>
  </div>
</template>
