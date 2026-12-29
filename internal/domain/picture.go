package domain

// Neutral is the picture value that changes nothing.
const Neutral = 100

// Picture is how the panel changes colours, in percent of the original.
type Picture struct {
	Brightness int
	Contrast   int
	Gamma      int
	Saturation int
}

// DefaultPicture changes nothing.
func DefaultPicture() Picture {
	return Picture{Brightness: Neutral, Contrast: Neutral, Gamma: Neutral, Saturation: Neutral}
}

// Valid tells whether every value is in its range.
func (p Picture) Valid() bool {
	return p == p.Repaired()
}

// Repaired replaces every value outside its range with Neutral.
func (p Picture) Repaired() Picture {
	within := func(value, low, high int) int {
		if value < low || value > high {
			return Neutral
		}
		return value
	}
	return Picture{
		Brightness: within(p.Brightness, 10, 150),
		Contrast:   within(p.Contrast, 50, 200),
		Gamma:      within(p.Gamma, 50, 250),
		Saturation: within(p.Saturation, 0, 200),
	}
}
