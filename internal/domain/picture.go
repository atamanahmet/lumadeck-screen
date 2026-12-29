package domain

// Neutral is the picture value that changes nothing.
const Neutral = 100

// Fit is how an animation is scaled to the panel.
type Fit string

// The values of Fit.
const (
	// FitInside keeps the shape and adds black bars.
	FitInside Fit = "fit"
	// FitFill keeps the shape and crops.
	FitFill    Fit = "fill"
	FitStretch Fit = "stretch"
)

// Picture is how the panel shows pictures. The colour values are in percent of the original.
type Picture struct {
	Brightness int
	Contrast   int
	Gamma      int
	Saturation int
	// Fit is used by animations only.
	Fit Fit
}

// DefaultPicture keeps the colours and the shape.
func DefaultPicture() Picture {
	return Picture{Brightness: Neutral, Contrast: Neutral, Gamma: Neutral, Saturation: Neutral, Fit: FitInside}
}

// ChangesColours tells whether any colour value differs from Neutral.
func (p Picture) ChangesColours() bool {
	p.Fit = FitInside
	return p != DefaultPicture()
}

// Valid tells whether every value is in its range.
func (p Picture) Valid() bool {
	return p == p.Repaired()
}

// Repaired replaces every value outside its range with the default.
func (p Picture) Repaired() Picture {
	within := func(value, low, high int) int {
		if value < low || value > high {
			return Neutral
		}
		return value
	}
	if p.Fit != FitFill && p.Fit != FitStretch {
		p.Fit = FitInside
	}
	return Picture{
		Fit:        p.Fit,
		Brightness: within(p.Brightness, 10, 150),
		Contrast:   within(p.Contrast, 50, 200),
		Gamma:      within(p.Gamma, 50, 250),
		Saturation: within(p.Saturation, 0, 200),
	}
}
