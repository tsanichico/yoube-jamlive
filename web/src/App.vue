<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch, onBeforeUnmount, watchEffect } from 'vue'
import AmbientBackdrop from './components/AmbientBackdrop.vue'
import AppHeader from './components/AppHeader.vue'
import AudioPanel from './components/AudioPanel.vue'
import AuditDialog from './components/AuditDialog.vue'
import JumpscareOverlay from './components/JumpscareOverlay.vue'
import MembersPanel from './components/MembersPanel.vue'
import MiniPlayer from './components/MiniPlayer.vue'
import MorePanel from './components/MorePanel.vue'
import NavRail from './components/NavRail.vue'
import NewsNotice from './components/NewsNotice.vue'
import PlayerBar from './components/PlayerBar.vue'
import PlayerStage from './components/PlayerStage.vue'
import QueuePanel from './components/QueuePanel.vue'
import SearchPanel from './components/SearchPanel.vue'
import SettingsPanel from './components/SettingsPanel.vue'
import SoundboardPanel from './components/SoundboardPanel.vue'
import ChatPanel from './components/ChatPanel.vue'
import ChristmasBurst from './components/ChristmasBurst.vue'
import SantaFlight from './components/SantaFlight.vue'
import FestiveTrim from './components/FestiveTrim.vue'
import Icon from './components/Icon.vue'
import TabBar, { type TabDef } from './components/TabBar.vue'
import VoteBanner from './components/VoteBanner.vue'
import WhatsNewDialog from './components/WhatsNewDialog.vue'
import { channelRequest } from './composables/channel'
import { motionOK } from './composables/festive'
import { theater } from './composables/layout'
import { useMedia } from './composables/media'
import { noticeVisible, unseenCount } from './composables/news'
import { loadSoundInfo, soundboardAvailable } from './composables/sounds'
import { useRoom } from './stores/room'

const room = useRoom()
onMounted(() => {
  room.connect()
  loadSoundInfo()
})

// lg (>=1024): rail | page | "Sedang diputar" column, over a full-width player
// bar. Below it: one page, the mini-player and a dock, the player in a sheet.
const isLg = useMedia('(min-width: 1024px)')

type Tab = 'queue' | 'search' | 'sound' | 'audio' | 'chat' | 'people' | 'settings' | 'more'
const TAB_IDS: Tab[] = ['queue', 'search', 'sound', 'audio', 'chat', 'people', 'settings', 'more']
// phones reach these through the dock's "More"; the rail lists them itself
const MORE_TABS: Tab[] = ['audio', 'people', 'settings']
const TAB_KEY = 'yj:tab'
function savedTab(): Tab {
  try {
    const t = localStorage.getItem(TAB_KEY) as Tab | null
    return t && TAB_IDS.includes(t) ? t : 'queue'
  } catch {
    return 'queue'
  }
}
const tab = ref<Tab>(savedTab())

const queueCount = computed(() => room.state?.queue.length ?? 0)
const mainTabs = computed<TabDef[]>(() => {
  const all: TabDef[] = [
    { id: 'queue', label: 'Queue', icon: 'list', badge: queueCount.value },
    { id: 'search', label: 'Search', icon: 'search' },
    { id: 'sound', label: 'Sounds', icon: 'waveform' },
    { id: 'chat', label: 'Chat', icon: 'chat', badge: room.chatUnread.length },
  ]
  return all.filter((t) => t.id !== 'sound' || soundboardAvailable.value)
})
// a room without a host speaker has no volume, crossfade or EQ to set
const headless = computed(() => !!room.state?.headless)
const railTabs = computed<TabDef[]>(() => {
  const chat = mainTabs.value.findIndex((t) => t.id === 'chat')
  return [
    ...mainTabs.value.slice(0, chat),
    ...(headless.value ? [] : [{ id: 'audio', label: 'Audio', icon: 'sliders' } as TabDef]),
    ...mainTabs.value.slice(chat),
    { id: 'people', label: 'People', icon: 'users' },
    { id: 'settings', label: 'Settings', icon: 'settings', badge: unseenCount.value, divider: true },
  ]
})
const dockTabs = computed<TabDef[]>(() => [
  ...mainTabs.value,
  { id: 'more', label: 'More', icon: 'more', badge: unseenCount.value },
])
const activeTab = computed<Tab>({
  get: () => {
    if (tab.value === 'sound' && !soundboardAvailable.value) return 'search'
    if (tab.value === 'audio' && headless.value) return 'queue'
    // "Lainnya" is a phone page; on desktop its nearest match is Setelan
    return tab.value === 'more' && isLg.value ? 'settings' : tab.value
  },
  set: (t) => {
    tab.value = t
    try {
      localStorage.setItem(TAB_KEY, t)
    } catch {
      /* ignore */
    }
  },
})
// phones: a page behind "More" keeps that dock tab lit and gets a back pill
const subPage = computed(() => !isLg.value && MORE_TABS.includes(activeTab.value))
const dockTab = computed(() => (MORE_TABS.includes(activeTab.value) ? 'more' : activeTab.value))

