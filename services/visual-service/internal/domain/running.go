package domain

import "time"

// UnitRunningError says a part is being written by an AI command that is still
// running, and which command holds it, so the Creator can stop that command.
// It matches ErrUnitRunning under errors.Is. See ADR-0058.
type UnitRunningError struct {
	// Scope is the desk that holds the part: concept, plan, sequence or storyboard.
	Scope string
	// Key is the part's key inside the desk.
	Key string
	// RunID is the AI run the command belongs to; empty when it runs outside a run.
	RunID string
	// StartedAt is when the command took the part.
	StartedAt time.Time
}

func (e *UnitRunningError) Error() string { return ErrUnitRunning.Error() }

// Is makes errors.Is(err, ErrUnitRunning) hold for a UnitRunningError.
func (e *UnitRunningError) Is(target error) bool { return target == ErrUnitRunning }
