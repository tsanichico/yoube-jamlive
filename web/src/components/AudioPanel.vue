<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Commands } from '../api/protocol'
import { useMedia } from '../composables/media'
import { useRoom } from '../stores/room'
import { fmtFreq, throttle } from '../util'
import DjSlider from './DjSlider.vue'
import EqSlider from './EqSlider.vue'
import Icon from './Icon.vue'
import Toggle from './Toggle.vue'
import VolumeControl from './VolumeControl.vue'

const room = useRoom()
// desktop keeps the host volume in the player bar, always in reach
const isLg = useMedia('(min-width: 1024px)')
const eq = computed(() => room.state?.eq)
const canEq = computed(() => room.can('eq') && !!eq.value?.available)

// --- crossfade: same local-while-dragging pattern as volume ---
const CROSSFADE_MAX = 17
const xfDrag = ref<number | null>(null)
let xfRelease: number | undefined
const xfShown = computed(() => xfDrag.value ?? room.state?.crossfade ?? 0)
const sendXf = throttle((seconds: number) => room.send('crossfade.set', { seconds }), 150)
function onXf(e: Event) {
  const v = Number((e.target as HTMLInputElement).value)
  xfDrag.value = v
  sendXf(v)
  window.clearTimeout(xfRelease)
  xfRelease = window.setTimeout(() => (xfDrag.value = null), 1200)
}

// --- EQ bands ---
const bands = ref<number[]>([])
let bandsHeldUntil = 0
watch(
  () => eq.value?.bands,
  (b) => {
    if (b && Date.now() > bandsHeldUntil) bands.value = [...b]
  },
  { immediate: true },
)
const sendBands = throttle((b: number[]) => room.send('eq.bands', { bands: b }), 150)
function onBand(i: number, v: number) {
  const next = [...bands.value]
  next[i] = v
  bands.value = next
  bandsHeldUntil = Date.now() + 1500
  sendBands(next)
}
function resetBands() {
  const flat = bands.value.map(() => 0)
  bands.value = flat
  bandsHeldUntil = Date.now() + 1500
  room.send('eq.bands', { bands: flat })
}
// --- DJ EQ: sliders held locally while touched, server state otherwise ---
type DJSetting = Commands['dj.set']
const dj = computed(() => room.state?.dj)
const canDj = computed(() => room.can('eq') && !!dj.value?.available)
const djLocal = ref<DJSetting | null>(null)
let djRelease: number | undefined
const djShown = computed<DJSetting>(() => {
  const d = dj.value
  return (
    djLocal.value ?? {
      low: d?.low ?? 0,
      mid: d?.mid ?? 0,
      high: d?.high ?? 0,
      killLow: !!d?.killLow,
      killMid: !!d?.killMid,
      killHigh: !!d?.killHigh,
    }
  )
})
// the split points of the isolator (server: djeq.go, acrossover 250 / 2500 Hz)
const djBands = [
  { key: 'low', kill: 'killLow', label: 'Low', hint: 'Bass · di bawah 250 Hz' },
  { key: 'mid', kill: 'killMid', label: 'Mid', hint: 'Vokal · 250 Hz–2,5 kHz' },
  { key: 'high', kill: 'killHigh', label: 'High', hint: 'Treble · di atas 2,5 kHz' },
] as const
const djFlat = computed(() => {
  const d = djShown.value
  return !d.low && !d.mid && !d.high && !d.killLow && !d.killMid && !d.killHigh
})
// one throttle for sliders and kills: a trailing send always carries the latest
const sendDj = throttle((d: DJSetting) => room.send('dj.set', d), 100)
function onDj(patch: Partial<DJSetting>) {
  const next = { ...djShown.value, ...patch }
  djLocal.value = next
  sendDj(next)
  window.clearTimeout(djRelease)
  djRelease = window.setTimeout(() => (djLocal.value = null), 1200)
}
function resetDj() {
  onDj({ low: 0, mid: 0, high: 0, killLow: false, killMid: false, killHigh: false })
}

