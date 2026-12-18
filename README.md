# Yoube Jam

Jam YouTube untuk jaringan lokal. Laptop host memutar video/audio lewat **mpv + yt-dlp**
(suara lewat PipeWire → EasyEffects → speaker). Semua orang di WiFi yang sama membuka web
dari HP/desktop untuk mengatur antrian, play/pause, seek, urutan, volume, dan EQ, sambil
menonton video yang tersinkron (muted, bisa "Dengar di sini").

## Kebutuhan host
- Linux + PipeWire (`wpctl`), Easy Effects 8.x (opsional, untuk EQ)
- `mpv`, `ffmpeg`, `yt-dlp` (versi terbaru, `yt-dlp -U`), Node (dipakai yt-dlp sebagai JS runtime)
- Go 1.26+, Node 20+ untuk build

## Build & jalan
```bash
./build.sh            # build frontend + server -> bin/youbejam
./bin/youbejam        # jalankan dari terminal desktop (perlu sesi PipeWire/EasyEffects)
```
Terminal menampilkan URL LAN untuk HP dan link host. Buka `http://localhost:8765` di laptop
host → otomatis jadi host (bisa mengunci kontrol, kick, lihat QR).

Flag berguna:
| flag | default | arti |
|---|---|---|
| `-addr` | `0.0.0.0:8765` | alamat listen |
| `-video` | `false` | tampilkan jendela video mpv di host (dengan crossfade, tiap ganti lagu membuka jendela baru di workspace aktif) |
| `-max-height` | `720` | resolusi maksimum yang diambil |
| `-mpv-args` | | argumen mpv tambahan, mis. `"--fs --screen=1"` |
| `-lyrics` | `true` | ambil lirik dari [LRCLIB](https://lrclib.net) (komunitas, gratis). Host mengirim artis, judul, dan durasi lagu yang sedang diputar ke lrclib.net; `-lyrics=false` untuk mematikan (tombol lirik disembunyikan di web) |
| `-bpm` | `true` | deteksi BPM tiap lagu (butuh `ffmpeg`) agar crossfade otomatis menyamakan tempo lagu berikutnya, lalu kembali normal; ketukannya juga diselaraskan (beat sync), jadi lagu berikutnya masuk tepat di ketukan (juga saat Next ditekan). Ada tombol "Sinkron BPM" di tab Audio; `-bpm=false` mematikan deteksi |
| `-waveform` | `true` | bar posisi lagu digambar sebagai waveform dari audio asli (butuh `ffmpeg`); host mengunduh audio lagu yang diputar dan lagu berikutnya sekali, hasilnya disimpan di `<data>/waveform`. `-waveform=false` mematikan (bar jadi garis rata) |
| `-spectrum` | `true` | bar visualizer di bawah video: host menguraikan audio lagu yang diputar dan lagu berikutnya sekali (butuh `ffmpeg`, unduhan terpisah dari waveform), lalu klien menggambar 32 bar sesuai posisi lagu, jadi tetap pas saat seek dan jeda dan jalan di OS apa pun (tanpa `pw-record`). Hasil disimpan di `<data>/spectrum`. Ada tombol "Bar visualizer" per perangkat di Setelan; `-spectrum=false` mematikan |
| `-viz` | `true` | latar web bergerak mengikuti suara: host menangkap output audionya sendiri (`pw-record`, monitor sink default, hanya saat lagu diputar dan ada klien), menghitung 8 level frekuensi, dan mengirimnya ke klien. Ada tombol "Latar bergerak" per perangkat di tab Audio; `-viz=false` mematikan |
| `-djeq` | `true` | DJ EQ di tab Audio: slider Low/Mid/High (−26..+6 dB, 0 dB di tengah) + tombol Kill, gaya mixer DJ. Filter ffmpeg di kedua deck mpv, berubah langsung tanpa jeda, hanya memengaruhi musik (bukan suara lain di host). Setelan tetap antar lagu dan disimpan; dikunci bersama EQ. `-djeq=false` mematikan |
| `-soundboard` | `true` | tab Suara: efek suara dari [myinstants.com](https://www.myinstants.com) (trending + cari) diputar di speaker host lewat `pw-play` (atau `mpv`). Host mengunduh mp3 (maks 2 MB, disimpan di `<data>/sounds`) dan mengirim kata pencarian ke myinstants.com; tidak ada API resmi, jadi bergantung pada HTML situsnya. Host bisa mengunci tombolnya; `-soundboard=false` mematikan (tab disembunyikan) |
| `-sink` | `@DEFAULT_AUDIO_SINK@` | target `wpctl` untuk volume |
| `-eq-dir` | `~/.local/share/easyeffects/output` | folder preset EasyEffects |
| `-data` | `~/.local/share/youbejam` | lokasi `state.json` (antrian disimpan) |
| `-token` | acak | token host untuk device lain (`/?token=...`) |
| `-headless` | mati | tanpa host: tanpa mpv dan tanpa suara di mesin ini; jam room jalan di server, tiap pengguna mendengar di perangkatnya (lihat bagian Tanpa host) |
| `-yt-api-key` | env `YOUTUBE_API_KEY` | kunci YouTube Data API v3: pencarian dan info lagu lewat API resmi dulu, yt-dlp bila gagal atau kuota habis |
| `-yt-proxy` | env `YOUBEJAM_YT_PROXY` | proxy (`http://user:pass@host:port` atau `socks5://host:port`) yang dipakai yt-dlp hanya untuk mengunduh audio lagu. Perlu di server datacenter (Fly, VPS): YouTube menolak unduhan audio dari IP datacenter (HTTP 403), jadi tanpa proxy residensial crossfade, BPM, dan waveform hanya jalan untuk lagu yang filenya sudah ada di `<data>/audio` |
| `-behind-proxy` | mati | ada tunnel/reverse proxy di laptop ini (lihat bagian Akses publik) |
| `-origins` | kosong | host tambahan yang boleh membuka WebSocket (pisah koma) |
| `-tls-cert`, `-tls-key` | kosong | sajikan https (perlu untuk install app di Android, lihat bagian PWA) |

## Install sebagai app (PWA)

Buka link di HP, lalu **Add to Home Screen** (iPhone, Safari) atau **Install app** (Android, Chrome). Dari ikon itu app terbuka layar penuh. Dengan "Dengar di sini" menyala, suara jalan terus saat app ditutup atau layar dikunci, dengan kontrol play/pause/next di lock screen (setelan "Keep playing in the background", otomatis nyala di app terpasang). Suara di host (mpv) memang tidak bergantung pada HP.

Browser hanya memasang app dan menjalankan service worker lewat **https** atau `localhost`. Lewat `http://<ip-lan>:8765` iPhone tetap bisa Add to Home Screen, tapi Android hanya membuat pintasan biasa. Pilihan untuk Android:

- Chrome di HP: buka `chrome://flags/#unsafely-treat-insecure-origin-as-secure`, isi `http://<ip-laptop>:8765`, aktifkan, restart Chrome.
- Atau jalankan dengan sertifikat yang dipercaya HP (mis. dari [mkcert](https://github.com/FiloSottile/mkcert): `mkcert -install`, `mkcert <ip-laptop>`, pasang root CA-nya di HP): `./bin/youbejam -tls-cert <ip>.pem -tls-key <ip>-key.pem`.

## Akses publik (di luar WiFi)

Pakai tunnel supaya tanpa buka port router dan dapat https (PWA langsung bisa dipasang di Android):

```bash
./bin/youbejam -behind-proxy
cloudflared tunnel --url http://localhost:8765   # beri URL https://xxxx.trycloudflare.com
```

**Selalu pakai `-behind-proxy` bila ada tunnel.** Tanpa itu semua pengunjung tampak datang dari `127.0.0.1` dan dianggap host. Dengan flag itu, IP klien diambil dari `CF-Connecting-IP` (atau entri terakhir `X-Forwarded-For`), dan hanya browser di laptop (buka lewat `http://localhost:8765`) atau yang memakai token (`/?token=...`) yang jadi host. Token ada di log saat start; jangan dibagikan.

Batas yang berlaku: WebSocket hanya menerima Origin dari host yang sama (tambah dengan `-origins`), maksimal 30 pesan/detik per klien, search dan channel minimal 300 ms per klien, antrean maksimal 300 lagu. Audio tetap keluar dari speaker laptop; "Dengar di sini" memakai upload laptop.

## Tanpa host (server selalu nyala)

Supaya pengguna tidak perlu menunggu laptop host: jalankan server di VPS/Fly.io/Railway dengan `-headless`. Tidak ada mpv dan tidak ada suara di server; jam room (antrean, posisi lagu, pindah lagu otomatis) jalan di server, dan setiap orang mendengar lewat "Listen here" di perangkatnya (di mode ini otomatis menyala pada sentuhan pertama). Crossfade, BPM sync, volume host, EQ dan tab Audio tidak ada.

```bash
docker build -f deploy/Dockerfile -t youbejam .
docker run -p 8080:8080 -v youbejam-data:/data \
  -e YOUBEJAM_TOKEN=<token admin> -e YOUTUBE_API_KEY=<kunci, opsional> youbejam
```

**Fly.io** (`fly.toml` sudah ada; satu mesin selalu nyala, state room di memorinya, jangan di-scale lebih dari 1):

```bash
fly launch --no-deploy --copy-config        # pilih nama app unik, ganti `app` di fly.toml
fly volumes create youbejam_data --size 1 --region sin
fly secrets set YOUBEJAM_TOKEN=<token admin> YOUTUBE_API_KEY=<opsional> YOUBEJAM_ORIGINS=<domain vercel>
fly deploy
```

**Railway / Render** (deploy langsung dari repo GitHub): pilih Dockerfile `deploy/Dockerfile` (Render: Dockerfile Path), isi env `YOUBEJAM_TOKEN`, `YOUTUBE_API_KEY`, `YOUBEJAM_ORIGINS`, dan pasang volume di `/data` agar antrean dan pilihan lirik tidak hilang saat restart. Port dibaca dari `$PORT`. Tier gratis yang tidur saat sepi (Render) memutus room, pakai yang selalu nyala. Isi `YOUBEJAM_TOKEN`: tanpa itu token admin acak setiap restart.

Taruh di belakang https (platform biasanya sudah). Tidak ada host otomatis: admin (kick, kunci, tema) hanya yang membuka `https://<domain>/?token=<YOUBEJAM_TOKEN>`. Bila halaman di Vercel, tambahkan `-e YOUBEJAM_ORIGINS=<domain vercel>` dan `VITE_BACKEND_URL` di Vercel (bagian di bawah).

Pencarian: YouTube sering memblokir IP datacenter untuk yt-dlp. Dengan `YOUTUBE_API_KEY` (Google Cloud Console, aktifkan YouTube Data API v3), pencarian, info lagu dan playlist lewat API resmi dulu; yt-dlp hanya bila API gagal atau kuota harian habis (cek ulang tiap jam). Kuota gratis 10.000 unit/hari: satu pencarian 100 unit (hasilnya, sampai 50 lagu, dipakai untuk semua halaman dan disimpan 10 menit), info satu lagu 1 unit. Daftar playlist/channel di hasil pencarian dan halaman channel tetap lewat yt-dlp.

Catatan: room terus berjalan walau tidak ada yang terhubung (antrean habis sendiri). "Keep playing in the background" dan lagu yang tidak bisa di-embed memakai `/api/audio`, yang mengunduh lewat yt-dlp di server.

## Server di Mac yang menyala terus (semua lagu bisa crossfade)

Fly dan VPS lain memakai IP datacenter, dan YouTube menolak unduhan audio dari sana (HTTP 403), jadi lagu dari pencarian tidak punya file, tidak punya BPM, dan tidak bisa di-crossfade. IP rumah diterima. Di Mac yang selalu menyala:

```bash
git clone https://github.com/tsanichico/yoube-jamlive.git && cd yoube-jamlive
deploy/mac/setup.sh          # build, jalan sekarang dan setiap login, hidup lagi kalau mati
```

Skrip itu memasang `go`, `node`, `yt-dlp`, `ffmpeg` lewat Homebrew bila belum ada, membuat token admin di `~/Library/Application Support/YoubeJam/env` (isi `YOUTUBE_API_KEY` di situ untuk search cepat), lalu mencetak dua langkah terakhir:

1. `sudo pmset -a sleep 0 disksleep 0 displaysleep 10` supaya Mac tidak tidur (MacBook juga harus tercolok dan terbuka, atau pakai layar luar).
2. Alamat publik tetap, gratis, tanpa domain: pasang Tailscale, nyalakan Funnel, lalu `tailscale funnel --bg 8765`. Hasilnya `https://<mac>.<tailnet>.ts.net`: itu alamat untuk semua orang (halaman sudah ikut di server), dan `?token=<token admin>` sekali untuk jadi admin.

Perbarui dengan `git pull && deploy/mac/setup.sh`. Hapus dengan `deploy/mac/setup.sh --uninstall`. Halaman di Vercel tetap bisa dipakai: `?backend=<alamat funnel>` dan `YOUBEJAM_ORIGINS=<domain vercel>` di env file.

## Frontend di Vercel (domain sendiri)

Server Go tetap jalan di laptop (atau server) dengan tunnel; yang di Vercel hanya halaman statisnya.

1. Vercel: import repo. Root Directory bisa dibiarkan kosong (`vercel.json` di root membangun `web/`) atau `web` (pakai `web/vercel.json`). Jangan taruh `Dockerfile` di root repo: Vercel lalu membangun seluruh repo sebagai container (itu sebabnya Dockerfile ada di `deploy/`). Nama project jangan berakhir `-`. Isi env `VITE_BACKEND_URL=https://<url-tunnel-atau-server>` lalu deploy, pasang domain.
2. Server: `./bin/youbejam -behind-proxy -origins jam.contoh.com` (domain Vercel persis, tanpa wildcard luas seperti `*.vercel.app`: siapa pun di domain itu bisa memakai server Anda).
3. URL tunnel cepat (`trycloudflare.com`) berubah tiap start: buka `https://jam.contoh.com/?backend=https://xxxx.trycloudflare.com` sekali (tersimpan di perangkat itu, juga di app terpasang; `?backend=` kosong menghapusnya). Tunnel bernama dengan domain tetap menghindari ini.

Halaman dari origin lain tidak pernah dianggap host walau lewat localhost: host hanya lewat token `/?token=...` (buka `https://jam.contoh.com/?token=...`).

## Chat

Tab **Chat**: obrolan teks dan emoji untuk semua yang ada di room (maks 300 karakter, jeda 0,5 detik). Pesan baru muncul sebagai angka di tab dan cuplikan 3 detik. Riwayat (100 pesan terakhir) hanya di memori server: hilang saat restart dan tidak ditulis ke `state.json`. Host bisa mengunci chat, menghapus satu pesan, atau menghapus semuanya; log aktivitas hanya mencatat moderasi, bukan isi pesan.

## Vote playback

Host bisa menyalakan **Vote playback** di tab Orang (bagian Kontrol host). Saat aktif, permintaan tamu untuk putar, jeda, geser posisi, lagu berikutnya/sebelumnya, dan "putar sekarang" baru dijalankan setelah disetujui lebih dari separuh orang yang terhubung (pengaju sudah terhitung setuju). Vote berlangsung 30 detik, satu per satu, dan batal bila lagunya sudah berganti. Tombol host tetap langsung jalan. Setiap tab/perangkat dihitung satu suara.

## Jumpscare & status fokus (khusus host)
Taruh gambar `jpg`, `png`, `gif`, atau `webp` di `<data>/jumpscare` (default `~/.local/share/youbejam/jumpscare/`), lalu tekan muat ulang di tab Orang. Suara (opsional) berupa `mp3`, `m4a`, `wav`, atau `ogg` di folder yang sama. Pilih gambar dan suara (atau "Tanpa suara"), kemudian tekan ikon hantu di nama seseorang atau "Jumpscare semua" (semua selain host). Gambar tampil layar penuh 3 detik dan suaranya diputar di perangkat target (dipotong setelah 3 detik); di layar yang bentuknya beda, tepi gambar terpotong. Volume mengikuti perangkat target, mode senyap iPhone bisa membisukannya, dan browser memblokir suara kalau halaman belum pernah disentuh sejak dibuka (gambarnya tetap muncul).

Di bawah tiap nama, host melihat "Fokus di web" atau "Tidak fokus". Artinya window/tab Yoube Jam sedang aktif atau tidak, bukan jaminan orangnya menatap layar (di desktop dua monitor, window yang terlihat tapi tidak diklik dihitung tidak fokus). Jumpscare ke orang yang tidak fokus ditahan di perangkatnya sampai dia kembali, maksimal 2 menit; kalau koneksinya sempat putus (mis. HP tidur), jumpscare itu hilang.

## Development
```bash
cd server && go run ./cmd/youbejam      # backend :8765
cd web && npm run dev                    # Vite :5173, proxy /ws & /api ke :8765
cd server && go test ./...               # test backend
cd web && npm run typecheck              # cek TypeScript
```

## Struktur
- `server/internal/room` — state tunggal + logika queue/playback (satu goroutine)
- `server/internal/hub` — WebSocket clients
- `server/internal/player` — kontrol mpv via JSON IPC
- `server/internal/ytdlp` — search, channel (cari channel, daftar videonya) & metadata
- `server/internal/jumpscare` — daftar gambar dan suara jumpscare di folder host
- `server/internal/audio` — volume (wpctl) & EQ (EasyEffects CLI + preset JSON)
- `web/src` — Vue 3 + TS; `api/protocol.ts` harus sama dengan `room/types.go`

## Catatan
- mpv memutar **tanpa** JS runtime yt-dlp: dengan JS (`--js-runtimes node`) banyak URL stream ditolak 403 saat dibuka mpv/ffmpeg. Kalau video tetap gagal, server mencoba sekali lagi dengan JS runtime, baru kemudian skip. Search/metadata tetap pakai `-js-runtime`.
- Kalau suatu saat banyak video gagal lagi: `yt-dlp -U` (YouTube sering berubah).
- EQ custom ditulis sebagai preset "Yoube Jam Custom" lalu di-load. Volume & EQ berlaku untuk semua suara di OS host. DJ EQ (low/mid/high) hanya musik: isolator lavfi di mpv (crossover 3 band 250 Hz / 2,5 kHz, 48 dB/oktaf, + limiter) yang diubah lewat `af-command`. Boost benar-benar menaikkan band-nya, Kill membisukan band sepenuhnya.
- yt-dlp melanggar ToS YouTube; dipakai untuk keperluan pribadi di LAN.
