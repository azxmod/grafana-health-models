package db

import "time"

// RecorderFailure is a model the recorder (pkg/features/recorder) can't copy: since when, how many rounds in a row, and the last error.
type RecorderFailure struct {
	Since, At time.Time
	Rounds    int
	Error     string
	// Read: it is the read of the model (not the copy of its history) that fails, so the states the pages show are as
	// of the last good read
	Read bool
	// List: it is the listing of the models that fails (no model is read then); the failure has no model
	List bool
}
