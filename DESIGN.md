---
name: Yoube Jam
description: A shared-speaker jukebox room whose colour comes from the song playing, with every control floating over it as Apple-style liquid glass.
colors:
  night: "#0b0a10"
  fg: "#f5f5f7"
  muted: "rgb(235 235 245 / 0.64)"
  faint: "rgb(235 235 245 / 0.5)"
  line: "rgb(255 255 255 / 0.1)"
  rose: "#fb4d6d"
  rose-fill: "#e11d48"
  on-rose: "#ffffff"
  brand-rose: "#f43f5e"
  idle-indigo: "#1e40af"
  ink-on-white: "#16141c"
  status-live: "#34d399"
  status-warn: "#fbbf24"
typography:
  title:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, SF Pro, Segoe UI Variable Text, Segoe UI, system-ui, Roboto, Helvetica Neue, sans-serif"
    fontSize: "26px"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  title-compact:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "22px"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "20px"
    fontWeight: 600
    letterSpacing: "-0.015em"
  section:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "17px"
    fontWeight: 600
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 500
    lineHeight: 1.375
    fontFeature: "\"cv11\", \"ss01\""
  field:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "16px"
    fontWeight: 400
  secondary:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 400
  meta:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "12px"
    fontWeight: 500
    fontFeature: "\"tnum\""
  tab-label:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 500
  micro:
    fontFamily: "-apple-system, BlinkMacSystemFont, SF Pro Text, system-ui, sans-serif"
    fontSize: "10px"
    fontWeight: 500
    fontFeature: "\"tnum\""
  mono:
    fontFamily: "ui-monospace, SF Mono, JetBrains Mono, Menlo, Consolas, monospace"
    fontSize: "12px"
rounded:
  panel: "28px"
  card: "22px"
  row: "18px"
  field: "16px"
  tile: "12px"
  thumb: "10px"
  pill: "9999px"
spacing:
  row-pad: "6px"
  shell-lg: "12px"
  shell-xl: "16px"
  panel-pad: "16px"
  section: "20px"
  stage-gap: "24px"
  hit: "44px"
components:
  button-primary:
    backgroundColor: "{colors.rose-fill}"
    textColor: "{colors.on-rose}"
    typography: "{typography.body}"
    rounded: "{rounded.pill}"
    padding: "0 24px"
    height: "44px"
  button-play:
    backgroundColor: "{colors.rose-fill}"
    textColor: "{colors.on-rose}"
    rounded: "{rounded.pill}"
    size: "64px"
  button-icon:
    textColor: "{colors.muted}"
    rounded: "{rounded.pill}"
    size: "44px"
  button-icon-hover:
    backgroundColor: "rgb(255 255 255 / 0.1)"
    textColor: "{colors.fg}"
  button-quiet:
    backgroundColor: "rgb(255 255 255 / 0.07)"
    textColor: "{colors.muted}"
    typography: "{typography.secondary}"
    rounded: "{rounded.pill}"
    padding: "0 12px"
    height: "32px"
  chip-preset:
    backgroundColor: "rgb(255 255 255 / 0.07)"
    textColor: "{colors.muted}"
    rounded: "{rounded.pill}"
    padding: "0 14px"
    height: "36px"
  chip-preset-selected:
    backgroundColor: "{colors.rose-fill}"
    textColor: "{colors.on-rose}"
  input-search:
    backgroundColor: "rgb(255 255 255 / 0.07)"
    textColor: "{colors.fg}"
    typography: "{typography.field}"
    rounded: "{rounded.pill}"
    padding: "0 16px 0 44px"
    height: "48px"
  list-row:
    textColor: "{colors.fg}"
    rounded: "{rounded.row}"
    padding: "6px"
  list-row-hover:
    backgroundColor: "rgb(255 255 255 / 0.06)"
  tab-dock:
    textColor: "{colors.muted}"
    typography: "{typography.tab-label}"
    rounded: "{rounded.pill}"
    padding: "6px"
    height: "64px"
  tab-dock-active-icon:
    textColor: "{colors.rose}"
  tab-rail:
    textColor: "{colors.muted}"
    typography: "{typography.tab-label}"
    rounded: "{rounded.row}"
    width: "68px"
    height: "56px"
  tab-rail-active-icon:
    textColor: "{colors.rose}"
  nav-rail:
    textColor: "{colors.fg}"
    rounded: "{rounded.panel}"
    padding: "16px 8px 12px"
    width: "84px"
  player-bar:
    textColor: "{colors.fg}"
    rounded: "{rounded.card}"
    padding: "0 16px"
    height: "88px"
  button-play-bar:
    backgroundColor: "{colors.rose-fill}"
    textColor: "{colors.on-rose}"
    rounded: "{rounded.pill}"
    size: "56px"
  toggle-off:
    backgroundColor: "rgb(255 255 255 / 0.16)"
    rounded: "{rounded.pill}"
    width: "51px"
    height: "31px"
  toggle-on:
    backgroundColor: "{colors.rose-fill}"
  mini-player:
    textColor: "{colors.fg}"
    rounded: "{rounded.card}"
    padding: "0 6px 0 8px"
    height: "64px"
  panel:
    textColor: "{colors.fg}"
    rounded: "{rounded.panel}"
    padding: "{spacing.panel-pad}"
