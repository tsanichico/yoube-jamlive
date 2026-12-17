package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CustomPreset is the preset Yoube Jam writes when someone moves EQ sliders.
const CustomPreset = "Yoube Jam Custom"

// Freqs are the centre frequencies of the 10-band EQ.
var Freqs = []float64{32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

const MaxGain = 12.0

type EQ struct {
	Binary string // easyeffects binary
	Dir    string // output preset directory
}

func NewEQ(binary, dir string) *EQ {
	if binary == "" {
		binary = "easyeffects"
	}
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "share", "easyeffects", "output")
	}
	return &EQ{Binary: binary, Dir: dir}
}

func (e *EQ) Available() bool {
	if _, err := exec.LookPath(e.Binary); err != nil {
		return false
	}
	st, err := os.Stat(e.Dir)
	return err == nil && st.IsDir()
}

func (e *EQ) cli(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, e.Binary, args...)
	// The CLI only forwards the request to the running instance; it needs no
	// window. offscreen avoids crashes when the desktop env is incomplete.
	cmd.Env = append(os.Environ(), "QT_QPA_PLATFORM=offscreen")
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", fmt.Errorf("easyeffects is not responding (make sure Easy Effects is running)")
	}
	if err != nil {
		return "", fmt.Errorf("easyeffects %s: %v: %s", strings.Join(args, " "), err, lastLine(string(out)))
	}
	return string(out), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Presets lists output preset names.
func (e *EQ) Presets() []string {
	ents, err := os.ReadDir(e.Dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, f := range ents {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".json") {
			names = append(names, strings.TrimSuffix(f.Name(), ".json"))
		}
	}
	sort.Strings(names)
	return names
}

// Current returns the last loaded output preset.
func (e *EQ) Current(ctx context.Context) (string, error) {
	out, err := e.cli(ctx, "-a", "output")
	if err != nil {
		return "", err
	}
	return lastLine(out), nil
}

func (e *EQ) Load(ctx context.Context, name string) error {
	_, err := e.cli(ctx, "-l", name)
	return err
}

func (e *EQ) SetBypass(ctx context.Context, on bool) error {
	arg := "2"
	if on {
		arg = "1"
	}
	_, err := e.cli(ctx, "-b", arg)
	return err
}

// Bands reads the 10-band gains of a preset, if it has a matching equalizer.
func (e *EQ) Bands(name string) ([]float64, bool) {
	b, err := os.ReadFile(filepath.Join(e.Dir, name+".json"))
	if err != nil {
		return nil, false
	}
	var doc struct {
		Output map[string]json.RawMessage `json:"output"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil, false
	}
	for k, raw := range doc.Output {
		if k != "equalizer" && !strings.HasPrefix(k, "equalizer#") {
			continue
		}
		var eq struct {
			NumBands int                        `json:"num-bands"`
			Left     map[string]json.RawMessage `json:"left"`
		}
		if json.Unmarshal(raw, &eq) != nil || eq.NumBands != len(Freqs) {
			return nil, false
		}
		gains := make([]float64, len(Freqs))
		for i := range Freqs {
			var band struct {
				Gain float64 `json:"gain"`
			}
			_ = json.Unmarshal(eq.Left[fmt.Sprintf("band%d", i)], &band)
			gains[i] = band.Gain
		}
		return gains, true
	}
	return nil, false
}

// WriteCustom writes the custom preset with the given gains.
func (e *EQ) WriteCustom(gains []float64) error {
	maxBoost := 0.0
	for _, g := range gains {
		maxBoost = math.Max(maxBoost, g)
	}
	side := map[string]any{}
	for i, f := range Freqs {
		g := 0.0
		if i < len(gains) {
			g = gains[i]
		}
		side[fmt.Sprintf("band%d", i)] = map[string]any{
			"frequency": f,
			"gain":      g,
			"mode":      "RLC (BT)",
			"mute":      false,
			"q":         1.504760237537245,
			"slope":     "x1",
			"solo":      false,
			"type":      "Bell",
			"width":     4.0,
		}
	}
	doc := map[string]any{
		"output": map[string]any{
			"blocklist":     []string{},
			"plugins_order": []string{"equalizer#0"},
			"equalizer#0": map[string]any{
				"balance":        0.0,
				"bypass":         false,
				"input-gain":     -maxBoost, // headroom so boosts don't clip
				"mode":           "IIR",
				"num-bands":      len(Freqs),
				"output-gain":    0.0,
				"pitch-left":     0.0,
				"pitch-right":    0.0,
				"split-channels": false,
				"left":           side,
				"right":          side,
			},
		},
	}
	b, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return err
	}
	path := filepath.Join(e.Dir, CustomPreset+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
