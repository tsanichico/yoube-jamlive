<script setup lang="ts">
import QRCode from 'qrcode'
import { computed, onMounted, ref, watch } from 'vue'
import type { LockKey, Member } from '../api/protocol'
import { apiUrl, backend } from '../api/base'
import { previewSound, scareURL } from '../composables/jumpscare'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'
import Toggle from './Toggle.vue'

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
    room.toast('Disalin', 'success')
  } catch {
    room.toast(text, 'info')
  }
}

const locks: { key: LockKey; label: string; hint: string }[] = [
  { key: 'playback', label: 'Playback', hint: 'play, pause, seek, skip' },
  { key: 'queue', label: 'Antrian', hint: 'tambah, hapus, ubah urutan' },
  { key: 'volume', label: 'Volume', hint: 'volume host & mute' },
  { key: 'eq', label: 'Equalizer', hint: 'preset & slider EQ' },
  { key: 'sound', label: 'Soundboard', hint: 'efek suara di speaker host' },
  { key: 'chat', label: 'Chat', hint: 'kirim pesan' },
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
  if (!(await previewSound(sound.value))) room.toast('Suara tidak bisa diputar', 'error')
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
  if (room.connected) room.toast(`Jumpscare dikirim ke ${label}`, 'info')
}

/** What the host sees under a name. */
function looking(m: Member): { text: string; dot: string } {
  const f = room.focus[m.id]
  if (f === undefined) return { text: 'Belum diketahui', dot: 'bg-white/20' }
  return f ? { text: 'Fokus di web', dot: 'bg-emerald-400' } : { text: 'Tidak fokus', dot: 'bg-amber-400' }
}

function reloadAll() {
  if (!confirm(`Muat ulang web ${guests.value.length} tamu?`)) return
  room.send('reload.all')
  if (room.connected) room.toast('Web tamu dimuat ulang', 'info')
}

function kick(id: string, name: string) {
  if (confirm(`Keluarkan ${name}?`)) room.send('kick', { memberId: id })
}
</script>