// Theater (desktop only): the video takes the page's place. Picking a page,
// Esc or a tapped channel name brings the page back.
const theaterOn = computed(() => isLg.value && theater.value)
function onEsc(e: KeyboardEvent) {
  if (e.key !== 'Escape' || e.defaultPrevented) return
  // a dialog or the lyrics sync bar owns this Esc
  if (document.querySelector('[aria-modal="true"], [data-esc-owner]')) return
  theater.value = false
}
watch(
  theaterOn,
  (on, _old, onCleanup) => {
    if (!on) return
    window.addEventListener('keydown', onEsc)
    onCleanup(() => window.removeEventListener('keydown', onEsc))
  },
  { immediate: true },
)

/** Bring a page forward, out from under the sheet or the theater. */
function show(t: Tab) {
  activeTab.value = t
  sheetOpen.value = false
  theater.value = false
}
function setTab(id: string) {
  show(id as Tab)
}

// a channel name was tapped (queue, playing song): its videos open in the
// search tab, so bring that forward; SearchPanel opens the view itself
watch(channelRequest, (r) => {
  if (r) show('search')
})

const search = ref<InstanceType<typeof SearchPanel>>()
async function goSearch() {
  show('search')
  await nextTick()
  search.value?.focus()
}

// mobile player sheet
const sheetOpen = ref(false)
const mini = ref<InstanceType<typeof MiniPlayer>>()
function closeSheet() {
  sheetOpen.value = false
  mini.value?.focus()
}
const openQueue = () => show('queue')
watch(isLg, (lg) => {
  if (lg) sheetOpen.value = false
})

const auditOpen = ref(false)

// Christmas theme (host switch, whole room): swaps the colour tokens in
// style.css, marks lights still when this device opted out, and puts a hat on
// the favicon.
const christmas = computed(() => !!room.state?.christmas)
const iconLink = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
const plainIcon = iconLink?.href ?? ''
const xmasIcon =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect y='4' width='28' height='28' rx='7' fill='%23c8102e'/%3E%3Cpath d='M10.5 12v13l10-6.5z' fill='white'/%3E%3Cpath d='M15 7.5C17 2.5 24 0 28.5 4.5L26 9z' fill='%23e0233a'/%3E%3Crect x='13' y='6.5' width='15' height='4.5' rx='2.25' fill='%23f4f8ff'/%3E%3Ccircle cx='29' cy='5' r='2.6' fill='%23f4f8ff'/%3E%3C/svg%3E"
watchEffect(() => {
  const root = document.documentElement
  if (christmas.value) root.dataset.theme = 'christmas'
  else delete root.dataset.theme
  if (christmas.value && !motionOK.value) root.dataset.festive = 'still'
  else delete root.dataset.festive
  if (iconLink) iconLink.href = christmas.value ? xmasIcon : plainIcon
})

// chat counts as read only while its tab is really on screen
const pageHidden = ref(document.hidden)
const onVisibility = () => (pageHidden.value = document.hidden)
document.addEventListener('visibilitychange', onVisibility)
onBeforeUnmount(() => document.removeEventListener('visibilitychange', onVisibility))
watchEffect(() =>
  room.setChatVisible(
    activeTab.value === 'chat' && !pageHidden.value && !(sheetOpen.value && !isLg.value) && !theaterOn.value,
  ),
)
const openChat = () => show('chat')

