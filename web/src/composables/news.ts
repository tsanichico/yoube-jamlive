import { computed, ref } from 'vue'
import { releases } from '../changelog'

// "Yang baru": each device remembers the newest release it has seen, so a
// release is announced once per device (no accounts on the LAN).

const KEY = 'yoube.seen'
// the room store's name key: a device that has one has used the app before
const NAME_KEY = 'yj:name'

export const latestId = releases.reduce((max, r) => Math.max(max, r.id), 0)

function store(id: number) {
  try {
    localStorage.setItem(KEY, String(id))
  } catch {
    /* private mode */
  }
}

function readSeen(): number {
  try {
    const raw = localStorage.getItem(KEY)
    if (raw !== null) {
      const n = Number.parseInt(raw, 10)
      return Number.isFinite(n) ? n : 0
    }
    // Nothing stored yet. A returning device (it has a name) gets the news; a
    // brand new one has nothing to catch up on, so it starts as up to date.
    if (localStorage.getItem(NAME_KEY)) return 0
  } catch {
    return latestId // storage blocked: never nag on every load
  }
  store(latestId)
  return latestId
}

/** Newest release id this device has seen. */
export const seen = ref(readSeen())

/** Releases this device has not seen yet, newest first. */
export const unseen = computed(() => releases.filter((r) => r.id > seen.value))
/** How many changes those hold. */
export const unseenCount = computed(() => unseen.value.reduce((n, r) => n + r.items.length, 0))

export function markSeen() {
  seen.value = latestId
  store(latestId)
}

/** The notice card may show during this page load (it hides itself after a while). */
export const noticeVisible = ref(true)
export function hideNotice() {
  noticeVisible.value = false
}

const dateFmt = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })
/** '2026-12-07' -> '7 Desember 2026' */
export function releaseDate(date: string): string {
  const d = new Date(`${date}T00:00:00`)
  return Number.isNaN(d.getTime()) ? date : dateFmt.format(d)
}
