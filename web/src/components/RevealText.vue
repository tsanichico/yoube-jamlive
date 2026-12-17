<script setup lang="ts">
// Title that re-types itself now and then: every letter scrambles, then settles
// left to right. Spaces never change, so line breaks stay put. Runs on a text
// change and again every `every` ms, forever. The real text is always in
// aria-label, so a screen reader never hears the noise.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { pageHidden, reducedMotion } from '../composables/festive'

const props = withDefaults(defineProps<{ text: string; every?: number }>(), { every: 20000 })

const GLYPHS = 'abcdefghijklmnopqrstuvwxyz0123456789#%&*+=?'
const shown = ref(props.text)
let raf = 0
let loop = 0

function scramble(len: number, from: number) {
  let out = props.text.slice(0, from)
  for (let i = from; i < len; i++) {
    const c = props.text[i]
    out += c === ' ' ? c : GLYPHS[Math.floor(Math.random() * GLYPHS.length)]
  }
  return out
}

function play() {
  cancelAnimationFrame(raf)
  if (reducedMotion.value || pageHidden.value || !props.text) {
    shown.value = props.text
    return
  }
  const len = props.text.length
  const dur = Math.min(1800, 500 + len * 28)
  const t0 = performance.now()
  let last = 0
  const frame = (now: number) => {
    const p = (now - t0) / dur
    if (p >= 1) {
      shown.value = props.text
      return
    }
    if (now - last > 45) {
      last = now
      shown.value = scramble(len, Math.floor(p * len))
    }
    raf = requestAnimationFrame(frame)
  }
  raf = requestAnimationFrame(frame)
}

function arm() {
  clearInterval(loop)
  loop = window.setInterval(play, props.every)
}

onMounted(() => {
  play()
  arm()
})
watch(() => props.text, () => {
  play()
  arm()
})
onBeforeUnmount(() => {
  cancelAnimationFrame(raf)
  clearInterval(loop)
})
</script>

<template>
  <span :aria-label="text">
    <span aria-hidden="true">{{ shown }}</span>
  </span>
</template>
