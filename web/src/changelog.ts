// What changed, newest first. Shown to every device once per release (notice
// card + "What's new" dialog; see composables/news.ts).
//
// Shipping something users can see or use? Add a release at the TOP with the
// next id. Write for the guests in the room, in English, one short sentence
// per item: what it is and where to find it. Fixes nobody would notice need no
// entry.

export interface Release {
  /** Rising integer; a device has seen every release with an id up to the one it stored. */
  id: number
  /** YYYY-MM-DD */
  date: string
  items: string[]
}

export const releases: Release[] = [
  {
    id: 10,
    date: '2026-12-16',
    items: [
      'Yoube Jam can now be installed as an app: use "Add to Home Screen" (iPhone) or "Install app" (Android) in your browser menu.',
      'The queue now holds up to 300 songs.',
      'On a room without a host computer, "Listen here" switches on with your first tap, since this device is where you hear the music. The Audio page and host volume are hidden there.',
      'New setting "Keep playing in the background": with "Listen here" on, the sound keeps going when you close the app or lock the screen, with play, pause and skip on the lock screen. On by default in the installed app.',
    ],
  },
  {
    id: 9,
    date: '2026-12-16',
    items: [
      '"Listen here" now works for every song. When YouTube will not play a video on your device (embedding off, or no access to YouTube), the host sends the audio instead. The first play of such a song can take a few seconds to load.',
    ],
  },
  {
    id: 8,
    date: '2026-12-15',
    items: [
      'The DJ EQ now uses sliders instead of knobs: slide left to cut, right to boost, with 0 dB in the middle. Double-tap to go back to 0, and the Kill button beside each slider silences one band.',
      'The song title in the "Now playing" column is animated: the letters are scrambled, then appear one by one, repeating every 10 seconds.',
      'Crossfade can be set up to 17 seconds.',
    ],
  },
  {
    id: 7,
    date: '2026-12-07',
    items: [
      'New layout on laptops: the menu moves to a rail on the left, the play button and timeline to a bar at the bottom, and the video with the next songs to the right column.',
      'On laptops the video can be enlarged with the button in the corner of the "Now playing" column. Press Esc to shrink it again.',
      'On phones, Audio and People now live in the More tab.',
      'A new Settings page for things that only apply to your device: name, lyrics, moving backdrop and Christmas motion. The "What\'s new" list moved there too.',
      'A new Open State look: soft dark backdrop, mono and dot-matrix type, thin lines, sharp corners. It is the default; switch with Settings > Open State style or Twitch style.',
      'An optional Twitch look: flat dark panels, a purple accent, smaller corners and a Live tag with the viewer count. Turn it on in Settings > Twitch style; the glass look stays the default.',
      'There is a bar visualizer under the song title: 32 bars that move smoothly with the song, exactly at its position, above the list of next songs. It can be turned off per device in Settings.',
      'BPM sync now lines up the beats too: the next song comes in right on the beat of the song that is playing, like beat sync in a DJ app, instead of only matching the tempo. It works for every song whose BPM is detected, both when a song ends and when you press Next. The "Beat sync" tag stays lit next to the title for as long as a song that came in this way plays, and disappears when the next song is not lined up. The BPM of the current song also shows under the title.',
    ],
  },
  {
    id: 6,
    date: '2026-12-07',
    items: [
      'While the Christmas theme is on, the Christmas trees under the queue (wide screens) sway in the wind. Santa lands on the snow between the trees first, then flies up to the video.',
    ],
  },
  {
    id: 5,
    date: '2026-12-07',
    items: [
      'The Search tab now finds channels too. Tap a channel to see its videos, sorted Popular or Newest.',
      'Channel names in search results, the queue and the current song can be tapped to open that channel\'s videos.',
      'Every song now shows when its video was uploaded.',
      'Paste a YouTube channel link into the Search field to open it right away.',
    ],
  },
  {
    id: 4,
    date: '2026-12-07',
    items: ['Santa now arrives at the same moment on every device.'],
  },
  {
    id: 3,
    date: '2026-12-07',
    items: ['While the Christmas theme is on, Santa and his sleigh occasionally drop by and land on the video.'],
  },
  {
    id: 2,
    date: '2026-12-07',
    items: [
      'The song timeline is now the song\'s own waveform. Drag or tap to jump to another part.',
      'After every update you get a short note about what is new. The full list is in the People tab.',
      'Pages that are still open when the host updates will offer to reload.',
    ],
  },
  {
    id: 1,
    date: '2026-12-05',
    items: [
      'Christmas theme: the host can turn it on from Host controls. It adds snow, string lights and confetti when a song is added.',
      'Christmas motion can be turned off per device in the Audio tab.',
    ],
  },
]
