package icons

import "maps"

// Guesses returns the names an icon is guessed for, by icon.
func Guesses() map[string]string { return maps.Clone(guesses) }
