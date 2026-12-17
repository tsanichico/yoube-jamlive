<script setup lang="ts">
// A channel name that opens the channel's videos in the search tab. Plain
// text when there is nothing to open (see channelTarget).
import { computed } from 'vue'
import { channelTarget, requestChannel } from '../composables/channel'

const props = defineProps<{ name: string; id?: string }>()
const target = computed(() => channelTarget(props.name, props.id))
const label = computed(() =>
  target.value?.kind === 'search' ? `Search songs by ${target.value.q}` : `Open channel ${props.name}`,
)
</script>

<template>
  <!-- the ::after grows the tap area to 44px without moving the line -->
  <button
    v-if="target"
    type="button"
    class="relative inline-flex min-w-0 max-w-full rounded-[4px] text-left font-medium underline-offset-2 transition-colors after:absolute after:-inset-x-1 after:-inset-y-3 hover:text-fg [@media(hover:hover)]:hover:underline"
    :aria-label="label"
    :title="label"
    @click="requestChannel(target)"
  >
    <span class="truncate">{{ name }}</span>
  </button>
  <span v-else class="min-w-0 max-w-full truncate">{{ name }}</span>
</template>
