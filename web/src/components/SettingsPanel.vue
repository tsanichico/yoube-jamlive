<script setup lang="ts">
// Setelan: everything here belongs to this device only (name, what it shows,
// its motion). Room-wide controls stay in Audio and Orang.
import { releases } from '../changelog'
import { backgroundAudio } from '../composables/background'
import { festiveMotion } from '../composables/festive'
import { lyricsAvailable, showLyrics } from '../composables/lyrics'
import { releaseDate, unseenCount } from '../composables/news'
import { showBars, spectrumAvailable } from '../composables/spectrum'
import { openstateSkin, twitchSkin } from '../composables/skin'
import { showViz, vizAvailable } from '../composables/viz'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'
import Toggle from './Toggle.vue'

const room = useRoom()
const emit = defineEmits<{ rename: []; news: [] }>()
const latestRelease = releases[0]
</script>

<template>
  <div class="divide-y divide-line lg:mx-auto lg:max-w-2xl">
    <section class="space-y-2 pb-5">
      <h2 class="px-1 text-[17px] font-semibold">Name</h2>
      <div class="flex items-center gap-3 px-1">
        <span class="fill-glass flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-[15px] font-semibold uppercase">
          {{ (room.name || '?').slice(0, 1) }}
        </span>
        <span class="min-w-0 flex-1">
          <span class="block truncate text-[15px] font-medium">{{ room.name || 'No name yet' }}</span>
          <span class="block text-[13px] text-muted">Shown in the queue, chat and the people list.</span>
        </span>
        <button
          class="press fill-glass h-11 shrink-0 rounded-full px-4 text-[14px] font-medium hover:bg-white/[0.12]"
          @click="emit('rename')"
        >
          Change name
        </button>
      </div>
    </section>

    <!-- per device: nothing here changes the host or anyone else -->
    <section class="space-y-4 py-5">
      <h2 class="px-1 text-[17px] font-semibold">Appearance</h2>
      <label class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Open State style</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Black and white, mono and dot-matrix type, thin lines, sharp corners. Turn off to go back to the glass look.
            Only applies to this device.
          </span>
        </span>
        <Toggle v-model="openstateSkin" label="Open State style" />
      </label>
      <label class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Twitch style</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Flat dark panels, a purple accent and a Live tag like a Twitch channel. Turn off to go back to the glass look.
            Only applies to this device.
          </span>
        </span>
        <Toggle v-model="twitchSkin" label="Twitch style" />
      </label>
      <label v-if="lyricsAvailable" class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Show lyrics</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Lyrics of the current song show up in the player. Only applies to this device.
          </span>
        </span>
        <Toggle v-model="showLyrics" label="Show lyrics" />
      </label>
      <label v-if="vizAvailable" class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Moving backdrop</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Fireflies in the backdrop glow with the sound from the host speaker. Only applies to this device.
          </span>
        </span>
        <Toggle v-model="showViz" label="Moving backdrop" />
      </label>
      <label v-if="spectrumAvailable" class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Bar visualizer</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Bars under the video that move with the song. Turn off if your phone feels slow. Only applies to this device.
          </span>
        </span>
        <Toggle v-model="showBars" label="Bar visualizer" />
      </label>
      <label class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Tetap putar di latar</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Saat "Dengar di sini" menyala, suara diambil dari file audio host supaya tetap jalan ketika app ditutup atau
            layar dikunci, dengan kontrol di lock screen. Pemutaran pertama sebuah lagu bisa butuh beberapa detik. Hanya
            berlaku di perangkat ini.
          </span>
        </span>
        <Toggle v-model="backgroundAudio" label="Tetap putar di latar" />
      </label>
      <label v-if="room.state?.christmas" class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Keep playing in the background</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            With "Listen here" on, sound comes from the host's audio file so it goes on when you close the app or lock
            the screen, with controls on the lock screen. The first play of a song can take a few seconds to load. Only
            applies to this device.
          </span>
        </span>
        <Toggle v-model="backgroundAudio" label="Keep playing in the background" />
      </label>
      <label v-if="room.state?.christmas" class="flex items-center justify-between gap-4 px-1">
        <span class="min-w-0">
          <span class="block text-[15px] font-medium">Christmas motion</span>
          <span class="block text-[13px] leading-relaxed text-muted">
            Snow, blinking lights and confetti when a song is added. Turn off if your phone feels slow. Only applies to
            this device.
          </span>
        </span>
        <Toggle v-model="festiveMotion" label="Christmas motion" />
      </label>
    </section>

    <!-- release notes, for everyone; the badge counts what this device has not seen -->
    <section v-if="latestRelease" class="pt-5">
      <button
        class="press fill-glass flex min-h-14 w-full items-center gap-3 rounded-[18px] px-4 py-2 text-left hover:bg-white/10"
        @click="emit('news')"
      >
        <Icon name="gift" :size="18" class="shrink-0 text-muted" />
        <span class="min-w-0 flex-1">
          <span class="block text-[15px] font-medium">What's new</span>
          <span class="block text-[13px] text-muted">Updated {{ releaseDate(latestRelease.date) }}</span>
        </span>
        <span
          v-if="unseenCount"
          class="min-w-5 shrink-0 rounded-full bg-white px-1.5 text-center text-[11px] font-semibold leading-5 text-[#16141c] tabular-nums"
        >
          {{ unseenCount }}<span class="sr-only"> new</span>
        </span>
      </button>
    </section>
  </div>
</template>