---

# Design System: Yoube Jam

## Overview

**Creative North Star: "The Room Takes the Song's Colour"**

Yoube Jam is a dark, single-room jukebox rendered in Apple Liquid Glass. The only coloured light in the room is the current song: its thumbnail is blown up, blurred (90px), saturated (1.8x) and laid under a night scrim as a fixed backdrop that crossfades over 1.2s when the track changes. With nothing playing, the room falls back to a rose and deep-indigo night glow. Every control, panel, sheet and dock floats over that light as frosted glass, so the interface changes mood with each song without any surface owning a colour of its own.

Density is phone-first and calm. Rows carry a 16:9 thumbnail, a 15px title and a 13px muted meta line; hit targets are 44px; panels are generous 28px-radius slabs. The palette is achromatic white-on-glass plus one rose, held to a handful of meanings so that rose reads as "this is the song moving" or "this is chosen". The type is the platform's own SF stack, tight-tracked at title sizes, as the pinned Apple world calls for. The theme is dark only, by the user's decision; there is no light mode to maintain.

Rejected by the user and the direction: grey cards plus one accent (the category default), violet idle gradients, and SVG refraction effects (blur and specular highlight only).

**Key Characteristics:**
- Song-coloured ambient backdrop under a night scrim; idle state is rose plus indigo, never violet.
- Four glass materials (regular, dock, thick, clear) and one in-glass fill; each has a specular top edge and a 0.5px hairline.
- One rose, split into a bright foreground tone and a deeper fill tone, reserved for play, progress, selection and toggle-on.
- Pill controls, 18px rows, 28px panels; 44px minimum hit target.
- Spring motion: a slight-overshoot "drop" curve for presses and indicators, a long glass curve for sheets.

## Colors

Achromatic white-on-glass over a song-tinted room, with one rose used sparingly as signal.

### Primary
- **Signal Rose** (`rose`): the foreground rose. Mini-player progress hairline, EQ band fill, the active tab icon in the dock and the rail, the "added" check in search results, the muted-speaker icon, and the input caret. Never used as a large fill.
- **Deep Rose Fill** (`rose-fill`): the filled rose that carries white text at 4.7:1. The 64px play/pause button (with a rose glow below it), primary pill buttons ("Masuk", "Cari lagu", "Tambah"), the selected EQ preset chip, toggle-on, error toasts, and the app-mark tile in the phone header and the desktop rail.
- **Brand Rose** (`brand-rose`): the logo colour from PRODUCT.md. The favicon tile and the text-selection highlight (at 45% alpha). It is an identity colour, not a UI token; UI surfaces use the two tones above.

### Neutral
- **Night** (`night`): the room. Page background, `theme-color`, the scrim base (50% to 82% top-to-bottom over the backdrop) and the mobile dock's scroll-edge fade.
- **Glass White** (`fg`): primary text and icons, slider fills and thumbs.
- **Muted** (`muted`, 64% alpha): secondary text, meta lines, inactive tabs, resting icon buttons, placeholders.
- **Faint** (`faint`, 50% alpha): the lowest text tier, for time codes under the scrubber, EQ frequency labels, queue index numbers, drag handles and history meta. Never used for placeholders.
- **Line** (`line`): the hairline divider between panel sections and above history.
- **Ink on White** (`ink-on-white`): dark text on the two white surfaces, the dock badge and the "Mendengar di sini" pill when on.

### Tertiary (atmosphere only)
- **Idle Indigo** (`idle-indigo`): one of three radial glows in the idle backdrop (at 32%), set against two rose glows. It never appears on a control.

### Status
- **Live** (`status-live`): the connected dot beside the wordmark on phones (3px soft halo) and on the corner of the app mark in the rail.
- **Warn** (`status-warn`): the pulsing reconnecting dot and the amber "Terputus dari host" banner (15% fill, amber-300 text, amber hairline).

