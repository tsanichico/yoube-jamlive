<script setup lang="ts">
// "Yang baru": the full list of releases (changelog.ts). Opening it marks
// everything as seen on this device; releases that were new at that moment
// keep their "Baru" badge until it closes.
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { releases } from '../changelog'
import { markSeen, releaseDate, seen } from '../composables/news'
import Icon from './Icon.vue'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const closeBtn = ref<HTMLButtonElement | null>(null)
let opener: HTMLElement | null = null
/** What this device had seen when the dialog opened. */
const seenBefore = ref(seen.value)

function onKey(ev: KeyboardEvent) {
  if (ev.key === 'Escape') emit('close')
}
watch(
  () => props.open,
  async (o) => {
    if (o) {
      opener = document.activeElement as HTMLElement | null
      seenBefore.value = seen.value
      markSeen()
      window.addEventListener('keydown', onKey)
      await nextTick()
      closeBtn.value?.focus({ preventScroll: true })
    } else {
      window.removeEventListener('keydown', onKey)
      // the notice card is gone by now; focusing a detached element is a no-op
      opener?.focus?.({ preventScroll: true })
    }
  },
)
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-from-class="opacity-0"
      leave-to-class="opacity-0"
      enter-active-class="transition duration-300"
      leave-active-class="transition duration-200"
    >
      <div
        v-if="open"
        class="fixed inset-0 z-50 flex items-end justify-center bg-black/50 p-3 pb-[max(env(safe-area-inset-bottom),0.75rem)] sm:items-center sm:p-6"
        @click.self="emit('close')"
      >
        <div
          class="glass-thick flex max-h-[min(36rem,calc(100dvh-1.5rem))] w-full max-w-md flex-col overflow-hidden rounded-[28px]"
          role="dialog"
          aria-modal="true"
          aria-labelledby="news-title"
        >
          <header class="flex items-start gap-3 px-5 pb-3 pt-5">
            <div class="min-w-0 flex-1">
              <h2 id="news-title" class="text-[20px] font-semibold tracking-[-0.015em]">What's new</h2>
              <p class="mt-0.5 text-[13px] text-muted">Yoube Jam release notes</p>
            </div>
            <button
              ref="closeBtn"
              type="button"
              class="press -mr-2 -mt-1 flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
              aria-label="Close"
              @click="emit('close')"
            >
              <Icon name="x" :size="20" />
            </button>
          </header>

          <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
            <p v-if="!releases.length" class="px-5 pb-6 text-[15px] text-muted">No release notes yet.</p>
            <section v-for="r in releases" :key="r.id" class="border-t border-line px-5 pb-5 pt-4">
              <h3 class="flex items-center gap-2 text-[15px] font-semibold tabular-nums">
                {{ releaseDate(r.date) }}
                <span
                  v-if="r.id > seenBefore"
                  class="rounded-full bg-white px-1.5 text-[11px] font-semibold leading-[18px] text-[#16141c]"
                >
                  New
                </span>
              </h3>
              <ul class="mt-2 space-y-2">
                <li
                  v-for="(item, i) in r.items"
                  :key="i"
                  class="relative pl-4 text-[15px] leading-normal text-muted before:absolute before:left-0 before:top-[0.6em] before:h-1 before:w-1 before:rounded-full before:bg-white/45"
                >
                  {{ item }}
                </li>
              </ul>
            </section>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