// name dialog
const editingName = ref(!room.name)
const nameInput = ref(room.name)
const nameErr = ref('')
const nameTakenMsg = (n: string) => `The name "${n.trim()}" is taken, try another.`
function saveName() {
  if (!nameInput.value.trim()) return
  if (room.isNameTaken(nameInput.value)) {
    nameErr.value = nameTakenMsg(nameInput.value)
    return
  }
  room.setName(nameInput.value)
  editingName.value = false
}
watch(nameInput, () => (nameErr.value = ''))
// the server turned the name down (raced with someone, or taken while we were away)
watch(
  () => room.nameTaken,
  (n) => {
    if (!n) return
    nameInput.value = n
    editingName.value = true
    void nextTick(() => (nameErr.value = nameTakenMsg(n)))
  },
)
const reload = () => location.reload()

// "Yang baru": the notice card waits until the room is on screen and nothing
// more urgent (name dialog, reload offer) is showing
const newsOpen = ref(false)
const showNewsNotice = computed(
  () =>
    noticeVisible.value &&
    unseenCount.value > 0 &&
    !!room.state &&
    room.connected &&
    !room.kicked &&
    !room.updateReady &&
    !editingName.value &&
    !newsOpen.value,
)

function rename() {
  nameInput.value = room.name
  nameErr.value = ''
  editingName.value = true
}
</script>