### Named Rules
**The Rose Means Motion or Choice Rule.** Rose appears only on play, playback progress, the selected item (preset, active tab icon, just-added check) and toggle-on. Everything else is white, muted or faint on glass. If a new element is not playing, progressing, chosen or switched on, it is not rose.

**The Two-Tone Rose Rule.** Rose that carries white text is always `rose-fill`; rose used as a foreground mark on dark glass is always `rose`. Never put white text on `rose`, never draw thin marks in `rose-fill`.

**The Room Owns the Colour Rule.** No panel, card or button carries its own hue. Colour comes from the backdrop through the glass; surfaces are white-alpha gradients only.

## Typography

**Display Font:** none separate; the system SF stack (`-apple-system`, `SF Pro Text`, with Segoe UI Variable, Roboto and Helvetica Neue fallbacks)
**Body Font:** the same SF stack, with `cv11` and `ss01` features on
**Label/Mono Font:** `ui-monospace` / SF Mono, used only for the host URL

**Character:** One family, Apple's own, so the glass reads as native rather than themed. Hierarchy comes from size, weight 600 and negative tracking at title sizes, not from a second face.

### Hierarchy
- **Title** (600, 22px in the phone sheet / 26px in the desktop theater, 1.25, -0.02em): the now-playing song title, balanced, wrapping in full (never clamped). The largest text in the app. In the 300 to 420px desktop column it steps down to Headline size so a long title still wraps in full.
- **Headline** (600, 20px, -0.015em): panel headings ("Berikutnya") and dialog titles.
- **Section** (600, 17px): sub-section headings inside panels (Volume host, Crossfade, Equalizer, Ikut gabung, Nama, Tampilan), the "Sedang diputar" column title and the wordmark.
- **Body** (500, 15px, 1.375): row titles, up-next card title, artist line under the title (400, muted).
- **Field** (400, 16px): every text input, sized so iOS never zooms on focus.
- **Secondary** (400 to 500, 13px): row meta (duration, who added it), segmented-tab labels, quiet buttons, hints.
- **Meta** (500, 12px, tabular): time codes, lock badges, host label.
- **Tab label** (500, 11px): dock and rail tab labels under 22px icons.
- **Micro** (500 to 600, 10px, tabular): EQ gain and frequency labels, badge counts, duration overlay on thumbnails.

### Named Rules
**The Tabular Numbers Rule.** Every changing number (time, duration, volume %, gain, counts) uses tabular figures so it does not jitter as it updates.

**The Sixteen-Pixel Field Rule.** Inputs are never smaller than 16px.

## Layout

Two layouts, switched at 1024px, around one player that is never unmounted and never moves in the DOM (the synced YouTube IFrame must survive every layout change; only its classes change).

- **Phones and tablets (below 1024px):** the active tab's content fills the page under a sticky glass header (bottom corners 22px, safe-area top padding). At the bottom, a fixed dock holds a 64px glass mini-player stacked 8px above a 64px floating capsule tab bar, 12px side gutters, safe-area bottom padding. A scroll-edge gradient from transparent to night sits behind the dock so text never collides with it. Tab content reserves `10.5rem + safe-area` bottom padding. Tapping the mini-player raises the player as a full-screen sheet (28px top corners) that slides off-screen when closed but stays mounted and inert.
- **Desktop (1024px and above):** a full-viewport grid. An 84px navigation rail on the left (88px from 1280px), the active page in a glass panel in the middle (`minmax(0,1fr)`), the "Sedang diputar" column on the right (300px, 420px from 1280px), and an 88px player bar across the bottom. 12px outer padding and gaps, 16px from 1280px. The disconnect and update banners take a row of their own above the page and the column, so they show in every mode.
- **Theater (desktop, per device):** the "Sedang diputar" column spans the page's place and the page is hidden. The video sizes itself so it and the song's info fit the viewport, width `min(100%, (100dvh - 22rem) * 16/9)`; the lyrics, when on, become a 300px column beside it. It is entered and left from the expand button in the column's title row or in the bar, and left by Esc, by picking a destination in the rail, or by tapping a channel name. Remembered in `yj:theater`.

Pages keep a readable measure on wide screens: the queue caps at 48rem and chat at 40rem (both centred), Setelan at 42rem. From 1280px, search rows, crossfade beside DJ EQ, and the host's tools beside the member list sit in two columns; below that they are one column. Inside panels the rhythm is 16px padding on phones and 20px on desktop, 20px between sections (separated by hairlines), 2px between rows, 6px inside a row, 12px between a thumbnail and its text.

The "Sedang diputar" column fits its content to the viewport height in this order: the lyrics first (when on), then the coming songs (up to five, three with lyrics, down to the heading alone on a short screen, and gone where the lyrics leave no room for it), then the Christmas grove. If a long title breaks the estimate, the column scrolls.

