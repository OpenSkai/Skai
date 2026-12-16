package process

import "time"

// Stage identifies one authorized operation in a built-in program.
// Input binds a resumed step to the same candidate, arguments and evidence.
type Stage struct {
	Time                    time.Time
	Name, Kind, Input, Path string
	Before, After, Success  string
}
type Receipt struct {
	Stage   Stage
	Outcome Outcome
}
type Pipeline struct {
	Branch bool `json:",omitempty"`
	Next   Stage
	Done   []Receipt
}
