package domain

import "time"

// Animation is one installed animation.
type Animation struct {
	Name     string
	Size     int64
	Frames   int
	Duration time.Duration
}

// Selection is what the user picked. It is kept over a restart.
type Selection struct {
	Mode      Mode
	Animation string
	Picture   Picture
}