## Elevation & Depth

Depth is material, not shadow. Surfaces are translucent white-alpha gradients over the blurred backdrop, separated by blur strength, opacity, a specular inset highlight on the top edge and a 0.5px inset hairline. A soft, negatively spread drop shadow sits under floating surfaces only.

### Shadow Vocabulary
- **Glass** (`inset 0 1px 0 rgb(255 255 255/0.2), inset 0 0 0 0.5px rgb(255 255 255/0.14), 0 16px 40px -16px rgb(0 0 0/0.55)`, blur 28px, saturate 180%): the rail, the page panel, the "Sedang diputar" column, the phone header.
- **Dock glass** (same edges, 0.6 drop; blur 36px, saturate 190%; denser tinted fill 74 to 82%): mini-player and tab capsule, which float over scrolling text, and the desktop player bar.
- **Thick glass** (`inset 0 1px 0 rgb(255 255 255/0.16)`, 0.12 hairline, `0 24px 64px -20px rgb(0 0 0/0.7)`; blur 48px, saturate 200%): dialogs and info toasts.
- **Clear glass** (top highlight 0.22, hairline 0.16, no drop; blur 16px; 38% dark fill): small labels over video.
- **In-glass fill** (7% white with a 0.5px 0.1 hairline, no backdrop): fields, chips, quiet buttons, notices, avatars inside a glass surface.
- **Rose glow** (`0 10px 30px -8px rgb(225 29 72/0.7)`): under the play button only, in the sheet and in the bar (and a smaller version under the app mark).
- **Lift** (`0 18px 40px -12px rgb(0 0 0/0.6)` on a 92% night-violet fill): a queue row while dragged.

### Named Rules
**The No Glass on Glass Rule.** Inside a glass surface, use the in-glass fill, never a second backdrop filter. Nested blurs muddy the room colour and cost frame time.

**The Edge Light Rule.** Every glass material carries a 1px white inset on its top edge and a 0.5px inset hairline. A translucent panel without both is not this system's glass.

**The Opaque Fallback Rule.** Where backdrop-filter is unsupported, glass falls back to a near-opaque night tint (94 to 97%) so text stays legible.

## Shapes

Continuous, soft and nested. Every control is a full pill; everything that holds content is a large rounded rectangle whose radius shrinks with the container: panels, the rail, sheet and dialogs 28px; mini-player, player bar, mobile header, mobile video, link and up-next cards 22px; list rows, rail tabs, the docked lyrics, notices and the QR tile 18px; in-dialog field 16px; icon tiles 12px; thumbnails 10px. The video frame is 22px on phones and 18px on desktop, where it sits 12px inside the 28px column. There are no visible borders; edges are drawn by inset hairlines.

## Components

### Buttons
Tactile, soft, never flat-grey.
- **Shape:** full pill (9999px) for every button.
- **Primary:** `rose-fill` with white 15px semibold text, 44px tall, 24px side padding, a 1px white inset highlight (30%) on top. Disabled at 40% opacity.
- **Play:** a 64px rose-fill circle with a 30px glyph and a rose glow beneath; scales to 105% on hover. Prev and next are 56px transparent circles with 28px glyphs. In the desktop bar the same button is 56px with a 26px glyph, between 44px prev and next.
- **Icon:** 44px transparent circle, muted icon; on hover a 10% white disc appears and the icon brightens to `fg`.
- **Quiet:** in-glass fill pill, 32 to 36px tall, muted 13px text brightening on hover ("Kosongkan").
- **Press:** every button eases with the drop curve and dips to 93% scale on press in 80ms.

### Chips
- **Style:** in-glass fill pill, 36px tall, 14px padding, muted 14px medium text (EQ presets).
- **State:** the selected preset turns `rose-fill` with white text and the top inset highlight; `aria-pressed` reflects it.

### Cards / Containers
- **Corner Style:** 28px for panels, 22px for cards.
- **Background:** glass, dock glass or thick glass by role (see Elevation); in-glass fill for cards inside a panel.
- **Shadow Strategy:** material edges, drop shadow only on floating surfaces.
- **Border:** none; 0.5px inset hairline.
- **Internal Padding:** 16px in panels, 20px in dialogs, 8 to 12px in cards.

