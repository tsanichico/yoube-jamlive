import { computed, ref, watch } from 'vue'

// Looks, per device. 'openstate' (default): black, white type, Space Mono and
// Doto, hairline strokes, sharp corners, like openstatemusic.com. 'twitch':
// flat charcoal panels, purple accent, LIVE tag. 'glass': the original look.
// Only the data-skin attribute and the token overrides in style.css change, no
// component forks.
export type Skin = 'openstate' | 'twitch' | 'glass'
const KEY = 'yoube.skin3'
function read(): Skin {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'twitch' || v === 'glass' || v === 'openstate') return v
  } catch {
    /* private mode */
  }
  return 'openstate'
}
export const skin = ref<Skin>(read())
watch(
  skin,
  (v) => {
    if (v === 'glass') delete document.documentElement.dataset.skin
    else document.documentElement.dataset.skin = v
    try {
      localStorage.setItem(KEY, v)
    } catch {
      /* private mode */
    }
  },
  { immediate: true },
)

function flag(name: Skin) {
  return computed({
    get: () => skin.value === name,
    set: (on: boolean) => {
      skin.value = on ? name : 'glass'
    },
  })
}
export const twitchSkin = flag('twitch')
export const openstateSkin = flag('openstate')

