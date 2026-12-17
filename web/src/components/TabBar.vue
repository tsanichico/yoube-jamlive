<script setup lang="ts">
// The app's tabs, with a sliding glass "drop" under the selected one.
// variant="dock": floating bottom capsule (phones).
// variant="rail": vertical list inside the desktop navigation rail.
import { computed } from 'vue'
import Icon from './Icon.vue'

export interface TabDef {
  id: string
  label: string
  icon: string
  badge?: number
  /** rail only: a hairline above this tab, setting it apart from the ones before */
  divider?: boolean
}

const props = defineProps<{ tabs: TabDef[]; modelValue: string; variant: 'dock' | 'rail' }>()
const emit = defineEmits<{ 'update:modelValue': [id: string] }>()

const index = computed(() => Math.max(0, props.tabs.findIndex((t) => t.id === props.modelValue)))
const rail = computed(() => props.variant === 'rail')

// rail geometry in px: fixed, so the drop needs no measuring
const RAIL_TAB = 56
const RAIL_DIVIDER = 13
const railY = computed(() => {
  const before = props.tabs.slice(0, index.value + 1).filter((t) => t.divider).length
  return index.value * RAIL_TAB + before * RAIL_DIVIDER
})

function onKey(e: KeyboardEvent) {
  const [fwd, back] = rail.value ? ['ArrowDown', 'ArrowUp'] : ['ArrowRight', 'ArrowLeft']
  const dir = e.key === fwd ? 1 : e.key === back ? -1 : 0
  if (!dir) return
  e.preventDefault()
  const n = props.tabs.length
  const next = props.tabs[(index.value + dir + n) % n]
  emit('update:modelValue', next.id)
  ;(e.currentTarget as HTMLElement).querySelector<HTMLElement>(`[data-tab="${next.id}"]`)?.focus()
}
</script>

<template>
  <div
    role="tablist"
    :aria-orientation="rail ? 'vertical' : undefined"
    class="relative flex"
    :class="rail ? 'w-full flex-col' : 'glass-dock h-16 rounded-full p-1.5'"
    @keydown="onKey"
  >
    <!-- the drop -->
    <span
      class="tab-drop pointer-events-none absolute bg-white/[0.14] shadow-[inset_0_1px_0_rgb(255_255_255/0.22),inset_0_0_0_0.5px_rgb(255_255_255/0.12),0_4px_12px_-4px_rgb(0_0_0/0.4)] transition-transform duration-500 ease-drop"
      :class="rail ? 'inset-x-0 top-0 rounded-[18px]' : 'inset-y-1.5 left-1.5 rounded-full'"
      :style="
        rail
          ? { height: `${RAIL_TAB}px`, transform: `translateY(${railY}px)` }
          : { width: `calc((100% - 0.75rem) / ${tabs.length})`, transform: `translateX(${index * 100}%)` }
      "
    />
    <template v-for="t in tabs" :key="t.id">
      <span v-if="rail && t.divider" class="mx-3 my-1.5 h-px shrink-0 bg-line" aria-hidden="true" />
      <button
        :data-tab="t.id"
        role="tab"
        type="button"
        :aria-selected="t.id === modelValue"
        :tabindex="t.id === modelValue ? 0 : -1"
        class="press relative z-[1] flex flex-col items-center justify-center gap-0.5 text-[11px] font-medium"
        :class="[
          rail ? 'h-14 shrink-0 rounded-[18px]' : 'flex-1 rounded-full',
          t.id === modelValue ? 'text-fg' : 'text-muted hover:text-fg',
        ]"
        @click="emit('update:modelValue', t.id)"
      >
        <span class="relative" :class="t.id === modelValue ? 'text-accent' : ''">
          <Icon :name="t.icon" :size="22" />
          <span
            v-if="t.badge"
            class="absolute -right-2.5 -top-1.5 min-w-4 rounded-full bg-white px-1 text-center text-[10px] font-semibold leading-4 text-[#16141c] tabular-nums"
          >
            {{ t.badge > 99 ? '99+' : t.badge }}
          </span>
        </span>
        {{ t.label }}
      </button>
    </template>
  </div>
</template>
