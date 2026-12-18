// Command youbejam runs the Yoube Jam server: a LAN-only shared YouTube
// player. mpv plays on this machine; everyone on the network controls it
// from a browser.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"youbejam/internal/audio"
	"youbejam/internal/audiofile"
	"youbejam/internal/bpm"
	"youbejam/internal/hub"
	"youbejam/internal/jumpscare"
	"youbejam/internal/lyrics"
	"youbejam/internal/player"
	"youbejam/internal/room"
	"youbejam/internal/soundboard"
	"youbejam/internal/spectrum"
	"youbejam/internal/store"
	"youbejam/internal/viz"
	"youbejam/internal/waveform"
	"youbejam/internal/ytapi"
	"youbejam/internal/ytdlp"
	"youbejam/web"
)

func main() {
	home, _ := os.UserHomeDir()
	var (
		addr        = flag.String("addr", defaultAddr(), "listen address (default 0.0.0.0:8765, or 0.0.0.0:$PORT when the platform sets PORT)")
		tlsCert     = flag.String("tls-cert", "", "TLS certificate file: serve https (browsers only install the app and run its service worker on https or localhost)")
		tlsKey      = flag.String("tls-key", "", "TLS private key file (with -tls-cert)")
		behindProxy = flag.Bool("behind-proxy", false, "a tunnel or reverse proxy (cloudflared, ngrok, nginx, a hosting platform) forwards the traffic: clients are told apart by the proxy's forwarding header and only this laptop (or the host token) is the host")
		origins     = flag.String("origins", os.Getenv("YOUBEJAM_ORIGINS"), "extra hosts allowed to open the WebSocket and read /api (or env YOUBEJAM_ORIGINS), comma separated (e.g. \"jam.example.com\"); the host a request was made to is always allowed")
		ytProxy     = flag.String("yt-proxy", os.Getenv("YOUBEJAM_YT_PROXY"), "proxy URL (or env YOUBEJAM_YT_PROXY, e.g. http://user:pass@host:port or socks5://host:port) that yt-dlp downloads song audio through, never search or song info. YouTube refuses audio downloads from datacenter addresses (HTTP 403); a residential proxy fixes that. Each song is downloaded once and shared by playback, tempo and waveform")
		ytAPIKey    = flag.String("yt-api-key", os.Getenv("YOUTUBE_API_KEY"), "YouTube Data API v3 key (or env YOUTUBE_API_KEY): search and song info go through the official API first, yt-dlp only when it fails or its daily quota is spent. For servers whose address YouTube blocks for yt-dlp")
		headless    = flag.Bool("headless", false, "no host: no mpv and no sound on this machine; the room clock runs here (virtual player) and every guest listens on their own device. For an always-on server (VPS, container)")
		video       = flag.Bool("video", false, "show the video in an mpv window on the host (with crossfade each track change opens a new window)")
		maxHeight   = flag.Int("max-height", 720, "max video height mpv fetches")
		ytdlPath    = flag.String("ytdlp", "", "path to yt-dlp (default: search PATH and ~/.local/bin)")
		jsRuntime   = flag.String("js-runtime", "node", "JS runtime for yt-dlp search/lookup and as playback fallback (empty to skip)")
		sink        = flag.String("sink", "@DEFAULT_AUDIO_SINK@", "wpctl target for volume control")
		eqDir       = flag.String("eq-dir", filepath.Join(home, ".local/share/easyeffects/output"), "EasyEffects output preset directory")
		dataDir     = flag.String("data", filepath.Join(home, ".local/share/youbejam"), "where state is saved")
		token       = flag.String("token", os.Getenv("YOUBEJAM_TOKEN"), "host token (or env YOUBEJAM_TOKEN; default: random)")
		debug       = flag.Bool("debug", false, "verbose logging")
		mpvArgs     = flag.String("mpv-args", "", "extra mpv arguments, space separated (e.g. \"--fs --screen=1\")")
		lyricsOn    = flag.Bool("lyrics", true, "fetch song lyrics from lrclib.net (sends artist, title and duration of the playing song)")
		bpmOn       = flag.Bool("bpm", true, "detect track tempos (needs ffmpeg) to beat-match crossfades")
		soundOn     = flag.Bool("soundboard", true, "soundboard: effects from myinstants.com played on the host (downloads mp3 files; needs pw-play or mpv)")
		vizOn       = flag.Bool("viz", true, "send audio levels (captured from the host output with pw-record) so client backgrounds move with the music")
		waveOn      = flag.Bool("waveform", true, "draw the seek bar from the song's audio (needs ffmpeg)")
		barsOn      = flag.Bool("spectrum", true, "draw the bar visualizer from the song's audio (needs ffmpeg)")
		djOn        = flag.Bool("djeq", true, "DJ EQ: low/mid/high knobs as ffmpeg filters on the mpv decks (music only)")
	)
	flag.Parse()
	if *headless {
		// no host machine: nothing to play, mix, capture or analyse here
		// (spectrum downloads whole songs: off unless asked for. The waveform
		// stays on, the seek bar is flat without it, and so does bpm: guests'
		// devices beat-sync their crossfades with it)
		set := map[string]bool{}
		flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
		*video, *djOn, *vizOn, *soundOn = false, false, false, false
		for name, p := range map[string]*bool{"spectrum": barsOn} {
			if !set[name] {
				*p = false
			}
		}
	}

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	if err := run(log, *addr, *video, *maxHeight, *ytdlPath, *jsRuntime, *sink, *eqDir, *dataDir, *token, strings.Fields(*mpvArgs), *lyricsOn, *bpmOn, *vizOn, *soundOn, *djOn, *waveOn, *barsOn, *tlsCert, *tlsKey, *behindProxy, strings.Split(*origins, ","), *headless, *ytAPIKey, *ytProxy); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// defaultAddr is where to listen without -addr: hosting platforms (Railway,
// Render, Fly) hand the port in $PORT.
func defaultAddr() string {
	if p := os.Getenv("PORT"); p != "" {
		return "0.0.0.0:" + p
	}
	return "0.0.0.0:8765"
}

func findYtdlp(flagPath string) (string, error) {
	if flagPath != "" {
		return flagPath, nil
	}
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, ".local", "bin", "yt-dlp")
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p, nil
	}
	return "", errors.New("yt-dlp not found; install it or pass -ytdlp")
}

