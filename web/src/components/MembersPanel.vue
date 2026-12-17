<script setup lang="ts">
import QRCode from 'qrcode'
import { computed, onMounted, ref, watch } from 'vue'
import type { LockKey, Member } from '../api/protocol'
import { previewSound, scareURL } from '../composables/jumpscare'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'
import Toggle from './Toggle.vue'
import { apiUrl, backend } from '../api/base'

const room = useRoom()
const emit = defineEmits<{ rename: []; audit: [] }>()

const urls = ref<string[]>([])
const hostToken = ref('')
const qr = ref('')
const selected = ref(0)

const lanPage =
  !backend && /^(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|\[?::1)|\.local$/.test(location.hostname)

async function loadInfo() {
  try {
    const r = await fetch(apiUrl('/api/info'))
    const info = (await r.json()) as { urls: string[]; hostToken?: string }
    // the server lists its LAN addresses; they only help a page opened on the LAN, on a public page the link is the page's own
    urls.value = lanPage ? (info.urls ?? []) : []
    hostToken.value = info.hostToken ?? ''
  } catch {
    /* offline */
  }
}
onMounted(loadInfo)

const joinURL = computed(() => urls.value[selected.value] ?? location.origin)
watch(
  joinURL,
  async (u) => {
    qr.value = await QRCode.toDataURL(u, { margin: 1, width: 240 })
  },
  { immediate: true },
)

const hostURL = computed(() => (hostToken.value ? `${joinURL.value}/?token=${hostToken.value}` : ''))

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    room.toast('Copied', 'success')
  } catch {
    room.toast(text, 'info')
  }
}

const locks: { key: LockKey; label: string; hint: string }[] = [
  { key: 'playback', label: 'Playback', hint: 'play, pause, seek, skip' },
  { key: 'queue', label: 'Queue', hint: 'add, remove, reorder' },
  { key: 'volume', label: 'Volume', hint: 'host volume and mute' },
  { key: 'eq', label: 'Equalizer', hint: 'EQ presets and sliders' },
  { key: 'sound', label: 'Soundboard', hint: 'sound effects on the host speaker' },
  { key: 'chat', label: 'Chat', hint: 'send messages' },
]

// --- jumpscare (host only): images and sounds come from a folder on the host ---
const scares = ref<string[]>([])
const scareDir = ref('')
const picked = ref('')
const scareError = ref(false)
const sounds = ref<string[]>([])
// null = never chosen, '' = silent
const pickedSound = ref<string | null>(null)
const sound = computed(() => pickedSound.value ?? sounds.value[0] ?? '')

async function preview() {
  if (!(await previewSound(sound.value))) room.toast('Could not play the sound', 'error')
}

async function loadScares() {
  try {
    const r = await fetch(apiUrl('/api/jumpscares'))
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    const list = (await r.json()) as { dir: string; images: string[]; sounds: string[] }
    scares.value = list.images
    scareDir.value = list.dir
    sounds.value = list.sounds
    if (pickedSound.value && !list.sounds.includes(pickedSound.value)) pickedSound.value = null
    if (!list.images.includes(picked.value)) picked.value = list.images[0] ?? ''
    scareError.value = false
  } catch {
    scareError.value = true
  }
}
watch(
  () => room.isHost,
  (host) => host && loadScares(),
  { immediate: true },
)

const guests = computed(() => (room.state?.members ?? []).filter((m) => !m.isHost))

function jumpscare(target: string, label: string) {
  room.send('jumpscare.send', { target, image: picked.value, sound: sound.value })
  if (room.connected) room.toast(`Jumpscare sent to ${label}`, 'info')
}

/** What the host sees under a name. */
function looking(m: Member): { text: string; dot: string } {
  const f = room.focus[m.id]
  if (f === undefined) return { text: 'Unknown', dot: 'bg-white/20' }
  return f ? { text: 'Focused on the page', dot: 'bg-emerald-400' } : { text: 'Not focused', dot: 'bg-amber-400' }
}

function reloadAll() {
  if (!confirm(`Reload the page for ${guests.value.length} ${guests.value.length === 1 ? 'guest' : 'guests'}?`)) return
  room.send('reload.all')
  if (room.connected) room.toast('Guest pages reloaded', 'info')
}

function kick(id: string, name: string) {
  if (confirm(`Kick ${name}?`)) room.send('kick', { memberId: id })
}
</script>