### Inputs / Fields
- **Style:** in-glass fill, 48px pill (search) or 48px 16px-radius field (dialog), 16px text, muted placeholder, leading 18px muted search icon.
- **Focus:** the hairline thickens to a 1.5px 70% white inset ring; no outline. Elsewhere, keyboard focus is a 2px 90% white outline with 2px offset.
- **Sliders:** 6px pill track at 16% white with a white fill to the value and a 20px white thumb that grows to 120% while dragged. The scrubber variant rests with the thumb at 60%, grows on hover and drag. Vertical EQ bands use a 6px track, a 0 dB tick and a rose fill growing from the 0 dB line.
- **Toggle:** iOS switch, 51 by 31px, 16% white off, `rose-fill` on, 27px white knob sliding on the drop curve.

### Navigation
One tab list, drawn two ways (`TabBar.vue`); both carry the sliding glass drop, a `rose` icon and `fg` label on the selected tab, and white corner badges with ink text.
- **Dock (phones):** a 64px floating dock-glass capsule with five icon-over-label tabs (22px icon, 11px label): Antrian, Cari, Suara, Chat, Lainnya (four when the host has no soundboard). Antrian shows the queue count, Chat the unread count, Lainnya the unseen release notes. Left and right arrows move between tabs.
- **Rail (desktop, `NavRail.vue`):** an 84 to 88px glass column, 28px radius. From the top: the 40px app-mark tile (Santa hat in the Christmas theme) with the connection dot on its corner; the tabs as 56px rows at 18px radius (Antrian, Cari, Suara, Audio, Chat, Orang, then a hairline and Setelan); at the foot, a crown with "host" for the host and a 44px avatar button that opens the name dialog. Up and down arrows move between tabs. The rail scrolls without a scrollbar when the viewport is too short.
- **Lainnya (phones, `MorePanel.vue`):** the destinations without a dock tab, as one in-glass 22px group of three 72px rows split by hairlines: a 44px icon tile, the name in 17px semibold, a 13px muted line of what is inside, a chevron. Audio, Orang (with the head count), Setelan (with the unseen badge). Their pages show a 44px back pill "Lainnya" at the top, and the dock keeps Lainnya lit.

### Glass Drop Tab Indicator (signature)
The selected-tab indicator is a single glass shape that slides between tabs over 500ms on the drop curve, overshooting slightly as it lands: a pill sliding sideways in the dock, an 18px rounded rectangle sliding up and down in the rail. It is the system's one moving signature.

### Mini-player (signature)
A 64px dock-glass bar (22px radius) with a 44px thumbnail tile, title and channel, 44px play and next buttons, and a 2px rose progress hairline inset 16px along the bottom edge. The whole left side opens the player sheet. Phones only.

### Player Bar
`PlayerBar.vue`, desktop only: an 88px dock-glass bar (22px radius) across the foot of the window. Left to right: a 56px thumbnail tile with the title (marquee) over the channel link, with a small in-glass lock or vote badge before the channel when playback is restricted; prev, a 56px play button, next; the waveform seek bar at 40px tall over a 12px tabular row of elapsed time, BPM and time left; then host volume, "Dengar di sini", the lyrics toggle and the theater toggle. Lyrics and theater are 44px icon buttons that turn white with ink when on, like "Mendengar di sini". Below 1280px the volume loses its percent label and "Dengar di sini" becomes an icon button, so nothing is cut off at 1024px. Host volume lives only here on desktop; the Audio page shows it on phones.

### Marquee Title
Where a title must stay on one line (mini-player, up-next card), an overflowing title glides to its end and back at 40px/s with a 1.8s rest at each end and a fading trailing edge (`MarqueeText.vue`). Under reduced motion it rests truncated with the full title in a tooltip.

### DJ Slider
DJ EQ sliders (`DjSlider.vue`, Low/Mid/High as three stacked rows in the Audio panel): each row has a header line (band name in 15px semibold, its frequency range in 13px muted, the value on the right in 15px tabular, a real minus and a decimal comma, or `Kill` in `rose`), then a 44px tall touch box holding a 6px rail, and a 44px Kill pill beside it. 0 dB is the middle of the rail (a 2px tick, 42% white), cuts go left and boosts right, each half scaled to its own range like a mixer fader; the fill is `rose` from the tick to the thumb, the thumb is a 24px white disc with a soft shadow that grows to 118% while held, and a 11px scale under the rail reads `−26`, `0`, `+6`. Tap or drag anywhere on the rail, double tap back to 0 dB, a small snap zone around the middle, arrows (Shift x4), Page, Home/End and `0` on the keyboard. On touch the slider only takes over after 6px of sideways travel, so a vertical swipe scrolls the page. Kill: in-glass fill off, `rose-fill` on (`aria-pressed`); a killed band dims its fill and thumb to 40%. Twitch skin: 16px thumb, 4px rail, purple fill; Open State: 14px square thumb, 2px rail, white fill.

