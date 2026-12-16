<script setup lang="ts">
// Desktop player bar (>=1024px): what plays, the transport, the seek bar, and
// the controls of this device (host volume, listen here, lyrics, theater).
// Phones use the mini-player and the sheet instead.
import { lyricsAvailable, showLyrics } from '../composables/lyrics'
import { useMedia } from '../composables/media'
import { useTransport } from '../composables/transport'
import { useRoom } from '../stores/room'
import ChannelLink from './ChannelLink.vue'
import FestiveTrim from './FestiveTrim.vue'
import Icon from './Icon.vue'
import ListenControl from './ListenControl.vue'
import MarqueeText from './MarqueeText.vue'
import VolumeControl from './VolumeControl.vue'
import WaveformSeek from './WaveformSeek.vue'

defineProps<{ theater: boolean }>()
const emit = defineEmits<{ theater: [on: boolean] }>()

const room = useRoom()
// below 1280px the right-hand controls shrink so nothing is cut off
const isXl = useMedia('(min-width: 1280px)')
const { cur, status, canPlay, canSeek, canStart, seeking, elapsed, remaining, onInput, onChange, toggle, prev, next } =
  useTransport()
</script>

<template>
  <section aria-label="Kontrol pemutar" class="glass-dock relative flex h-[88px] items-center gap-3 rounded-[22px] px-3 xl:gap-5 xl:px-4">
    <!-- the snow cap is clipped to the corners here, so the seek tooltip may rise above the bar -->
    <div class="pointer-events-none absolute inset-0 overflow-hidden rounded-[22px]">
      <FestiveTrim cap />
    </div>

    <!-- what plays -->
    <div class="flex w-44 shrink-0 items-center gap-3 xl:w-60 min-[1440px]:w-80">
      <span class="relative h-14 w-14 shrink-0 overflow-hidden rounded-[12px] bg-white/10">
        <img v-if="cur" :src="cur.thumb" alt="" class="h-full w-full scale-[1.35] object-cover" />
        <Icon v-else name="music" :size="22" class="absolute inset-0 m-auto text-muted" />
      </span>
      <div class="min-w-0 flex-1">
        <MarqueeText :text="cur?.title ?? 'Tidak ada yang diputar'" class="text-[15px] font-medium leading-tight" />
        <p class="mt-0.5 flex min-w-0 items-center gap-1.5 text-[13px] text-muted">
          <span
            v-if="room.state?.locks.playback"
            class="fill-glass flex h-5 shrink-0 items-center gap-1 rounded-full px-1.5 text-[11px]"
            title="Kontrol playback dikunci host"
          >
            <Icon name="lock" :size="11" /><span class="max-xl:sr-only">dikunci</span>
          </span>
          <span
            v-else-if="room.state?.voteMode && !room.isHost"
            class="fill-glass flex h-5 shrink-0 items-center gap-1 rounded-full px-1.5 text-[11px]"
            title="Kontrol playback perlu disetujui lewat vote"
          >
            <Icon name="users" :size="11" /><span class="max-xl:sr-only">mode vote</span>
          </span>
          <ChannelLink v-if="cur" :name="cur.channel || 'YouTube'" :id="cur.channelId" />
          <span v-else class="truncate">Tambah lagu dari Cari</span>
        </p>
      </div>
    </div>

    <!-- transport -->
    <div class="flex shrink-0 items-center gap-1 xl:gap-2">
      <button
        class="press flex h-11 w-11 items-center justify-center rounded-full text-fg hover:bg-white/10 disabled:opacity-35"
        :disabled="!canPlay"
        aria-label="Sebelumnya"
        @click="prev"
      >
        <Icon name="prev" :size="22" />
      </button>
      <button
        class="press flex h-14 w-14 items-center justify-center rounded-full bg-accent-fill text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3),0_8px_24px_-8px_var(--play-glow)] hover:scale-105 disabled:opacity-40"
        :disabled="!canStart"
        :aria-label="status === 'playing' ? 'Jeda' : 'Putar'"
        @click="toggle"
      >
        <span
          v-if="status === 'loading'"
          class="h-5 w-5 animate-spin rounded-full border-2 border-current border-t-transparent"
        />
        <Icon v-else :name="status === 'playing' ? 'pause' : 'play'" :size="26" />
      </button>
      <button
        class="press flex h-11 w-11 items-center justify-center rounded-full text-fg hover:bg-white/10 disabled:opacity-35"
        :disabled="!canPlay || !cur"
        aria-label="Berikutnya"
        @click="next"
      >
        <Icon name="next" :size="22" />
      </button>
    </div>

    <!-- seek -->
    <div class="min-w-28 flex-1">
      <WaveformSeek compact :seeking="seeking" :disabled="!canSeek" @input="onInput" @change="onChange" />
      <div class="mt-1 flex items-center justify-between text-xs font-medium leading-4 tabular-nums text-faint">
        <span>{{ elapsed }}</span>
        <span
          v-if="room.tempo"
          class="flex items-center gap-1.5 text-muted"
          :title="room.tempo.syncing ? `Tempo asli ${Math.round(room.tempo.native)} BPM` : undefined"
        >
          {{ Math.round(room.tempo.now) }} BPM
          <span v-if="room.tempo.syncing" class="text-accent">sinkron</span>
        </span>
        <span>{{ remaining }}</span>
      </div>
    </div>

    <!-- this device and the host speaker -->
    <div class="flex shrink-0 items-center gap-1 xl:gap-2">
      <VolumeControl v-if="!room.state?.headless" :compact="!isXl" :class="isXl ? 'w-52' : ''" />
      <ListenControl :compact="!isXl" />
      <button
        v-if="lyricsAvailable"
        class="press flex h-11 w-11 items-center justify-center rounded-full"
        :class="showLyrics ? 'bg-white text-[#16141c] shadow-[0_6px_16px_-8px_rgb(0_0_0/0.6)]' : 'text-muted hover:bg-white/10 hover:text-fg'"
        :aria-pressed="showLyrics"
        :aria-label="showLyrics ? 'Sembunyikan lirik' : 'Tampilkan lirik'"
        :title="showLyrics ? 'Sembunyikan lirik' : 'Tampilkan lirik'"
        @click="showLyrics = !showLyrics"
      >
        <Icon name="lyrics" :size="20" />
      </button>
      <button
        class="press flex h-11 w-11 items-center justify-center rounded-full"
        :class="theater ? 'bg-white text-[#16141c] shadow-[0_6px_16px_-8px_rgb(0_0_0/0.6)]' : 'text-muted hover:bg-white/10 hover:text-fg'"
        :aria-pressed="theater"
        :aria-label="theater ? 'Kecilkan video' : 'Besarkan video'"
        :title="theater ? 'Kecilkan video (Esc)' : 'Besarkan video'"
        @click="emit('theater', !theater)"
      >
        <Icon :name="theater ? 'shrink' : 'expand'" :size="20" />
      </button>
    </div>
  </section>
</template>
