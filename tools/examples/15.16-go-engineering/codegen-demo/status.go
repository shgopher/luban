package strdemo

//go:generate go tool stringer -type=Status

type Status int

const (
	StatusPending Status = iota
	StatusRunning
	StatusDone
)
