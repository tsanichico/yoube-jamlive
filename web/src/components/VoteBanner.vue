<script setup lang="ts">
// The running playback vote (vote mode). Mounted once in App, floating above
// every tab and the mobile player sheet.
import { computed } from 'vue'
import { useRoom } from '../stores/room'
import { fmtTime } from '../util'

const room = useRoom()
const vote = computed(() => room.state?.vote ?? null)
const canVote = computed(() => room.can('playback'))

const VERBS: Record<string, string> = {
  play: 'play',
  pause: 'pause',
  next: 'skip',
  prev: 'go back from',
  seek: 'jump in',
  playNow: 'play now',
}
const headline = computed(() => {
  const v = vote.value
  if (!v) return ''
  const verb = v.action === 'seek' ? `jump to ${fmtTime(v.pos)} in` : (VERBS[v.action] ?? v.action)
  return `${v.by} wants to ${verb}`
})

/** null = this device has not voted yet. */
const mine = computed(() => {
  if (vote.value?.yes.includes(room.memberId)) return true
  if (vote.value?.no.includes(room.memberId)) return false
  return null
})

const TTL = 30 // seconds, voteTTL in vote.go
const left = computed(() => {
  const v = vote.value
  if (!v) return 0
  void room.position // re-evaluate on the store's 250ms tick
  return Math.min(TTL, Math.max(0, Math.ceil((v.expiresAt - room.serverNow()) / 1000)))
})

function cast(yes: boolean) {
  if (vote.value) room.send('vote.cast', { id: vote.value.id, yes })
}
</script>

<template>
  <Transition
    enter-from-class="-translate-y-3 opacity-0"
    leave-to-class="-translate-y-3 opacity-0"
    enter-active-class="transition duration-300 ease-drop"
    leave-active-class="transition duration-200"
  >
    <div
      v-if="vote && !room.kicked"
      class="pointer-events-none fixed inset-x-0 top-[calc(env(safe-area-inset-top)+0.75rem)] z-[45] flex justify-center px-3"
    >
      <section class="glass-thick pointer-events-auto w-full max-w-sm rounded-[22px] p-3" aria-label="Vote playback">
        <div class="px-1" role="status">
          <p class="break-words text-[13px] text-muted">{{ headline }}</p>
          <p class="line-clamp-2 break-words text-[15px] font-medium leading-snug">{{ vote.title }}</p>
        </div>
        <p class="mt-1 px-1 text-xs font-medium tabular-nums text-faint">
          {{ vote.yes.length }}/{{ vote.needed }} yes<span v-if="vote.no.length"> · {{ vote.no.length }} no</span>
          · {{ left }} s
        </p>
        <div class="mt-2 grid grid-cols-2 gap-2">
          <button
            class="press h-11 rounded-full text-[15px] font-medium disabled:opacity-40"
            :class="mine === false ? 'bg-white text-[#16141c]' : 'fill-glass text-muted hover:text-fg'"
            :aria-pressed="mine === false"
            :disabled="!canVote"
            @click="cast(false)"
          >
            No
          </button>
          <button
            class="press h-11 rounded-full bg-accent-fill text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
            :aria-pressed="mine === true"
            :disabled="!canVote"
            @click="cast(true)"
          >
            {{ mine === true ? 'Voted yes' : 'Yes' }}
          </button>
        </div>
      </section>
    </div>
  </Transition>
</template>