### Bar Visualizer
`SpectrumBars.vue`: 32 white bars (gap `max(2px, width/160)`, 40px tall, 3px when idle, rounded caps), one per frequency band from bass (left) to treble (right). On desktop they sit in the "Sedang diputar" column right above the "Berikutnya" divider; in the phone sheet and in theater under the title. Each bar aims at the level the host measured for the song at this very position: it rises almost at once (25ms time constant) so a kick lands on its frame, and falls back smoothly (140ms), so the row flows instead of flickering. No peak caps. Opacity rises with the level (0.28 to 0.9). The bars are a mask for a slow-drifting mesh of four soft, low-saturation blobs (lavender base with dusty rose, sea green, periwinkle and sand; pine, muted red and gold in the Christmas theme): calm colour, never the accent rose, which stays on play, progress, selection and toggle-on. Settles flat when paused, loading or idle. Hidden under reduced motion; per-device switch "Bar visualizer" in Setelan; absent when the host runs `-spectrum=false`.

### Chat
`ChatPanel.vue`: 18px message bubbles, others left on the in-glass fill, your own right on 16% white (never rose). Name, host crown and time in 12px head each run of messages. The composer is a pill with a 16px field and a 44px rose-fill send button; on phones it sticks above the dock on dock glass, on desktop it is in-glass fill and the thread is centred at 40rem. Host delete buttons are 44px icon buttons that appear on hover (always visible on touch). A new message elsewhere shows a thick-glass preview card for 3s in the toast area.

### Update Notice
`NewsNotice.vue`, in the toast area after a new release: a thick-glass 22px card with a muted 18px gift icon, "Ada pembaruan" in 14px medium over the count in 12px muted, a 44px in-glass pill "Lihat" and a 44px close icon button. It leaves on its own after 10s (paused while hovered or focused). "Lihat" opens the "Yang baru" dialog (`WhatsNewDialog.vue`, 28px, bottom-anchored on phones): each release is a 15px semibold date, with a white "Baru" badge in ink text when unseen, over 15px muted items with a small dot marker; releases are split by hairlines. The same dialog opens from the "Yang baru" row at the end of Setelan, which carries the unseen count as a white badge; the Setelan rail tab and the Lainnya dock tab carry the same count. Nothing here is rose: news is neither playing nor chosen.

### Update Banner
When the host restarted with a newer build while a page stayed open: an in-flow 18px in-glass notice where the disconnect banner sits (never amber, that means disconnected), "Versi baru tersedia." in 13px medium plus a muted reassurance, and a 44px 12% white pill "Muat ulang". It stays until the page is reloaded and covers nothing.

### Sound Tile
Soundboard buttons (`SoundboardPanel.vue`): in-glass 18px tiles in a 2-column grid on phones, 3 columns on tablets, and as many 160px-minimum columns as fit on desktop, 72px minimum height, a 32px muted play disc and a 14px title that wraps in full. Pressing dips to 93% and, for 0.9s, turns the disc to a rose check with a 1.5px rose inset ring (the "chosen" meaning of rose). Locked by the host: disabled at 40% with a lock note above the grid.

### Playlist Card
Pasting a playlist link previews it in search: an in-glass 22px card with the first thumbnail, the playlist title (wrapping), song count and total time, a quiet "Putar berikutnya" and a primary "Tambah semua" pill that turns to a check "Ditambahkan" once sent. The songs list below it as ordinary search rows.

### Channel Row and Channel Page
A channel found by search is a list row whose 48px round avatar sits centred in a thumbnail-wide (80px) slot, so its name lines up with the song titles; the meta reads "Channel · 2,4 jt subscriber" and a chevron trails it, like a playlist row. Channels the query names sit above the songs, others further down. Opening one, or tapping a channel name anywhere, shows the channel page in the search tab: an in-glass 22px card with the 48px avatar, the name in 15px semibold, "@handle · subscriber" in 13px muted, and two 36px chips, Populer and Terbaru (the chosen one `rose-fill`, as a selection). Its videos list below as ordinary search rows, without the channel name. One back pill (44px, a chevron plus the name of the view below: "Hasil pencarian", a playlist or channel title, or "Kembali") sits above any opened playlist or channel.

### Channel Link
A channel name that can be opened (`ChannelLink.vue`) is the one actionable word in a meta line: the line's own size and `muted` colour at weight 500, brightening to `fg` on hover, underlined on hover-capable devices. Never rose: a link is neither playing nor chosen. A pseudo-element grows its tap area to 44px, so the line keeps its height. A name with nothing to open stays plain 400 text.

