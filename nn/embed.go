package nn

import _ "embed"

//go:embed model.bin
var modelBin []byte

// Default returns the network that ships with Decoy.
func Default() (*Model, error) { return Load(modelBin) }
