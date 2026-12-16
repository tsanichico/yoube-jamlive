import { ref, watch } from 'vue'

// "Dengar di sini": shared between VideoPane (drives the IFrame audio) and
// ListenControl (the button in the player stage).
export const listening = ref(false)

// A server without a speaker (State.headless) makes this device the only place
// the room can be heard, so "Dengar di sini" starts on, unless this device turned
// it off before. Browsers only allow sound after a tap or key press: when the
// page has had none yet, listening starts with the first one.
const KEY = 'yoube.listen'
watch(listening, (on) => {
  try {
    localStorage.setItem(KEY, on ? '1' : '0')
  } catch {
    /* private mode */
  }
})
let armed = false
export function autoListen() {
  if (armed || listening.value) return
  try {
    if (localStorage.getItem(KEY) === '0') return
  } catch {
    /* private mode: listen */
  }
  armed = true
  const start = () => {
    window.removeEventListener('pointerdown', start, true)
    window.removeEventListener('keydown', start, true)
    listening.value = true
  }
  if (navigator.userActivation?.hasBeenActive) {
    start()
    return
  }
  window.addEventListener('pointerdown', start, true)
  window.addEventListener('keydown', start, true)
}
export const localVolume = ref(80)
/** True while this device waits for the host's audio file (the IFrame can't play the song). */
export const audioLoading = ref(false)