### Player Sheet
Phones only. The stage in a full-screen sheet with its own contained ambient backdrop, a 40 by 6px grabber, and a close chevron. It slides in on the glass curve over 500ms and dismisses by dragging down (past 140px, or 40px with speed). It holds the video (lyrics lay over it as an overlay), the song's info, the seek bar, the transport, host volume, "Dengar di sini" and an up-next card.

### Now-playing Column
Desktop only (`PlayerStage.vue`): a 28px glass column. A 44px title row, "Sedang diputar" in 17px semibold with the 44px expand button; the video at 18px radius; the song's info (`NowPlayingInfo.vue`: full title, channel link, views, upload time, who added it, the lock or vote badge); the lyrics, docked; and at the foot the coming songs (`UpNextList.vue`). Docked lyrics are an in-glass 18px block that fills the free height, with "Ganti lirik" and "Sinkron" as quiet 44px text buttons in a row above the lines, 17px lines, and a solid dark sync bar (no second backdrop). The coming songs are a hairline-topped list: "Berikutnya" with the count and a quiet "Lihat semua", then reading-only rows (64 by 40px thumbnail, 14px marquee title, 12px duration and BPM) and a faint "dan N lagu lagi". In theater the same elements regroup: video large, info under it, lyrics as a 300px column, coming songs hidden. Switching eases the stage in from 35% opacity and 98.5% scale over 360ms on the glass curve; the page fades back in over 300ms.

### Settings
`SettingsPanel.vue`: what belongs to this device only, in the panel rhythm. "Nama": a 44px avatar, the name, and an in-glass "Ganti nama" pill. "Tampilan": toggle rows (15px label, 13px muted hint) for lyrics, the moving backdrop and Christmas motion, each shown only when the host offers it. Then the "Yang baru" row.

### List Row
Queue, search, recent and member rows: 18px radius, 6px padding, 72 by 44px (queue) or 80 by 48px (search) thumbnail at 10px radius, 15px title that wraps in full (never clamped or truncated), 13px muted meta. View counts sit in the meta line as a 13px eye icon plus a compact id-ID number ("2,1 M"); the now-playing line spells it out ("2,1 M x ditonton"). Upload time follows the same way: short in rows ("3 thn lalu"), spelled out under the playing title ("3 tahun lalu"), always relative because the source is approximate. Meta lines wrap rather than squeeze an item to nothing; a queue row puts the video's own facts (channel, upload time) on the line above the queue's (duration, views, BPM, who added it). Under the playing title the facts are split by dots that hang in the gap, so a dot never starts a wrapped line, and "Ditambah …" takes a 13px line of its own. From 1280px search rows (results, a channel's videos, a playlist's songs, "Baru diputar") sit in two columns, tops aligned. Hover and focus-within light a 6% white wash; on hover-capable devices row actions fade in over a gradient at the right edge, on touch they are always visible.

## Seasonal: Christmas ("Pesta Penuh")

A room-wide theme the host switches on in "Kontrol host" (`State.christmas`, persisted). Each device can turn its motion off ("Animasi Natal" in Setelan, `yoube.festive`). It sets `<html data-theme="christmas">`, and every rule above still holds except where named here.

- **Accent:** `rose` becomes Christmas red `#ff5a5f` and `rose-fill` becomes `#c8102e` (white text 5.9:1). They are used only where the rose was: play, progress, selection, toggle-on. The play button's glow turns gold (`--play-glow`).
- **Idle room:** red, pine and gold glows (`--idle-1..3`), never violet. The scrim is unchanged.
- **Decoration tokens:** `--xmas-red`, `--xmas-green`, `--xmas-gold`, `--xmas-white` and `--snow`. They are for decoration only (bulbs, the Santa hat, confetti) and never go on a control. Decoration has no filter and no backdrop-filter (No Glass on Glass still applies) and never takes pointer events.
- **Santa's visit:** every 40s a small sleigh with two reindeer (190px wide, 140px on phones) flies in from the left and glides in low and slides to a stop on the snow among the trees in the grove (when it is showing) (nose up as it touches down, snow thrown up behind the runners), rests about 3.6s and leaves a gift. It then runs along the snow, lifts off slowly and climbs over to the top edge of the video, rests about 5s (waves, leaves a gift) and takes off. A spot that is off screen is skipped. It is the only decoration that crosses the screen; it never covers the video while parked.
- **Grove:** five small trees (48 to 104px) with gifts on a snow drift, standing at the foot of the "Sedang diputar" column (from 1280px, not in theater, and only where one coming song still fits above it; hidden under 660px viewport height). It takes its own 128px below the column's content, never over it. A 7s looping wind bends the trees from the foot (the top travels furthest), crossing from left to right, while baubles swing and a few flakes drift past; motion off leaves them still. Its fairy lights follow the same bands as the light strings; one cool blue bulb colour is added for contrast against the green.
- **Snow** falls on its own canvas above the scrim, inside the backdrop, so the glass blurs it. It gusts and swirls on the kick while music plays. It is the theme's focal motion.
- **Light strings** sit along the top of the page panel, the "Sedang diputar" column and under the phone header, below a snow drift on the rim. The rail, the player bar and the mini-player get the snow drift alone. While idle, the bulbs run a CSS opacity chase. With the host's audio levels, each colour group follows one band (`festive.ts` writes `--b0..3`).
- **Confetti** bursts only for meaningful events: a new song starts (two cannons from the bottom corners), you add a song (from your tap), or someone else adds one (a small shower). At most 140 pieces.
- **Reduced motion or opt-out:** a still flurry, lit static bulbs, no bursts. The colours stay.

