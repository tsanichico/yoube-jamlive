<script setup lang="ts">
// DJ mixer EQ band as a horizontal slider: 0 dB sits in the middle, cuts go
// left, boosts right (each half scaled to its own range, like a mixer fader).
// Tap or drag anywhere on the bar, double-tap to centre. A Kill button beside
// it silences the band. On a touch screen a vertical swipe still scrolls the
// page: the slider only takes over once the finger moves sideways.
import { computed, ref } from 'vue'

const props = defineProps<{
  value: number
  min: number // negative
  max: number // positive
  killed: boolean
  disabled?: boolean
  label: string
  hint: string
}>()
const emit = defineEmits<{ input: [v: number]; kill: [on: boolean] }>()

const STEP = 0.5
const DETENT = 0.025 // |t| that snaps to 0 dB while dragging (a few px either side of the middle)
const SIDEWAYS = 6 // px a touch must travel sideways before it is a drag, not a tap or a scroll

// t in -1..1, 0 = 0 dB; the bar is t mapped to 0..1
const toT = (v: number) => (v <= 0 ? -v / props.min : v / props.max)
const fromT = (t: number) => (t <= 0 ? -t * props.min : t * props.max)
function clamp(v: number) {
  const s = Math.round(v / STEP) * STEP
  return Math.min(props.max, Math.max(props.min, s)) || 0 // no -0
}
const pos = computed(() => (toT(props.value) + 1) / 2)
const fillStyle = computed(() => ({
  left: Math.min(pos.value, 0.5) * 100 + '%',
  width: Math.abs(pos.value - 0.5) * 100 + '%',
}))

// --- pointer ---
const root = ref<HTMLElement>()
const track = ref<HTMLElement>()
const dragging = ref(false)
let grab = 0 // px between the pointer and the thumb centre, when the thumb itself was grabbed
let pending: { x: number } | null = null // touch down, not yet a tap, drag or scroll
let moved = false
let lastTap = 0 // double tap = back to 0 dB (dblclick is unreliable on touch)
let lastTapX = 0

function moveTo(x: number) {
  const r = track.value!.getBoundingClientRect()
  let t = Math.max(0, Math.min(1, (x - r.left) / r.width)) * 2 - 1
  if (Math.abs(t) < DETENT) t = 0
  set(fromT(t))
}
function down(e: PointerEvent) {
  if (props.disabled || e.button !== 0) return
  if (Date.now() - lastTap < 320 && Math.abs(e.clientX - lastTapX) < 24) {
    lastTap = 0
    set(0)
    return
  }
  root.value!.setPointerCapture(e.pointerId)
  moved = false
  if ((e.target as HTMLElement).closest('.djs-thumb')) {
    const r = track.value!.getBoundingClientRect()
    grab = e.clientX - (r.left + pos.value * r.width)
    dragging.value = true
  } else if (e.pointerType === 'mouse') {
    grab = 0
    dragging.value = true
    moveTo(e.clientX)
  } else {
    pending = { x: e.clientX } // wait: it may be a scroll
  }
}
function move(e: PointerEvent) {
  if (pending) {
    if (Math.abs(e.clientX - pending.x) < SIDEWAYS) return
    pending = null
    grab = 0
    dragging.value = true
  }
  if (!dragging.value) return
  moved = true
  moveTo(e.clientX - grab)
}
function up(e: PointerEvent) {
  if (pending) {
    moveTo(pending.x) // a tap on the bar jumps there
    moved = false
  }
  if (!moved && (pending || dragging.value)) {
    lastTap = Date.now()
    lastTapX = e.clientX
  }
  pending = null
  dragging.value = false
}
function cancel() {
  pending = null // the browser took the gesture to scroll
  dragging.value = false
}
function set(v: number) {
  const c = clamp(v)
  if (c !== props.value) emit('input', c)
}
function key(e: KeyboardEvent) {
  if (props.disabled) return
  const big = STEP * 6
  const map: Record<string, number> = {
    ArrowUp: STEP,
    ArrowRight: STEP,
    ArrowDown: -STEP,
    ArrowLeft: -STEP,
    PageUp: big,
    PageDown: -big,
  }
  let v: number | null = null
  if (e.key in map) v = props.value + map[e.key] * (e.shiftKey ? 4 : 1)
  else if (e.key === 'Home') v = props.min
  else if (e.key === 'End') v = props.max
  else if (e.key === '0') v = 0
  if (v === null) return
  e.preventDefault()
  set(v)
}

// real minus sign
const fmt = (v: number) =>
  v === 0 ? '0' : (v > 0 ? '+' : '−') + Math.abs(v).toLocaleString('en-US', { maximumFractionDigits: 1 })
const valueText = computed(() => (props.killed ? `kill, ${fmt(props.value)} dB` : `${fmt(props.value)} dB`))
</script>

<template>
  <div :class="{ 'opacity-45': disabled }">
    <div class="flex items-baseline justify-between gap-3 px-1">
      <span class="min-w-0 truncate">
        <span class="text-[15px] font-semibold">{{ label }}</span>
        <span class="ml-2 text-[13px] text-muted">{{ hint }}</span>
      </span>
      <span
        class="shrink-0 text-[15px] font-medium tabular-nums transition-colors"
        :class="killed ? 'text-accent' : dragging || value ? 'text-fg' : 'text-muted'"
        aria-hidden="true"
      >
        {{ killed ? 'Kill' : `${fmt(value)} dB` }}
      </span>
    </div>

    <div class="djs-wrap mt-0.5 flex items-start gap-3">
      <div class="min-w-0 flex-1">
        <div
          ref="root"
          role="slider"
          aria-orientation="horizontal"
          :tabindex="disabled ? -1 : 0"
          :aria-label="`${label}, ${hint}`"
          :aria-valuemin="min"
          :aria-valuemax="max"
          :aria-valuenow="value"
          :aria-valuetext="valueText"
          :aria-disabled="disabled || undefined"
          class="djs"
          :class="{ 'djs-killed': killed, 'djs-drag': dragging, 'djs-idle': !dragging }"
          @pointerdown="down"
          @pointermove="move"
          @pointerup="up"
          @pointercancel="cancel"
          @keydown="key"
        >
          <div ref="track" class="djs-track">
            <div class="djs-rail" />
            <div class="djs-zero" />
            <div class="djs-fill" :style="fillStyle" />
            <div class="djs-thumb" :style="{ left: pos * 100 + '%' }" />
          </div>
        </div>
        <!-- 0 dB is the middle of the bar, not the middle of the range -->
        <div class="djs-scale" aria-hidden="true">
          <span style="left: 0%">{{ fmt(min) }}</span>
          <span style="left: 50%">0</span>
          <span style="left: 100%">{{ fmt(max) }}</span>
        </div>
      </div>

      <button
        type="button"
        class="press h-11 min-w-[68px] shrink-0 rounded-full px-4 text-[13px] font-semibold disabled:cursor-not-allowed"
        :class="
          killed
            ? 'bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]'
            : 'fill-glass text-muted hover:text-fg'
        "
        :aria-pressed="killed"
        :aria-label="`Kill ${label}`"
        :disabled="disabled"
        @click="emit('kill', !killed)"
      >
        Kill
      </button>
    </div>
  </div>
</template>