<template>
  <AmbientBackdrop :active="isLg || !sheetOpen" />

  <!-- desktop: rail | page | "Sedang diputar", the banner row above and the player bar below.
       Phones: everything stacks; the player is a sheet and the dock is fixed. -->
  <div
    class="app-grid lg:grid lg:h-dvh lg:grid-cols-[84px_minmax(0,1fr)_300px] lg:grid-rows-[auto_minmax(0,1fr)_auto] lg:gap-x-3 lg:p-3 xl:grid-cols-[88px_minmax(0,1fr)_420px] xl:gap-x-4 xl:p-4"
  >
    <NavRail
      v-if="isLg"
      class="lg:col-start-1 lg:row-span-2 lg:row-start-1"
      :tabs="railTabs"
      :model-value="activeTab"
      @update:model-value="setTab"
      @rename="rename"
    />

    <header v-if="!isLg" class="glass sticky top-0 z-20 rounded-b-[22px] px-4 pt-[env(safe-area-inset-top)]">
      <AppHeader @rename="rename" />
      <FestiveTrim lights hang="below" />
    </header>

    <div
      v-if="!room.connected && !room.kicked"
      class="mx-4 mt-3 rounded-full bg-amber-400/15 px-4 py-2 text-center text-[13px] font-medium text-amber-300 shadow-[inset_0_0_0_0.5px_rgb(251_191_36/0.3)] lg:col-[2/-1] lg:row-start-1 lg:mx-0 lg:mb-3 lg:mt-0 xl:mb-4"
      role="status"
    >
      Disconnected from the host, trying to reconnect…
    </div>
    <!-- the host restarted with a newer build while this page stayed open -->
    <div
      v-else-if="room.updateReady && !room.kicked"
      class="fill-glass mx-4 mt-3 flex items-center gap-3 rounded-[18px] py-1.5 pl-4 pr-1.5 lg:col-[2/-1] lg:row-start-1 lg:mx-0 lg:mb-3 lg:mt-0 xl:mb-4"
      role="status"
    >
      <p class="min-w-0 flex-1 text-[13px] leading-snug">
        <span class="font-medium">A new version is available.</span>
        <span class="text-muted"> The music on the speaker keeps playing.</span>
      </p>
      <button
        type="button"
        class="press h-11 shrink-0 rounded-full bg-white/[0.12] px-4 text-[13px] font-medium hover:bg-white/[0.2]"
        @click="reload"
      >
        Reload
      </button>
    </div>

    <!-- the page: one glass panel on desktop, the screen itself on phones -->
    <Transition enter-from-class="opacity-0" enter-active-class="transition-opacity duration-300 ease-glass">
      <section
        v-show="!theaterOn"
        class="lg:glass lg:relative lg:col-start-2 lg:row-start-2 lg:flex lg:min-h-0 lg:flex-col lg:overflow-hidden lg:rounded-[28px]"
      >
        <FestiveTrim v-if="isLg" cap lights />
        <div
          role="tabpanel"
          class="px-4 pb-[calc(10.5rem+env(safe-area-inset-bottom))] pt-4 lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:px-5 lg:pb-5"
          :class="christmas ? 'lg:pt-9' : 'lg:pt-5'"
        >
          <button
            v-if="subPage"
            type="button"
            class="press -ml-1 mb-2 flex h-11 items-center gap-1 rounded-full pl-2 pr-3.5 text-sm font-medium text-muted hover:bg-white/10 hover:text-fg"
            @click="show('more')"
          >
            <Icon name="chevronLeft" :size="18" class="shrink-0" />More
          </button>
          <QueuePanel v-show="activeTab === 'queue'" @search="goSearch" />
          <SearchPanel v-show="activeTab === 'search'" ref="search" />
          <SoundboardPanel v-if="soundboardAvailable" v-show="activeTab === 'sound'" />
          <AudioPanel v-show="activeTab === 'audio'" />
          <ChatPanel v-show="activeTab === 'chat'" :active="activeTab === 'chat' && !theaterOn" />
          <MembersPanel v-show="activeTab === 'people'" @rename="rename" @audit="auditOpen = true" />
          <SettingsPanel v-show="activeTab === 'settings'" @rename="rename" @news="newsOpen = true" />
          <MorePanel v-if="!isLg" v-show="activeTab === 'more'" @open="show" />
        </div>
      </section>
    </Transition>

    <!-- the one player: the right column or the theater on desktop, a sheet on phones.
         It keeps this place in the DOM in every mode, so the video never reloads. -->
    <PlayerStage
      :sheet="!isLg"
      :open="sheetOpen"
      :theater="theaterOn"
      :class="isLg ? ['lg:row-start-2', theaterOn ? 'lg:col-[2/-1]' : 'lg:col-start-3'] : ''"
      @close="closeSheet"
      @queue="openQueue"
      @theater="(on) => (theater = on)"
    />

    <PlayerBar
      v-if="isLg"
      class="lg:col-span-full lg:row-start-3 lg:mt-3 xl:mt-4"
      :theater="theaterOn"
      @theater="(on) => (theater = on)"
    />
  </div>

  <!-- mobile dock: mini-player above the floating tab capsule -->
  <div
    v-if="!isLg"
    class="pointer-events-none fixed inset-x-0 bottom-0 z-30 isolate space-y-2 px-3 pb-[max(env(safe-area-inset-bottom),0.75rem)]"
  >
    <!-- scroll edge: content fades out before it reaches the dock -->
    <div
      class="absolute inset-x-0 -top-14 bottom-0 -z-10"
      style="background: linear-gradient(to bottom, rgb(11 10 16 / 0), rgb(11 10 16 / 0.92) 28%, #0b0a10 55%)"
    />
    <MiniPlayer ref="mini" class="pointer-events-auto" @open="sheetOpen = true" />
    <TabBar class="pointer-events-auto" variant="dock" :tabs="dockTabs" :model-value="dockTab" @update:model-value="setTab" />
  </div>

  <VoteBanner />
  <ChristmasBurst v-if="christmas" />
  <SantaFlight v-if="christmas" />

  <!-- toasts (below the vote banner on mobile while one is running) -->
  <div
    class="pointer-events-none fixed inset-x-0 z-50 flex flex-col items-center gap-2 px-4 lg:bottom-[7.5rem] lg:top-auto"
    :class="room.state?.vote ? 'top-[calc(env(safe-area-inset-top)+13rem)]' : 'top-[calc(env(safe-area-inset-top)+4.5rem)]'"
    aria-live="polite"
  >
    <TransitionGroup
      enter-from-class="-translate-y-2 scale-95 opacity-0 lg:translate-y-2"
      leave-to-class="scale-95 opacity-0"
      enter-active-class="transition duration-300 ease-drop"
      leave-active-class="transition duration-200"
    >
      <div
        v-for="t in room.toasts"
        :key="t.id"
        class="pointer-events-auto max-w-md rounded-full px-4 py-2.5 text-sm font-medium"
        :class="t.kind === 'error' ? 'bg-accent-fill text-accent-fg shadow-[0_12px_30px_-10px_rgb(0_0_0/0.6)]' : 'glass-thick text-fg'"
        :role="t.kind === 'error' ? 'alert' : undefined"
      >
        {{ t.msg }}
      </div>
    </TransitionGroup>
    <Transition
      enter-from-class="-translate-y-2 scale-95 opacity-0 lg:translate-y-2"
      leave-to-class="scale-95 opacity-0"
      enter-active-class="transition duration-300 ease-drop"
      leave-active-class="transition duration-200"
    >
      <button
        v-if="room.chatPreview"
        type="button"
        class="press glass-thick pointer-events-auto flex w-full max-w-sm items-start gap-2.5 rounded-[22px] px-4 py-2.5 text-left"
        @click="openChat"
      >
        <Icon name="chat" :size="18" class="mt-0.5 text-muted" />
        <span class="min-w-0">
          <span class="block truncate text-[12px] font-medium text-muted">{{ room.chatPreview.senderName }}</span>
          <span class="line-clamp-2 text-sm [overflow-wrap:anywhere]">{{ room.chatPreview.text }}</span>
        </span>
      </button>
    </Transition>
    <Transition
      enter-from-class="-translate-y-2 scale-95 opacity-0 lg:translate-y-2"
      leave-to-class="scale-95 opacity-0"
      enter-active-class="transition duration-300 ease-drop"
      leave-active-class="transition duration-200"
    >
      <NewsNotice v-if="showNewsNotice" @open="newsOpen = true" />
    </Transition>
  </div>

  <!-- host audit log -->
  <AuditDialog v-if="room.isHost" :open="auditOpen" @close="auditOpen = false" />
  <WhatsNewDialog :open="newsOpen" @close="newsOpen = false" />

  <JumpscareOverlay />

  <!-- name dialog -->
  <Transition
    enter-from-class="opacity-0"
    leave-to-class="opacity-0"
    enter-active-class="transition duration-300"
    leave-active-class="transition duration-200"
  >
    <div
      v-if="editingName && !room.kicked"
      class="fixed inset-0 z-50 flex items-end justify-center bg-black/45 p-3 pb-[max(env(safe-area-inset-bottom),0.75rem)] sm:items-center"
    >
      <form
        class="glass-thick w-full max-w-sm space-y-4 rounded-[28px] p-5"
        role="dialog"
        aria-modal="true"
        aria-labelledby="name-title"
        @submit.prevent="saveName"
      >
        <div>
          <h2 id="name-title" class="text-[20px] font-semibold tracking-[-0.015em]">What's your name?</h2>
          <p class="mt-0.5 text-[15px] text-muted">So the others know who added a song.</p>
        </div>
        <input
          v-model="nameInput"
          autofocus
          maxlength="32"
          placeholder="Name"
          aria-label="Name"
          :aria-invalid="nameErr ? 'true' : undefined"
          :aria-describedby="nameErr ? 'name-error' : undefined"
          class="fill-glass h-12 w-full rounded-[16px] px-4 text-[16px] outline-none placeholder:text-muted focus:shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.7)] focus-visible:outline-none"
          :class="nameErr && 'shadow-[inset_0_0_0_1.5px_var(--color-accent)] focus:shadow-[inset_0_0_0_1.5px_var(--color-accent)]'"
        />
        <p v-if="nameErr" id="name-error" role="alert" class="-mt-2 px-1 text-[13px] font-medium text-accent">
          {{ nameErr }}
        </p>
        <div class="flex justify-end gap-2">
          <button
            v-if="room.name"
            type="button"
            class="press h-11 rounded-full px-5 text-[15px] font-medium text-muted hover:bg-white/10 hover:text-fg"
            @click="editingName = false"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="press h-11 rounded-full bg-accent-fill px-6 text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
            :disabled="!nameInput.trim()"
          >
            Join
          </button>
        </div>
      </form>
    </div>
  </Transition>

  <!-- kicked -->
  <div v-if="room.kicked" class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6 text-center">
    <div class="glass-thick w-full max-w-sm space-y-4 rounded-[28px] p-6">
      <template v-if="room.kickReason === 'replaced'">
        <h2 class="text-[20px] font-semibold">Connected somewhere else</h2>
        <p class="text-[15px] text-muted">Only one connection is allowed per IP address. Another tab on this device just joined.</p>
      </template>
      <h2 v-else class="text-[20px] font-semibold">The host kicked you</h2>
      <button
        class="press h-11 rounded-full bg-accent-fill px-6 text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)]"
        @click="reload"
      >
        Join again
      </button>
    </div>
  </div>
</template>
