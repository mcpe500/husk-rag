package engine

import "fmt"

// DimMismatchError is returned when a precomputed query vector has the wrong length.
type DimMismatchError struct {
	Got  int
	Want int
}

func (e *DimMismatchError) Error() string {
	return fmt.Sprintf("vector dimension mismatch: got %d, want %d", e.Got, e.Want)
}
