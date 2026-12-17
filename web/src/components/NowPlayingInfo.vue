<script setup lang="ts">
// What is playing: the full title, the video's facts, who added it, and the
// lock or vote badge. Shown in the phone sheet (inside NowPlaying) and in the
// desktop "Sedang diputar" column.
import { computed } from 'vue'
import { twitchSkin } from '../composables/skin'
import { useRoom } from '../stores/room'
import { fmtAgo, fmtViews } from '../util'
import BpmTag from './BpmTag.vue'
import ChannelLink from './ChannelLink.vue'
import RevealText from './RevealText.vue'
import Icon from './Icon.vue'

// compact: the narrow desktop column, where the title steps down to headline size
defineProps<{ compact?: boolean }>()

const room = useRoom()
const cur = computed(() => room.state?.current ?? null)
</script>

<template>
  <div class="flex min-w-0 items-start gap-3">
    <div class="min-w-0 flex-1">
      <h1
        class="text-balance break-words font-semibold leading-tight"
        :class="compact ? 'text-[20px] tracking-[-0.015em]' : 'text-[22px] tracking-[-0.02em] lg:text-[26px]'"
      >
        <RevealText :text="cur?.title ?? 'Nothing playing'" :every="10000" />
      </h1>
      <!-- the video's facts, then who added it on a line of its own. Each dot
           hangs in the gap left of its item, so on a narrow screen the dot of
           an item that wraps falls outside the line and is clipped -->
      <template v-if="cur">
        <p class="np-facts -ml-1 mt-1 flex min-w-0 flex-wrap items-center gap-x-4 pl-1 text-[15px] text-muted">
          <ChannelLink :name="cur.channel || 'YouTube'" :id="cur.channelId" />
          <span v-if="cur.views" class="tabular-nums">{{ fmtViews(cur.views) }}</span>
          <span v-if="cur.uploaded" class="tabular-nums">{{ fmtAgo(cur.uploaded) }}</span>
          <BpmTag v-if="cur.bpm" :bpm="cur.bpm" />
        </p>
        <p v-if="cur.addedBy" class="truncate text-[13px] text-muted">Added by {{ cur.addedBy }}</p>
        <!-- Twitch look: the room as a live channel -->
        <p v-if="twitchSkin" class="mt-2 flex items-center gap-2.5 text-[13px] font-medium">
          <span
            class="rounded-[4px] px-1.5 py-1 text-[11px] font-bold uppercase leading-none tracking-wide text-white"
            :class="room.state?.status === 'playing' ? 'bg-[#9147ff]' : 'bg-[#3a3a3d]'"
          >
            {{ room.state?.status === 'playing' ? 'Live' : 'Paused' }}
          </span>
          <span class="flex items-center gap-1.5 text-[#bf94ff]">
            <span class="h-2 w-2 rounded-full bg-[#9147ff]" aria-hidden="true" />
            {{ room.state?.members.length ?? 0 }} watching
          </span>
        </p>
      </template>
      <p v-else class="mt-1 text-[15px] text-muted" :class="compact ? '' : 'truncate'">Add songs from the Search tab.</p>
    </div>
    <!-- while the song that just came in is lined up beat to beat with the last one -->
    <Transition name="beat">
      <span
        v-if="room.state?.beatSync"
        class="fill-glass mt-1 flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs text-fg"
        title="This song's beats are lined up with the previous song"
      >
        <span class="beat-dot h-1.5 w-1.5 rounded-full bg-fg" aria-hidden="true" />
        Beat sync
      </span>
    </Transition>
    <span
      v-if="room.state?.locks.playback"
      class="fill-glass mt-1 flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-xs text-muted"
      title="Playback controls are locked by the host"
    >
      <Icon name="lock" :size="13" /> locked
    </span>
    <span
      v-else-if="room.state?.voteMode && !room.isHost"
      class="fill-glass mt-1 flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-xs text-muted"
      title="Playback controls need a vote"
    >
      <Icon name="users" :size="13" /> vote mode
    </span>
  </div>
</template>

<style scoped>
.beat-enter-active,
.beat-leave-active {
  transition:
    opacity 0.4s ease,
    transform 0.4s ease;
}
.beat-enter-from,
.beat-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
@media (prefers-reduced-motion: no-preference) {
  .beat-dot {
    animation: beat-pulse 0.5s ease-in-out infinite alternate;
  }
}
@keyframes beat-pulse {
  from {
    opacity: 0.35;
  }
  to {
    opacity: 1;
  }
}
.np-facts {
  overflow-x: clip;
}
.np-facts > * + * {
  position: relative;
}
.np-facts > * + *::before {
  content: '·';
  position: absolute;
  left: -0.5rem;
  transform: translateX(-50%);
}
</style>