<template>
  <!-- wide screens: joining and who is here on the left, the host's tools on the right -->
  <div :class="room.isHost ? 'xl:grid xl:grid-cols-2 xl:items-start xl:gap-x-10' : 'lg:mx-auto lg:max-w-2xl'">
    <div class="divide-y divide-line">
    <section class="space-y-3 pb-5">
      <h2 class="px-1 text-[17px] font-semibold">Ikut gabung</h2>
      <div class="flex items-center gap-4">
        <img
          v-if="qr"
          :src="qr"
          alt="QR code untuk bergabung"
          class="h-28 w-28 shrink-0 rounded-[18px] bg-white p-1.5 shadow-[0_10px_30px_-12px_rgb(0_0_0/0.6)]"
        />
        <div class="min-w-0 flex-1 space-y-2">
          <p class="text-sm text-muted">Scan dari HP yang terhubung ke WiFi yang sama.</p>
          <select
            v-if="urls.length > 1"
            v-model.number="selected"
            aria-label="Alamat jaringan"
            class="fill-glass h-9 w-full rounded-full px-3 text-sm outline-none"
          >
            <option v-for="(u, i) in urls" :key="u" :value="i" class="bg-[#1c1a22]">{{ u }}</option>
          </select>
          <button
            class="press flex h-9 max-w-full items-center gap-1.5 rounded-full text-sm font-medium hover:text-fg"
            :aria-label="`Salin alamat ${joinURL}`"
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
        Yang ada di sini <span class="font-normal text-muted">{{ room.state?.members.length ?? 0 }}</span>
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
              <span v-if="m.id === room.memberId" class="text-muted">(kamu)</span>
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
            aria-label="Ganti nama"
            title="Ganti nama"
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
            :aria-label="`Keluarkan ${m.name}`"
            title="Keluarkan"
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
          aria-label="Muat ulang gambar dan suara jumpscare"
          title="Muat ulang"
          @click="loadScares"
        >
          <Icon name="refresh" :size="16" />
        </button>
      </div>
      <p v-if="scareError" class="px-1 text-[13px] text-muted" role="alert">
        Daftar jumpscare gagal dimuat. Tekan muat ulang.
      </p>
      <p v-else-if="!scares.length" class="fill-glass rounded-[18px] p-3 text-[13px] text-muted">
        Belum ada gambar. Taruh file jpg, png, gif, atau webp di
        <span class="break-all font-mono text-xs text-fg">{{ scareDir }}</span
        >, lalu muat ulang.
      </p>
      <template v-else>
        <p class="px-1 text-[13px] text-muted">
          Pilih gambar dan suara, lalu tekan ikon hantu di nama orangnya. Tampil 3 detik.
        </p>
        <ul class="grid grid-cols-3 gap-2">
          <li v-for="img in scares" :key="img">
            <button
              class="press relative block aspect-square w-full overflow-hidden rounded-[12px] bg-black/40"
              :aria-label="`Pakai gambar ${img}`"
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
            aria-label="Suara jumpscare"
            class="fill-glass h-11 min-w-0 flex-1 rounded-full px-4 text-sm outline-none"
            @change="pickedSound = ($event.target as HTMLSelectElement).value"
          >
            <option value="" class="bg-[#1c1a22]">Tanpa suara</option>
            <option v-for="s in sounds" :key="s" :value="s" class="bg-[#1c1a22]">{{ s }}</option>
          </select>
          <button
            class="press fill-glass flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-40"
            aria-label="Coba dengar di perangkat ini"
            title="Coba dengar di perangkat ini"
            :disabled="!sound"
            @click="preview"
          >
            <Icon name="play" :size="16" />
          </button>
        </div>
        <p v-else class="px-1 text-[13px] text-muted">
          Belum ada suara. Taruh file mp3, m4a, wav, atau ogg di folder jumpscare, lalu muat ulang.
        </p>
        <button
          class="press h-11 w-full rounded-full bg-accent-fill px-6 text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
          :disabled="!picked || !guests.length"
          @click="jumpscare('', 'semua')"
        >
          Jumpscare semua ({{ guests.length }})
        </button>
      </template>
    </section>

    <section class="space-y-2 py-5">
      <h2 class="flex items-center gap-2 px-1 text-[17px] font-semibold">
        <Icon name="crown" :size="16" class="text-muted" /> Kontrol host
      </h2>
      <div class="flex items-center gap-3 px-1 py-1">
        <div class="min-w-0 flex-1">
          <p class="text-[15px] font-medium">Vote playback</p>
          <p class="text-[13px] text-muted">
            Putar, jeda, geser, dan ganti lagu oleh tamu perlu disetujui lebih dari separuh. Host tetap langsung.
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
          <p class="text-[15px] font-medium">Tema Natal</p>
          <p class="text-[13px] text-muted">
            Salju, lampu, dan konfeti untuk semua orang di room. Tiap orang bisa mematikan animasinya sendiri.
          </p>
        </div>
        <Toggle
          :model-value="!!room.state?.christmas"
          label="Tema Natal"
          @update:model-value="(on) => room.send('christmas.set', { on })"
        />
      </div>
      <div class="flex items-center gap-3 px-1 py-1">
        <div class="min-w-0 flex-1">
          <p class="text-[15px] font-medium">Muat ulang web tamu</p>
          <p class="text-[13px] text-muted">Paksa semua tamu refresh, misalnya setelah update.</p>
        </div>
        <button
          class="press fill-glass flex h-11 w-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 disabled:opacity-40"
          aria-label="Muat ulang web semua tamu"
          title="Muat ulang web semua tamu"
          :disabled="!guests.length"
          @click="reloadAll"
        >
          <Icon name="refresh" :size="16" />
        </button>
      </div>
      <p class="px-1 text-[13px] text-muted">Kunci fitur supaya hanya host yang bisa mengubahnya.</p>
      <ul class="divide-y divide-line">
        <li v-for="l in locks" :key="l.key" class="flex items-center gap-3 px-1 py-3">
          <div class="min-w-0 flex-1">
            <p class="text-[15px] font-medium">{{ l.label }}</p>
            <p class="text-[13px] text-muted">{{ l.hint }}</p>
          </div>
          <Toggle
            :model-value="!!room.state?.locks[l.key]"
            :label="`Kunci ${l.label}`"
            @update:model-value="(value) => room.send('lock.set', { key: l.key, value })"
          />
        </li>
      </ul>
      <div v-if="hostURL" class="fill-glass rounded-[18px] p-3 text-[13px] text-muted">
        Link host untuk device lain (jangan dibagikan):
        <button
          class="press mt-1 flex max-w-full items-center gap-1.5 font-mono text-xs text-fg hover:text-fg"
          aria-label="Salin link host"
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
          <span class="block text-[15px] font-medium">Log aktivitas</span>
          <span class="block text-[13px] text-muted">Siapa melakukan apa, lengkap dengan IP dan perangkat</span>
        </span>
        <span class="shrink-0 text-[13px] tabular-nums text-muted">{{ room.audit.length }}</span>
      </button>
    </section>
    </div>
  </div>
</template>
