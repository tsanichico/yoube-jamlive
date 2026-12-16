// What changed, newest first. Shown to every device once per release (notice
// card + "Yang baru" dialog; see composables/news.ts).
//
// Shipping something users can see or use? Add a release at the TOP with the
// next id. Write for the guests in the room, in Indonesian, one short sentence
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
    id: 11,
    date: '2026-12-16',
    items: [
      'Yoube Jam bisa dipasang sebagai app: pakai "Add to Home Screen" (iPhone) atau "Install app" (Android) di menu browser.',
      'Setelan baru "Tetap putar di latar": saat "Dengar di sini" menyala, suara tetap jalan ketika app ditutup atau layar dikunci, dengan tombol play, pause, dan lewati di lock screen. Menyala otomatis di app terpasang.',
      'Antrean sekarang menampung sampai 300 lagu.',
      'Di room tanpa laptop host, "Dengar di sini" menyala di sentuhan pertama karena perangkat ini satu-satunya tempat musik terdengar. Halaman Audio dan volume host disembunyikan di sana.',
    ],
  },
  {
    id: 10,
    date: '2026-12-16',
    items: [
      '"Dengar di sini" sekarang bisa untuk semua lagu. Kalau YouTube tidak mau memutar videonya di perangkatmu (embed dimatikan, atau tidak ada akses ke YouTube), host yang mengirim suaranya. Lagu seperti itu butuh beberapa detik untuk dimuat saat pertama diputar.',
    ],
  },
  {
    id: 9,
    date: '2026-12-16',
    items: [
      'DJ EQ sekarang memakai slider, bukan knob: geser ke kiri untuk memotong, ke kanan untuk menambah, 0 dB di tengah. Ketuk dua kali untuk kembali ke 0, dan tombol Kill di sebelahnya mematikan satu band.',
    ],
  },
  {
    id: 8,
    date: '2026-12-09',
    items: [
      'Deteksi BPM lebih tepat, terutama untuk punk, ska, metal, dan dangdut yang cepat, dan tidak lagi berhenti diam-diam setelah beberapa lagu. Lebih banyak lagu sekarang dapat BPM, jadi sinkron tempo dan ketukan lebih sering jalan.',
    ],
  },
  {
    id: 7,
    date: '2026-12-07',
    items: [
      'Tampilan baru di laptop: menu pindah ke rel di kiri, tombol putar dan garis waktu ke bar di bawah, dan video beserta lagu berikutnya ke kolom kanan.',
      'Di laptop, video bisa dibesarkan lewat tombol di pojok kolom "Sedang diputar". Tekan Esc untuk mengecilkannya lagi.',
      'Di HP, Audio dan Orang sekarang ada di tab Lainnya.',
      'Halaman Setelan baru untuk hal yang hanya berlaku di perangkatmu: nama, lirik, latar bergerak, dan Animasi Natal. Daftar "Yang baru" juga pindah ke sana.',
      'Ada bar visualizer di bawah judul lagu: 32 bar yang bergerak halus mengikuti lagu yang diputar, pas dengan posisinya, di atas daftar lagu berikutnya. Bisa dimatikan per perangkat di Setelan.',
      'Sinkron BPM sekarang juga menyelaraskan ketukan: lagu berikutnya masuk tepat di ketukan lagu yang sedang diputar, seperti beat sync di aplikasi DJ, bukan hanya menyamakan tempo. Berlaku untuk semua lagu yang BPM-nya terdeteksi, baik saat lagu habis maupun saat menekan Next. Tanda "Beat sync" muncul di samping judul selama lagu itu masuk.',
    ],
  },
  {
    id: 6,
    date: '2026-12-07',
    items: [
      'Saat Tema Natal menyala, pohon natal di bawah antrian (layar lebar) bergoyang tertiup angin. Sinterklas mendarat dulu di salju di antara pohon itu, lalu terbang ke atas video.',
    ],
  },
  {
    id: 5,
    date: '2026-12-07',
    items: [
      'Tab Cari sekarang juga menemukan channel. Ketuk channelnya untuk melihat videonya, urut Populer atau Terbaru.',
      'Nama channel di hasil cari, antrian, dan lagu yang sedang diputar bisa diketuk untuk membuka video channel itu.',
      'Setiap lagu sekarang menunjukkan kapan videonya diunggah.',
      'Tempel link channel YouTube di kolom Cari untuk langsung membukanya.',
    ],
  },
  {
    id: 4,
    date: '2026-12-07',
    items: ['Sinterklas sekarang datang bersamaan di semua perangkat.'],
  },
  {
    id: 3,
    date: '2026-12-07',
    items: ['Saat Tema Natal menyala, sinterklas dan keretanya sesekali mampir mendarat di atas video.'],
  },
  {
    id: 2,
    date: '2026-12-07',
    items: [
      'Garis waktu lagu sekarang berbentuk gelombang suara lagunya. Geser atau ketuk untuk pindah ke bagian lain.',
      'Setiap ada pembaruan, kamu dapat kabar singkat soal apa yang baru. Daftar lengkapnya ada di tab Orang.',
      'Halaman yang masih terbuka saat host diperbarui akan menawarkan muat ulang.',
    ],
  },
  {
    id: 1,
    date: '2026-12-05',
    items: [
      'Tema Natal: host bisa menyalakannya dari Kontrol host. Ada salju, lampu hias, dan konfeti saat lagu ditambah.',
      'Animasi Natal bisa dimatikan per perangkat di tab Audio.',
    ],
  },
]
