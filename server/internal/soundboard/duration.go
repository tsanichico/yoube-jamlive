package soundboard

import (
	"errors"
	"os"
	"time"
)

var (
	// bitrates in kbit/s, indexed [version class][layer-1][index]
	// version class: 0 = MPEG1, 1 = MPEG2/2.5
	brL1 = [2][16]int{{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0}, {0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0}}
	brL2 = [2][16]int{{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}, {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}}
	brL3 = [2][16]int{{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}, {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}}
	// sample rates by version bits (3 = MPEG1, 2 = MPEG2, 0 = MPEG2.5)
	srMPEG1  = [3]int{44100, 48000, 32000}
	srMPEG2  = [3]int{22050, 24000, 16000}
	srMPEG25 = [3]int{11025, 12000, 8000}
)

// mp3Duration measures an mp3 by walking its frames (so VBR files are exact).
// Pure Go: no ffprobe needed. Files are capped at maxFileSize, so this is cheap.
func mp3Duration(file string) (time.Duration, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	return mp3DurationBytes(b)
}

func mp3DurationBytes(b []byte) (time.Duration, error) {
	i := 0
	// skip ID3v2 tag
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		i = 10 + (int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f))
	}
	var secs float64
	frames := 0
	for i+4 <= len(b) {
		if b[i] != 0xff || b[i+1]&0xe0 != 0xe0 {
			if frames > 0 && frames < 3 { // false start; resync
				frames, secs = 0, 0
			}
			i++
			continue
		}
		ver := int(b[i+1]>>3) & 3   // 3=MPEG1 2=MPEG2 0=MPEG2.5, 1 reserved
		layer := int(b[i+1]>>1) & 3 // 1=III 2=II 3=I
		brIdx := int(b[i+2]>>4) & 15
		srIdx := int(b[i+2]>>2) & 3
		pad := int(b[i+2]>>1) & 1
		if ver == 1 || layer == 0 || srIdx == 3 || brIdx == 0 || brIdx == 15 {
			i++
			continue
		}
		vc := 0
		sr := 0
		switch ver {
		case 3:
			sr = srMPEG1[srIdx]
		case 2:
			vc, sr = 1, srMPEG2[srIdx]
		default:
			vc, sr = 1, srMPEG25[srIdx]
		}
		var kbps, samples, size int
		switch layer {
		case 3: // Layer I
			kbps = brL1[vc][brIdx]
			samples = 384
			size = (12*kbps*1000/sr + pad) * 4
		case 2: // Layer II
			kbps = brL2[vc][brIdx]
			samples = 1152
			size = 144*kbps*1000/sr + pad
		default: // Layer III
			kbps = brL3[vc][brIdx]
			samples = 1152
			if vc == 1 {
				samples = 576
			}
			size = samples/8*kbps*1000/sr + pad
		}
		if size < 4 {
			i++
			continue
		}
		secs += float64(samples) / float64(sr)
		frames++
		i += size
	}
	if frames == 0 {
		return 0, errors.New("invalid mp3")
	}
	return time.Duration(secs * float64(time.Second)), nil
}
