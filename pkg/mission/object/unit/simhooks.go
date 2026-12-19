package unit

import (
	"github.com/google/uuid"
)

// planeUIDGenerator produces aircraft IDs. Production keeps UUIDs; a simulation
// can install a deterministic sequence so plane ordering is reproducible.
var planeUIDGenerator = func() string { return uuid.New().String() }

// SetPlaneUIDGenerator replaces the aircraft ID source and returns a restore
// function. Passing nil restores UUIDs.
func SetPlaneUIDGenerator(fn func() string) (restore func()) {
	old := planeUIDGenerator
	if fn == nil {
		planeUIDGenerator = func() string { return uuid.New().String() }
	} else {
		planeUIDGenerator = fn
	}
	return func() { planeUIDGenerator = old }
}

// NextPlaneUID returns one aircraft ID from the active generator.
func NextPlaneUID() string {
	return planeUIDGenerator()
}