const fmtGain = (g: number) => (g > 0 ? '+' : '') + g.toFixed(Math.abs(g) < 10 ? 1 : 0)
</script>

<template>
  <!-- room audio only; what belongs to this device lives in Setelan.
       Wide screens: crossfade and DJ EQ side by side. -->
  <div
    class="divide-y divide-line"
    :class="dj?.available ? 'xl:grid xl:grid-cols-2 xl:items-start xl:gap-x-10 xl:divide-y-0' : 'lg:mx-auto lg:max-w-2xl'"
  >
    <!-- Volume (phones) -->
    <section v-if="!isLg && !room.state?.headless" class="space-y-2 pb-5">
      <div class="flex items-center justify-between px-1">
        <h2 class="text-[17px] font-semibold">Host volume</h2>
        <span v-if="room.state?.locks.volume" class="flex items-center gap-1 text-xs text-muted">
          <Icon name="lock" :size="12" /> locked by the host
        </span>
      </div>
      <p v-if="room.state?.volume && !room.state.volume.available" class="px-1 text-sm text-muted">
        Volume control (wpctl) is not available on the host.
      </p>
      <VolumeControl />
    </section>

    <!-- Crossfade -->
    <section class="space-y-2 py-5 lg:pt-0 xl:pb-0">
      <div class="flex items-center justify-between px-1">
        <h2 class="text-[17px] font-semibold">Crossfade</h2>
        <span class="text-[15px] tabular-nums" :class="xfShown ? 'text-fg' : 'text-muted'">
          {{ xfShown ? `${xfShown} s` : 'Off' }}
        </span>
      </div>
      <input
        type="range"
        min="0"
        :max="CROSSFADE_MAX"
        step="1"
        :value="xfShown"
        :disabled="!room.can('volume')"
        class="slider w-full"
        :style="{ '--pct': (xfShown / CROSSFADE_MAX) * 100 + '%' }"
        aria-label="Crossfade duration"
        :aria-valuetext="xfShown ? `${xfShown} seconds` : 'Off'"
        @input="onXf"
      />
      <p class="px-1 text-[13px] leading-relaxed text-muted">
        The next song starts coming in before the current one ends. A manual skip uses a short fade (3 seconds max).
        <span v-if="room.state?.locks.volume" class="inline-flex items-center gap-0.5">
          <Icon name="lock" :size="12" /> Locked by the host.
        </span>
      </p>

      <label class="flex items-center justify-between gap-4 px-1 pt-3">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">BPM sync</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            {{
              room.state?.crossfade
                ? 'During the crossfade the next song is matched to the current song\'s tempo, then slowly returns to normal. A big tempo gap is easier to hear.'
                : 'Turn on crossfade first so the tempo can be matched.'
            }}
          </span>
        </span>
        <Toggle
          :model-value="!!room.state?.bpmSync"
          :disabled="!room.can('volume') || !room.state?.crossfade"
          label="BPM sync"
          @update:model-value="(on) => room.send('bpmSync.set', { on })"
        />
      </label>
    </section>

    <!-- DJ EQ: ffmpeg filters on the mpv decks, music only -->
    <section v-if="dj?.available" class="space-y-4 py-5 xl:py-0">
      <div class="flex items-center justify-between gap-2 px-1 xl:-mt-1">
        <h2 class="text-[17px] font-semibold">DJ EQ</h2>
        <div class="flex items-center gap-3">
          <span v-if="room.state?.locks.eq" class="flex items-center gap-1 text-xs text-muted">
            <Icon name="lock" :size="12" /> locked
          </span>
          <button
            class="press h-8 rounded-full px-3 text-xs font-medium text-muted hover:bg-white/10 hover:text-fg disabled:opacity-40"
            :disabled="!canDj || djFlat"
            @click="resetDj"
          >
            Reset
          </button>
        </div>
      </div>
      <div class="space-y-4">
        <DjSlider
          v-for="b in djBands"
          :key="b.key"
          :value="djShown[b.key]"
          :min="dj.min"
          :max="dj.max"
          :killed="djShown[b.kill]"
          :disabled="!canDj"
          :label="b.label"
          :hint="b.hint"
          @input="(v) => onDj({ [b.key]: v })"
          @kill="(on) => onDj({ [b.kill]: on })"
        />
      </div>
      <p class="px-1 text-[13px] leading-relaxed text-muted">
        Hanya musik, langsung terdengar tanpa jeda dan tetap untuk lagu berikutnya. Geser ke kiri untuk memotong, ke
        kanan untuk menambah, ketuk dua kali untuk kembali ke 0. Kill mematikan satu band.
      </p>
    </section>

    <!-- EQ -->
    <section class="space-y-4 pt-5" style="display: none">
      <div class="flex items-center justify-between gap-2 px-1">
        <h2 class="text-[17px] font-semibold">{{ dj?.available ? 'Equalizer master' : 'Equalizer' }}</h2>
        <div class="flex items-center gap-3">
          <span v-if="room.state?.locks.eq" class="flex items-center gap-1 text-xs text-muted">
            <Icon name="lock" :size="12" /> locked
          </span>
          <label v-if="eq?.available" class="flex items-center gap-2 text-[15px]">
            <span class="text-muted">Bypass</span>
            <Toggle
              :model-value="!!eq?.bypass"
              :disabled="!canEq"
              label="Bypass equalizer"
              @update:model-value="(on) => room.send('eq.bypass', { on })"
            />
          </label>
        </div>
      </div>

      <p v-if="eq && !eq.available" class="fill-glass rounded-[18px] p-3 text-sm text-muted">
        EasyEffects was not found on the host, so EQ is unavailable.
      </p>

      <template v-else-if="eq">
        <div class="no-scrollbar -mx-1 flex gap-2 overflow-x-auto px-1 pb-1 lg:flex-wrap">
          <button
            v-for="p in eq.presets"
            :key="p"
            class="press h-9 shrink-0 rounded-full px-3.5 text-sm font-medium disabled:opacity-40"
            :class="
              p === eq.preset
                ? 'bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]'
                : 'fill-glass text-muted hover:text-fg'
            "
            :aria-pressed="p === eq.preset"
            :disabled="!canEq"
            @click="room.send('eq.preset', { name: p })"
          >
            {{ p }}
          </button>
        </div>

        <div class="transition-opacity" :class="{ 'opacity-45': eq.bypass }">
          <div class="mb-2 flex items-center justify-between px-1 text-xs text-muted">
            <span class="tabular-nums">±{{ eq.maxGain }} dB</span>
            <button
              class="press h-8 rounded-full px-3 font-medium hover:bg-white/10 hover:text-fg disabled:opacity-40"
              :disabled="!canEq"
              @click="resetBands"
            >
              Reset
            </button>
          </div>
          <div class="grid grid-cols-10">
            <div v-for="(f, i) in eq.freqs" :key="f" class="flex flex-col items-center gap-1.5">
              <span class="text-[10px] font-medium tabular-nums text-muted">{{ fmtGain(bands[i] ?? 0) }}</span>
              <EqSlider
                :value="bands[i] ?? 0"
                :min="-eq.maxGain"
                :max="eq.maxGain"
                :step="0.5"
                :disabled="!canEq"
                :label="`${fmtFreq(f)} Hz`"
                @input="(v) => onBand(i, v)"
              />
              <span class="text-[10px] font-medium text-faint">{{ fmtFreq(f) }}</span>
            </div>
          </div>
        </div>
        <p class="px-1 text-[13px] leading-relaxed text-muted">
          <template v-if="dj?.available">Applies to all sound on the host, not just the music.</template>
          Moving a slider saves the "Yoube Jam Custom" preset in EasyEffects. Picking another preset loads its
          values into the sliders if it uses a 10-band EQ.
        </p>
      </template>
    </section>
  </div>
</template>