## Do's and Don'ts

### Do:
- **Do** let the ambient backdrop supply all colour; keep surfaces to white-alpha glass.
- **Do** use `rose-fill` for anything carrying white text and `rose` for thin marks, and only for play, progress, selection and toggle-on.
- **Do** give every glass material the 1px top highlight and 0.5px hairline, and use the in-glass fill inside glass.
- **Do** keep hit targets at 44px and inputs at 16px.
- **Do** use the drop curve (`cubic-bezier(0.3, 1.25, 0.5, 1)`) for presses, knobs and indicators and the glass curve (`cubic-bezier(0.32, 0.72, 0, 1)`) for sheets; collapse all motion under reduced-motion.
- **Do** keep the player mounted across every breakpoint and sheet state.
- **Do** use tabular figures for every changing number.

### Don't:
- **Don't** add a light theme; the room is dark only.
- **Don't** use violet in the idle backdrop; it is rose and deep indigo.
- **Don't** stack a backdrop filter inside a glass surface.
- **Don't** use SVG refraction or displacement for the glass; blur and highlight only.
- **Don't** use rose for decoration, headings, links or non-selected states.
- **Don't** use `faint` for placeholders; placeholders are `muted`.
- **Don't** fall back to grey cards with one accent; that is the category default this room refuses.


## Twitch skin
A per-device skin (`composables/skin.ts`, `yoube.skin2`, off by default, switch "Gaya Twitch" in Setelan; on gives this look, off is the glass look above). It sets `data-skin="twitch"` on `<html>` and only overrides tokens and materials in `style.css`: background `#0e0e10`, flat panels `#18181b` with a 1px `#26262c` ring (no blur, no glow), raised fills `#26262c`, dialogs `#1f1f23`, text `#efeff1` / muted `#adadb8`, accent purple (`#bf94ff` for icons and progress, `#9147ff` for filled controls; the Christmas theme keeps its red). The song-colour backdrop is hidden (`.ambient-color`; the fireflies canvas is only made invisible because the snow canvas is sized from it). On desktop (`.app-grid`) the rail, the page, the "Sedang diputar" column and the player bar are one flat `#18181b` surface: no gaps, no outer padding, no rounded or floating panels, no rings or dividers between them. Corners shrink: 28/22/20/18/16/14px become 6px, 12/10/9px become 4px; pills and avatars stay round. The active tab shows a 3px purple bar (left edge in the rail, under the tab in the dock). The now-playing block gains a red LIVE tag (grey "Jeda" when paused) and the member count as "N menonton", and the bar visualizer takes a purple mesh.

On desktop the Twitch skin is one flush surface: no grid gap, no outer padding, no radius, no floating panels. Regions are told apart by Twitch's own fills and one 1px `#2f2f35` stroke (inset box-shadow, so no layout shift): page `#0e0e10`, side rail `#1f1f23` (stroke on its right), "Sedang diputar" column and player bar `#18181b` (stroke on the left / top). Selectors live in the `.app-grid` block at the end of `style.css`.

## Open State skin
Default look (`skin` in `composables/skin.ts`, key `yoube.skin3`; Setelan > Gaya Open State), after openstatemusic.com. Pure black `#000`, white text, muted `#b3b3b3`, hairlines `#333`, accent white (primary buttons white with black text, capitals). Space Mono for everything, Doto (dot matrix) for titles in capitals ending in `_`; nav labels 10px capitals. No radius anywhere, one flush desktop surface with 1px strokes. Fonts are self-hosted in `web/public/fonts` (OFL) so the LAN needs no internet. The visualizer uses a white/grey mesh.

Background: `#131316` (not pure black) with two faint white corner glows. A dot grid and a light that followed the mouse were tried and turned off.
