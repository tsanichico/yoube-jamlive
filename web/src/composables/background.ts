import { ref, watch } from 'vue'
import { isInstalled } from '../pwa'

// "Keep playing in the background": with "Listen here" on, the sound comes from
// the audio file the host serves (an <audio> element) instead of the YouTube
// IFrame. Phones pause an IFrame the moment the app is closed or the screen
// locks, but let an <audio> element go on, with lock-screen controls (Media
// Session). Per device; on by default in the installed app.
const KEY = 'yoube.bg'
function readFlag(): boolean {
  try {
    const v = localStorage.getItem(KEY)
    if (v !== null) return v === '1'
  } catch {
    /* private mode */
  }
  return isInstalled
}
export const backgroundAudio = ref(readFlag())
watch(backgroundAudio, (v) => {
  try {
    localStorage.setItem(KEY, v ? '1' : '0')
  } catch {
    /* private mode */
  }
})
