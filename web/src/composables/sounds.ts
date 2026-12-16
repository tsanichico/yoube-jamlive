import { ref } from 'vue'
import { apiUrl } from '../api/base'

export interface Sound {
  title: string
  path: string // /media/sounds/<file>.mp3 on myinstants.com
  duration?: number // seconds; absent until the host has downloaded and measured the file
}

/** 0.8 -> "0,8 dtk", 3.4 -> "0:03", 75 -> "1:15". */
export function fmtDuration(sec: number): string {
  if (sec < 1) return `${sec.toFixed(1).replace('.', ',')} dtk`
  const s = Math.round(sec)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

// The host can switch the soundboard off with -soundboard=false (or lacks
// pw-play and mpv); /api/info says so.
export const soundboardAvailable = ref(false)
let infoRequested = false
export async function loadSoundInfo() {
  if (infoRequested) return
  infoRequested = true
  try {
    const info = (await (await fetch(apiUrl('/api/info'))).json()) as { soundboard?: boolean }
    soundboardAvailable.value = info.soundboard === true
  } catch {
    infoRequested = false // offline: try again next time
  }
}

/** Trending sounds for an empty query, else search results. */
export async function fetchSounds(q: string, signal?: AbortSignal): Promise<Sound[]> {
  const url = apiUrl(q ? `/api/sounds?q=${encodeURIComponent(q)}` : '/api/sounds')
  const res = await fetch(url, { signal })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return (await res.json()) as Sound[]
}