<template>
  <!-- wide screens: joining and who is here on the left, the host's tools on the right -->
  <div :class="room.isHost ? 'xl:grid xl:grid-cols-2 xl:items-start xl:gap-x-10' : 'lg:mx-auto lg:max-w-2xl'">
    <div class="divide-y divide-line">
    <section class="space-y-3 pb-5">
      <h2 class="px-1 text-[17px] font-semibold">Join</h2>
      <div class="flex items-center gap-4">
        <img
          v-if="qr"
          :src="qr"
          alt="QR code to join"
          class="h-28 w-28 shrink-0 rounded-[18px] bg-white p-1.5 shadow-[0_10px_30px_-12px_rgb(0_0_0/0.6)]"
        />
        <div class="min-w-0 flex-1 space-y-2">
          <p class="text-sm text-muted">Scan with a phone on the same WiFi.</p>
          <select
            v-if="urls.length > 1"
            v-model.number="selected"
            aria-label="Network address"
            class="fill-glass h-9 w-full rounded-full px-3 text-sm outline-none"
          >
            <option v-for="(u, i) in urls" :key="u" :value="i" class="bg-[#1c1a22]">{{ u }}</option>
          </select>
          <button
            class="press flex h-9 max-w-full items-center gap-1.5 rounded-full text-sm font-medium hover:text-fg"
            :aria-label="`Copy address ${joinURL}`"
            @click="copy(joinURL)"
          >
            <span class="truncate">{{ joinURL }}</span>
            <Icon name="copy" :size="14" class="text-muted" />
          </button>
        </div>
      </div>
    </section>

    <section class="space-y-2 py-5 xl:pb-0">
      <h2 class="px-1 text-[17px] font-semibold">
        Here now <span class="font-normal text-muted">{{ room.state?.members.length ?? 0 }}</span>
      </h2>
      <ul class="space-y-0.5">
        <li
          v-for="m in room.state?.members ?? []"
          :key="m.id"
          class="flex min-h-[52px] items-center gap-3 rounded-[18px] px-2 py-1 transition-colors hover:bg-white/[0.06]"
        >
          <span
            class="fill-glass flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-sm font-semibold uppercase"
            
          >
            {{ m.name.slice(0, 1) }}
          </span>
          <span class="min-w-0 flex-1">
            <span class="block truncate text-[15px]">
              {{ m.name }}
              <span v-if="m.id === room.memberId" class="text-muted">(you)</span>
              <span v-if="room.isHost && room.ips[m.id]" class="ml-1 font-mono text-xs tabular-nums text-muted">{{
                room.ips[m.id]
              }}</span>
            </span>
            <span v-if="room.isHost && m.id !== room.memberId" class="flex items-center gap-1.5 text-[13px] text-muted">
              <span class="h-2 w-2 shrink-0 rounded-full" :class="looking(m).dot" aria-hidden="true" />
              {{ looking(m).text }}
            </span>
          </span>
          <span v-if="m.isHost" class="flex items-center gap-1 text-xs font-medium text-muted">
            <Icon name="crown" :size="14" /> host
          </span>
          <button
            v-if="m.id === room.memberId"
            class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
            aria-label="Change name"
            title="Change name"
            @click="emit('rename')"
          >
            <Icon name="edit" :size="16" />
          </button>
          <button
            v-if="room.isHost && !m.isHost && m.id !== room.memberId"
            class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg disabled:opacity-40"
            :aria-label="`Jumpscare ${m.name}`"
            title="Jumpscare"
            :disabled="!picked"
            @click="jumpscare(m.id, m.name)"
          >
            <Icon name="ghost" :size="18" />
          </button>
          <button
            v-if="room.isHost && !m.isHost && m.id !== room.memberId"
            class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
            :aria-label="`Kick ${m.name}`"
            title="Kick"
            @click="kick(m.id, m.name)"
          >
            <Icon name="x" :size="16" />
          </button>
        </li>
      </ul>
    </section>
    </div>

    <div v-if="room.isHost" class="divide-y divide-line border-t border-line xl:border-t-0">
    <section class="space-y-3 py-5 xl:pt-0">
      <div class="flex items-center gap-2 px-1 xl:-mt-2.5">
        <h2 class="min-w-0 flex-1 text-[17px] font-semibold">Jumpscare</h2>
        <button
          class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
          aria-label="Reload jumpscare images and sounds"
          title="Reload"
          @click="loadScares"
        >
          <Icon name="refresh" :size="16" />
        </button>
      </div>
      <p v-if="scareError" class="px-1 text-[13px] text-muted" role="alert">
        Could not load the jumpscare list. Press reload.
      </p>
      <p v-else-if="!scares.length" class="fill-glass rounded-[18px] p-3 text-[13px] text-muted">
        No images yet. Put jpg, png, gif or webp files in
        <span class="break-all font-mono text-xs text-fg">{{ scareDir }}</span
        >, then reload.
      </p>
      <template v-else>
        <p class="px-1 text-[13px] text-muted">
          Pick an image and a sound, then press the ghost icon next to a name. Shown for 3 seconds.
        </p>
        <ul class="grid grid-cols-3 gap-2">
          <li v-for="img in scares" :key="img">
            <button
              class="press relative block aspect-square w-full overflow-hidden rounded-[12px] bg-black/40"
              :aria-label="`Use image ${img}`"
              :aria-pressed="picked === img"
              :title="img"
              @click="picked = img"
            >
              <img :src="scareURL(img)" alt="" loading="lazy" class="h-full w-full object-cover" />
              <span
                v-if="picked === img"
                class="absolute inset-0 flex items-end justify-end rounded-[12px] p-1.5 shadow-[inset_0_0_0_2px_var(--accent)]"
              >
                <span class="flex h-6 w-6 items-center justify-center rounded-full bg-accent-fill text-accent-fg">
                  <Icon name="check" :size="14" />
                </span>
              </span>
            </button>
          </li>
        </ul>
        <div v-if="sounds.length" class="flex items-center gap-2">
          <select
            :value="sound"
            aria-label="Jumpscare sound"
            class="fill-glass h-11 min-w-0 flex-1 rounded-full px-4 text-sm outline-none"
            @change="pickedSound = ($event.target as HTMLSelectElement).value"
          >
            <option value="" class="bg-[#1c1a22]">No sound</option>
            <option v-for="s in sounds" :key="s" :value="s" class="bg-[#1c1a22]">{{ s }}</option>
          </select>
          <button
            class="press fill-glass flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-40"
            aria-label="Preview on this device"
            title="Preview on this device"
            :disabled="!sound"
            @click="preview"
          >
            <Icon name="play" :size="16" />
          </button>
        </div>
        <p v-else class="px-1 text-[13px] text-muted">
          No sounds yet. Put mp3, m4a, wav or ogg files in the jumpscare folder, then reload.
        </p>
        <button
          class="press h-11 w-full rounded-full bg-accent-fill px-6 text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
          :disabled="!picked || !guests.length"
          @click="jumpscare('', 'everyone')"
        >
          Jumpscare everyone ({{ guests.length }})
        </button>
      </template>
    </section>

    <section class="space-y-2 py-5">
      <h2 class="flex items-center gap-2 px-1 text-[17px] font-semibold">
        <Icon name="crown" :size="16" class="text-muted" /> Host controls
      </h2>
      <div class="flex items-center gap-3 px-1 py-1">
        <div class="min-w-0 flex-1">
          <p class="text-[15px] font-medium">Vote playback</p>
          <p class="text-[13px] text-muted">
            Play, pause, seek and skip by guests need more than half the room to agree. The host acts directly.
          </p>
        </div>
        <Toggle
          :model-value="!!room.state?.voteMode"
          label="Vote playback"
          @update:model-value="(on) => room.send('voteMode.set', { on })"
        />
      </div>
      <div class="flex items-center gap-3 px-1 py-1">
        <div class="min-w-0 flex-1">
          <p class="text-[15px] font-medium">Christmas theme</p>
          <p class="text-[13px] text-muted">
            Snow, lights and confetti for everyone in the room. Anyone can switch the motion off on their own device.
          </p>
        </div>
        <Toggle
          :model-value="!!room.state?.christmas"
          label="Christmas theme"
          @update:model-value="(on) => room.send('christmas.set', { on })"
        />
      </div>
      <div class="flex items-center gap-3 px-1 py-1">
        <div class="min-w-0 flex-1">
          <p class="text-[15px] font-medium">Reload guest pages</p>
          <p class="text-[13px] text-muted">Force every guest to refresh, for example after an update.</p>
        </div>
        <button
          class="press fill-glass flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-40"
          aria-label="Reload the page for every guest"
          title="Reload the page for every guest"
          :disabled="!guests.length"
          @click="reloadAll"
        >
          <Icon name="refresh" :size="16" />
        </button>
      </div>
      <p class="px-1 text-[13px] text-muted">Lock a feature so only the host can change it.</p>
      <ul class="divide-y divide-line">
        <li v-for="l in locks" :key="l.key" class="flex items-center gap-3 px-1 py-3">
          <div class="min-w-0 flex-1">
            <p class="text-[15px] font-medium">{{ l.label }}</p>
            <p class="text-[13px] text-muted">{{ l.hint }}</p>
          </div>
          <Toggle
            :model-value="!!room.state?.locks[l.key]"
            :label="`Lock ${l.label}`"
            @update:model-value="(value) => room.send('lock.set', { key: l.key, value })"
          />
        </li>
      </ul>
      <div v-if="hostURL" class="fill-glass rounded-[18px] p-3 text-[13px] text-muted">
        Host link for another device (do not share):
        <button
          class="press mt-1 flex max-w-full items-center gap-1.5 font-mono text-xs text-fg hover:text-fg"
          aria-label="Copy host link"
          @click="copy(hostURL)"
        >
          <span class="truncate">{{ hostURL }}</span><Icon name="copy" :size="12" />
        </button>
      </div>
    </section>

    <section class="pt-5">
      <button
        class="press fill-glass flex min-h-14 w-full items-center gap-3 rounded-[18px] px-4 py-2 text-left hover:bg-white/10"
        @click="emit('audit')"
      >
        <Icon name="users" :size="18" class="shrink-0 text-muted" />
        <span class="min-w-0 flex-1">
          <span class="block text-[15px] font-medium">Activity log</span>
          <span class="block text-[13px] text-muted">Who did what, with IP and device</span>
        </span>
        <span class="shrink-0 text-[13px] tabular-nums text-muted">{{ room.audit.length }}</span>
      </button>
    </section>
    </div>
  </div>
</template>
