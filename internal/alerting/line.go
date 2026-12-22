package alerting

import "time"

// Line is the line of a log that has raised an alert.
type Line struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Level   string    `json:"level" enum:"error,warn,info,debug"`
	Type    string    `json:"type" enum:"container,system,service"`
	Host    string    `json:"host"`
	Name    string    `json:"name"`
	Project string    `json:"project" description:"Empty if there is none"`
	Text    string    `json:"text"`
}
