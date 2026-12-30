package sound

import "math"

// Builtin makes one of the built-in sounds, or returns nil. They are computed
// instead of recorded, so they add nothing to the download.
func Builtin(name string) *Clip {
	switch name {
	case "chime": // two rising notes
		return mix(0.9, note(0, 880, 0.9, 6, soft), note(0.12, 1318.5, 1.0, 5, soft))
	case "bell":
		return mix(0.9, note(0, 660, 1.6, 3, metal))
	case "alarm": // four quick beeps in two pitches
		return mix(0.75, beep(0, 880, 0.14), beep(0.17, 1175, 0.14), beep(0.34, 880, 0.14), beep(0.51, 1175, 0.14))
	case "horn":
		return mix(0.85, brass(0, 196, 0.75), brass(0, 246.9, 0.75))
	case "tick":
		return mix(0.8, note(0, 1800, 0.06, 70, soft))
	case "success": // C, E, G, C
		return mix(0.85, note(0, 523.3, 0.5, 8, soft), note(0.09, 659.3, 0.5, 8, soft), note(0.18, 784, 0.5, 8, soft), note(0.27, 1046.5, 0.9, 5, soft))
	}
	return nil
}

type tone struct {
	at, length float64
	wave       func(t float64) float64
}

// partial is one overtone: pitch and loudness relative to the note, and how
// much faster it fades.
type partial struct{ ratio, level, fade float64 }

var (
	soft  = []partial{{1, 1, 1}, {2, 0.25, 1.5}, {3, 0.1, 2}}
	metal = []partial{{0.5, 0.35, 0.7}, {1, 1, 1}, {1.19, 0.4, 1.3}, {1.5, 0.3, 1.6}, {2, 0.5, 1.9}, {2.74, 0.25, 2.6}, {3.76, 0.15, 3.5}}
)

func note(at, hz, length, fade float64, partials []partial) tone {
	return tone{at, length, func(t float64) float64 {
		v := 0.0
		for _, p := range partials {
			v += p.level * math.Exp(-fade*p.fade*t) * math.Sin(2*math.Pi*hz*p.ratio*t)
		}
		return v
	}}
}

func beep(at, hz, length float64) tone {
	return tone{at, length, func(t float64) float64 {
		return math.Sin(2*math.Pi*hz*t) + math.Sin(2*math.Pi*hz*3*t)/3 + math.Sin(2*math.Pi*hz*5*t)/5
	}}
}

func brass(at, hz, length float64) tone {
	return tone{at, length, func(t float64) float64 {
		v, bright := 0.0, math.Min(1, t/0.08)
		for n := 1.0; n <= 9; n++ {
			v += math.Pow(0.55+0.25*bright, n-1) * math.Sin(2*math.Pi*hz*n*t)
		}
		return v
	}}
}

// mix adds the tones and scales the loudest moment to peak.
func mix(peak float64, tones ...tone) *Clip {
	end := 0.0
	for _, v := range tones {
		end = max(end, v.at+v.length)
	}
	sum := make([]float64, int(end*Rate))
	top := 0.0
	for _, v := range tones {
		n := int(v.length * Rate)
		for i := 0; i < n && int(v.at*Rate)+i < len(sum); i++ {
			t := float64(i) / Rate
			// Without a short fade at both ends a sound clicks.
			edge := min(1, t/0.004, (v.length-t)/0.02)
			sum[int(v.at*Rate)+i] += edge * v.wave(t)
		}
	}
	for _, v := range sum {
		top = max(top, math.Abs(v))
	}
	c := &Clip{samples: make([]float32, 2*len(sum))}
	for i, v := range sum {
		s := float32(v / top * peak)
		c.samples[2*i], c.samples[2*i+1] = s, s
	}
	return c
}
