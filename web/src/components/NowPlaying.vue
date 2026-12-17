<script setup lang="ts">
// The phone sheet's player: what plays, the seek bar and the transport.
// On desktop the same transport lives in PlayerBar.
import { useTransport } from '../composables/transport'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'
import NowPlayingInfo from './NowPlayingInfo.vue'
import WaveformSeek from './WaveformSeek.vue'

const room = useRoom()
const { cur, status, canPlay, canSeek, canStart, seeking, elapsed, remaining, onInput, onChange, toggle, prev, next } =
  useTransport()
</script>

<template>
  <section class="space-y-4">
    <NowPlayingInfo />

    <div>
      <WaveformSeek :seeking="seeking" :disabled="!canSeek" @input="onInput" @change="onChange" />
      <div class="mt-1.5 flex items-center justify-between text-xs font-medium tabular-nums text-faint">
        <span>{{ elapsed }}</span>
        <span
          v-if="room.tempo"
          class="flex items-center gap-1.5 text-muted"
          :title="room.tempo.syncing ? `Original tempo ${Math.round(room.tempo.native)} BPM` : undefined"
        >
          {{ Math.round(room.tempo.now) }} BPM
          <span v-if="room.tempo.syncing" class="text-accent">synced</span>
        </span>
        <span>{{ remaining }}</span>
      </div>
    </div>

    <div class="flex items-center justify-center gap-6">
      <button
        class="press flex h-14 w-14 items-center justify-center rounded-full text-fg hover:bg-white/10 disabled:opacity-35"
        :disabled="!canPlay"
        aria-label="Previous"
        @click="prev"
      >
        <Icon name="prev" :size="28" />
      </button>
      <button
        class="press flex h-16 w-16 items-center justify-center rounded-full bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3),0_10px_30px_-8px_var(--play-glow)] hover:scale-105 disabled:opacity-40"
        :disabled="!canStart"
        :aria-label="status === 'playing' ? 'Pause' : 'Play'"
        @click="toggle"
      >
        <span
          v-if="status === 'loading'"
          class="h-6 w-6 animate-spin rounded-full border-2 border-current border-t-transparent"
        />
        <Icon v-else :name="status === 'playing' ? 'pause' : 'play'" :size="30" />
      </button>
      <button
        class="press flex h-14 w-14 items-center justify-center rounded-full text-fg hover:bg-white/10 disabled:opacity-35"
        :disabled="!canPlay || !cur"
        aria-label="Next"
        @click="next"
      >
        <Icon name="next" :size="28" />
      </button>
    </div>
  </section>
</template>