func run(log *slog.Logger, addr string, video bool, maxHeight int, ytdlFlag, jsRuntime, sink, eqDir, dataDir, token string, mpvArgs []string, lyricsOn, bpmOn, vizOn, soundOn, djOn, waveOn, barsOn bool, tlsCert, tlsKey string, behindProxy bool, origins []string, headless bool, ytAPIKey, ytProxy string) error {
	ytdlPath, err := findYtdlp(ytdlFlag)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("mpv"); err != nil && !headless {
		return errors.New("mpv tidak ditemukan (pakai -headless untuk server tanpa suara)")
	}
	tokenGiven := token != ""
	if token == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		token = hex.EncodeToString(b)
	}
	st, err := store.New(dataDir)
	if err != nil {
		return err
	}

	// Bind before starting mpv so a busy port doesn't leave mpv behind.
	if (tlsCert == "") != (tlsKey == "") {
		return errors.New("-tls-cert dan -tls-key harus dipakai bersama")
	}
	scheme := "http"
	if tlsCert != "" {
		scheme = "https"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%w (port dipakai program lain? coba -addr 0.0.0.0:8766)", err)
	}
	defer ln.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	_, port, _ := net.SplitHostPort(addr)
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		runtimeDir = os.TempDir()
	}
	format := fmt.Sprintf("bv*[height<=%d]+ba/b[height<=%d]/b", maxHeight, maxHeight)
	if !video {
		format = "ba/b"
	}
	// Two mpv decks: one plays, the other preloads the next item so the two
	// can be crossfaded.
	var decks [2]player.Deck
	for i := range decks {
		if headless {
			decks[i] = player.NewVirtual()
			continue
		}
		decks[i] = player.New(player.Options{
			Socket:     filepath.Join(runtimeDir, fmt.Sprintf("youbejam-mpv-%s-%c.sock", port, 'a'+i)),
			Video:      video,
			Standby:    i > 0,
			YtdlPath:   ytdlPath,
			YtdlFormat: format,
			// Playback without a JS runtime: yt-dlp then picks clients whose
			// stream URLs mpv/ffmpeg can open directly (with JS, many give 403).
			JSRuntime: "",
			ExtraArgs: mpvArgs,
			DJEQ:      djOn,
			Logger:    log.With("deck", i),
		})
	}

	yt := ytdlp.New(ytdlPath, jsRuntime)
	if ytAPIKey != "" {
		yt.SetAPI(ytapi.New(ytAPIKey, log))
		log.Info("search and song info use the YouTube Data API first, yt-dlp as fallback")
	}
	var bpmSvc *bpm.Service
	// audio files for guests who listen on their own device (any song, even
	// when YouTube refuses to embed it)
	audioSvc := audiofile.NewService(ctx, yt.Path, filepath.Join(dataDir, "audio"), log)
	if err := yt.SetDownloadProxy(ytProxy); err != nil {
		return fmt.Errorf("-yt-proxy: %w", err)
	}
	proxied := ytProxy != ""
	audioSvc.SetProxy(ytProxy)
	// a song whose file is already here is analysed from the file: no second
	// download, and it works where YouTube blocks this server's downloads
	audioSource := func(ctx context.Context, videoID string) (io.ReadCloser, error) {
		if f, ok := audioSvc.Open(videoID); ok {
			return f, nil
		}
		if proxied {
			// paid traffic: download the song once, for everyone who needs it
			if _, err := audioSvc.Get(ctx, videoID, 0); err != nil {
				return nil, err
			}
			if f, ok := audioSvc.Open(videoID); ok {
				return f, nil
			}
		}
		return yt.AudioStream(ctx, videoID)
	}

	if bpmOn {
		if ff, err := exec.LookPath("ffmpeg"); err == nil {
			// two workers: analysis is CPU-light and runs behind queue adds
			bpmSvc = bpm.NewService(ctx, ff, audioSource, 2, log)
		} else {
			log.Warn("ffmpeg not found, BPM sync is off")
		}
	}

	var waveSvc *waveform.Service
	if waveOn {
		if ff, err := exec.LookPath("ffmpeg"); err == nil {
			waveSvc = waveform.NewService(ctx, ff, audioSource, filepath.Join(dataDir, "waveform"), log)
		} else {
			log.Warn("ffmpeg not found, waveform is off")
		}
	}

	var specSvc *spectrum.Service
	if barsOn {
		if ff, err := exec.LookPath("ffmpeg"); err == nil {
			specSvc = spectrum.NewService(ctx, ff, yt.AudioStream, filepath.Join(dataDir, "spectrum"), log)
		} else {
			log.Warn("ffmpeg not found, bar visualizer is off")
		}
	}

	var sb *soundboard.Client
	var soundFn func(context.Context, string) error
	var soundStop func()
	if soundOn {
		if sp, err := soundboard.NewPlayer(log); err == nil {
			sb = soundboard.New(filepath.Join(dataDir, "sounds"))
			soundFn = func(ctx context.Context, p string) error {
				ep := sp.Epoch() // a Stop during the download cancels this press
				fctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				f, err := sb.File(fctx, p)
				if err != nil {
					return err
				}
				return sp.PlayAt(ctx, f, ep)
			}
			soundStop = func() { sp.StopAll() }
		} else {
			soundOn = false
			log.Warn("soundboard is off", "err", err)
		}
	}

	// images and sounds the host drops here make up a jumpscare
	scareDir := filepath.Join(dataDir, "jumpscare")
	if err := os.MkdirAll(scareDir, 0o700); err != nil {
		return err
	}

	// Lyrics: a room-wide manual choice per video lives in lyrics.json.
	var lyr *lyrics.Client
	var lyricsSet func(context.Context, string, string, int, float64) (string, error)
	var lyricsOffset func(context.Context, string, string, string, float64, int, float64) (float64, error)
	if lyricsOn {
		lyr = lyrics.New()
		if err := lyr.SetStore(filepath.Join(dataDir, "lyrics.json")); err != nil {
			log.Warn("lyrics: saved lyric choices could not be read", "err", err)
		}
		lyricsSet = func(ctx context.Context, videoID, mode string, id int, dur float64) (string, error) {
			res, err := lyr.Set(ctx, videoID, mode, id, dur)
			if err != nil {
				return "", err
			}
			switch mode {
			case lyrics.ModePick:
				return res.Artist + " – " + res.Track, nil
			case lyrics.ModeNone:
				return "no lyrics", nil
			}
			return "automatic", nil
		}
		lyricsOffset = lyr.SetOffset
	}

	rm := room.New(ctx, room.Config{
		Players:          decks,
		Headless:         headless,
		Video:            video,
		Yt:               yt,
		BPM:              bpmSvc,
		Volume:           audio.NewVolume(sink),
		EQ:               audio.NewEQ("easyeffects", eqDir),
		DJ:               djOn,
		Store:            st,
		Log:              log,
		RetryLoadOptions: retryOpts(jsRuntime),
		Sound:            soundFn,
		SoundStop:        soundStop,
		JumpscareImage:   func(name string) bool { return jumpscare.Valid(scareDir, name) },
		JumpscareSound:   func(name string) bool { return jumpscare.ValidSound(scareDir, name) },
		LyricsSet:        lyricsSet,
		LyricsOffset:     lyricsOffset,
		Build:            web.BuildID(),
	})
	h := hub.New(rm, token, log)
	h.SetProxy(behindProxy)
	h.SetOrigins(slices.DeleteFunc(origins, func(o string) bool { return strings.TrimSpace(o) == "" }))
	rm.SetBroadcaster(h)

	for _, d := range decks {
		go d.Run(ctx)
	}
	go rm.Run()

	if vizOn {
		if pw, err := exec.LookPath("pw-record"); err == nil {
			// capture only while something plays and someone is connected
			vs := viz.New(pw, func() bool { return rm.Playing() && h.Clients() > 0 }, h.BroadcastViz, log)
			go vs.Run(ctx)
		} else {
			vizOn = false
			log.Warn("pw-record not found, visualizer is off")
		}
	}

	mux := http.NewServeMux()
	mux.Handle("/ws", h)
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		urls := lanURLs(scheme, port)
		if headless {
			urls = []string{} // a server in a data center: its private addresses help nobody
		}
		info := map[string]any{"urls": urls, "lyrics": lyricsOn, "viz": vizOn, "soundboard": soundOn, "spectrum": specSvc != nil}
		if h.IsHost(r) {
			info["hostToken"] = token
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(info)
	})
	mux.HandleFunc("/api/jumpscares", func(w http.ResponseWriter, r *http.Request) {
		if !h.IsHost(r) {
			http.Error(w, "host only", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"dir": scareDir, "images": jumpscare.List(scareDir), "sounds": jumpscare.Sounds(scareDir)})
	})
	// Open to every client: the targets are the ones who have to load it.
	mux.HandleFunc("GET /api/jumpscare/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !jumpscare.Valid(scareDir, name) && !jumpscare.ValidSound(scareDir, name) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(scareDir, name))
	})
	if soundOn {
		mux.HandleFunc("/api/sounds", func(w http.ResponseWriter, r *http.Request) {
			list, err := sb.List(r.Context(), r.URL.Query().Get("q"))
			if err != nil {
				log.Warn("sounds", "err", err)
				http.Error(w, "could not fetch the sound list", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(list)
		})
	}
	if lyricsOn {
		mux.HandleFunc("/api/lyrics", func(w http.ResponseWriter, r *http.Request) {
			// Metadata comes from room state, never from the client, so nobody
			// can poison the cache or steer what the host sends to LRCLIB.
			it, ok := rm.CurrentItem()
			if !ok {
				http.Error(w, "no song playing", http.StatusNotFound)
				return
			}
			if id := r.URL.Query().Get("videoId"); id != "" && id != it.VideoID {
				http.Error(w, "the song has changed", http.StatusConflict)
				return
			}
			res := lyr.Lookup(r.Context(), it.VideoID, it.Title, it.Channel, it.Duration)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(struct {
				VideoID string `json:"videoId"`
				lyrics.Result
			}{it.VideoID, res})
		})
		// Free-text LRCLIB search for picking lyrics by hand. The query is the
		// only client input that reaches LRCLIB: capped, one per second per IP,
		// and always to the fixed LRCLIB host. Picking sends only a record id.
		searchGate := newIPGate(time.Second)
		mux.HandleFunc("/api/lyrics/search", func(w http.ResponseWriter, r *http.Request) {
			it, ok := rm.CurrentItem()
			if !ok {
				http.Error(w, "no song playing", http.StatusNotFound)
				return
			}
			if id := r.URL.Query().Get("videoId"); id != "" && id != it.VideoID {
				http.Error(w, "the song has changed", http.StatusConflict)
				return
			}
			q := r.URL.Query().Get("q")
			if len([]rune(q)) > lyrics.MaxQueryRunes {
				http.Error(w, "search text is too long", http.StatusBadRequest)
				return
			}
			if !searchGate.allow(h.ClientIP(r)) {
				http.Error(w, "terlalu cepat", http.StatusTooManyRequests)
				return
			}
			query, results, err := lyr.Search(r.Context(), q, it.Title, it.Channel, it.Duration)
			if err != nil {
				log.Warn("lyrics search", "err", err)
				http.Error(w, "could not search LRCLIB", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]any{"videoId": it.VideoID, "query": query, "results": results})
		})
	}
	// Direct stream URL for clients whose YouTube IFrame refuses to embed the
	// current video (error 101/150). Same rule as lyrics: the video comes from
	// room state, so the client cannot make the host resolve arbitrary ids.
	mux.HandleFunc("/api/videourl", func(w http.ResponseWriter, r *http.Request) {
		it, ok := rm.CurrentItem()
		if !ok {
			http.Error(w, "no song playing", http.StatusNotFound)
			return
		}
		if id := r.URL.Query().Get("id"); id != "" && id != it.VideoID {
			http.Error(w, "the song has changed", http.StatusConflict)
			return
		}
		u, err := yt.VideoURL(r.Context(), it.VideoID)
		if err != nil {
			log.Warn("videourl", "id", it.VideoID, "err", err)
			http.Error(w, "could not get the video URL", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(struct {
			VideoID string `json:"videoId"`
			URL     string `json:"url"`
		}{it.VideoID, u})
	})
	// The song's audio as a file, for "Dengar di sini" when the YouTube IFrame
	// can not play it (embedding off, or the device cannot reach YouTube). The
	// video comes from room state, like lyrics: the client cannot make the host
	// fetch arbitrary ids. Blocks until the file is ready; Range works (seek).
	mux.HandleFunc("/api/audio", func(w http.ResponseWriter, r *http.Request) {
		it, ok := rm.UpcomingItem(r.URL.Query().Get("videoId"))
		if !ok {
			http.Error(w, "lagu sudah berganti", http.StatusConflict)
			return
		}
		path, err := audioSvc.Get(r.Context(), it.VideoID, it.Duration)
		if err != nil {
			if r.Context().Err() == nil {
				log.Warn("audio", "id", it.VideoID, "err", err)
			}
			http.Error(w, "audio tidak tersedia", http.StatusBadGateway)
			return
		}
		// the next song is likely wanted soon: have it ready
		if nx, ok := rm.NextItem(); ok && nx.VideoID != it.VideoID {
			audioSvc.Prefetch(nx.VideoID, nx.Duration)
		}
		f, err := os.Open(path)
		if err != nil {
			http.Error(w, "audio tidak tersedia", http.StatusBadGateway)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			http.Error(w, "audio tidak tersedia", http.StatusBadGateway)
			return
		}
		ct := "audio/mp4"
		switch filepath.Ext(path) {
		case ".webm":
			ct = "audio/webm"
		case ".opus", ".ogg":
			ct = "audio/ogg"
		case ".mp3":
			ct = "audio/mpeg"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "private, max-age=600")
		http.ServeContent(w, r, "", fi.ModTime(), f)
	})
	// Loudness shape for the seek bar, of the playing song or the next one
	// (fetched early). The video comes from room state, like lyrics.
	mux.HandleFunc("/api/waveform", func(w http.ResponseWriter, r *http.Request) {
		if waveSvc == nil {
			http.Error(w, "waveform is off", http.StatusNotFound)
			return
		}
		it, ok := rm.UpcomingItem(r.URL.Query().Get("videoId"))
		if !ok {
			http.Error(w, "the song has changed", http.StatusConflict)
			return
		}
		peaks, err := waveSvc.Get(r.Context(), it.VideoID, it.Duration)
		if err != nil {
			http.Error(w, "waveform is unavailable", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"videoId": it.VideoID, "peaks": peaks})
	})
	// Bar levels of the whole song for the visualizer under the video, in the
	// layout spectrum.Encode documents (binary, no JSON). Same rules as the
	// waveform: the playing song or the next one, taken from room state.
	mux.HandleFunc("/api/spectrum", func(w http.ResponseWriter, r *http.Request) {
		if specSvc == nil {
			http.Error(w, "spectrum is off", http.StatusNotFound)
			return
		}
		it, ok := rm.UpcomingItem(r.URL.Query().Get("videoId"))
		if !ok {
			http.Error(w, "the song has changed", http.StatusConflict)
			return
		}
		data, err := specSvc.Get(r.Context(), it.VideoID, it.Duration)
		if err != nil {
			http.Error(w, "spectrum is unavailable", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.Handle("/", spa(web.FS()))

	srv := &http.Server{Addr: addr, Handler: withCORS(mux, h), ReadHeaderTimeout: 10 * time.Second}
	fmt.Println()
	fmt.Println("  Yoube Jam jalan!")
	if headless {
		fmt.Println("  Headless: tidak ada suara di sini, setiap tamu mendengar di perangkatnya.")
	}
	if headless {
		// no LAN to point at, and a token that came from the environment stays out of the log
		if tokenGiven {
			fmt.Println("  Admin: buka /?token=<token dari -token atau YOUBEJAM_TOKEN>")
		} else {
			fmt.Printf("  Admin: buka /?token=%s\n", token)
		}
	} else {
		for _, u := range lanURLs(scheme, port) {
			fmt.Printf("  Buka di HP:   %s\n", u)
		}
		fmt.Printf("  Host (laptop ini): %s://localhost:%s\n", scheme, port)
		if urls := lanURLs(scheme, port); len(urls) > 0 {
			fmt.Printf("  Host dari device lain: %s/?token=%s\n", urls[0], token)
		}
	}
	fmt.Println()

	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	if tlsCert != "" {
		err = srv.ServeTLS(ln, tlsCert, tlsKey)
	} else {
		err = srv.Serve(ln)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	time.Sleep(200 * time.Millisecond) // let the room save state
	return nil
}

// spa serves static files and falls back to index.html for unknown paths.
func spa(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(fsys, p); err == nil {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else if p == "sw.js" || p == "manifest.webmanifest" {
					// the browser must see a new service worker / manifest at once
					w.Header().Set("Cache-Control", "no-cache")
					if p == "manifest.webmanifest" {
						w.Header().Set("Content-Type", "application/manifest+json")
					}
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}

// lanURLs lists http URLs for this machine's private IPv4 addresses.
func lanURLs(scheme, port string) []string {
	var out []string
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := ifc.Name
		if strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") ||
			strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			out = append(out, fmt.Sprintf("%s://%s:%s", scheme, ip, port))
		}
	}
	return out
}

func retryOpts(jsRuntime string) string {
	if jsRuntime == "" {
		return ""
	}
	return "ytdl-raw-options-append=js-runtimes=" + jsRuntime
}

// withCORS lets pages served from the hosts listed with -origins (the app on a
// CDN) read /api responses. Other origins get no CORS headers, so a browser
// keeps their scripts from reading anything. Requests carry no cookies.
func withCORS(next http.Handler, h *hub.Hub) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && strings.HasPrefix(r.URL.Path, "/api/") && h.OriginAllowed(o) {
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Origin", o)
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ipGate lets one request per gap through for each client IP.
type ipGate struct {
	gap  time.Duration
	mu   sync.Mutex
	last map[string]time.Time
}

func newIPGate(gap time.Duration) *ipGate {
	return &ipGate{gap: gap, last: map[string]time.Time{}}
}

func (g *ipGate) allow(ip string) bool {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if now.Sub(g.last[ip]) < g.gap {
		return false
	}
	for k, t := range g.last {
		if now.Sub(t) >= g.gap {
			delete(g.last, k)
		}
	}
	g.last[ip] = now
	return true
}
