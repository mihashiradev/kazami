package alerting

import "time"

// Line is the line of a log that has raised an alert.
type Line struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Level   string    `json:"level" enum:"error,warn,info,debug"`
	Type    string    `json:"type" enum:"container,system,service,file,cluster"`
	Host    string    `json:"host"`
	Name    string    `json:"name"`
	Project string    `json:"project" description:"Empty if there is none"`
	Text    string    `json:"text"`
}

// Search is the count of lines that has raised an alert.
type Search struct {
	Query    string   `json:"query"`
	Level    []string `json:"level,omitempty"`
	Type     []string `json:"type,omitempty"`
	Host     []string `json:"host,omitempty"`
	Name     []string `json:"name,omitempty"`
	Project  string   `json:"project,omitempty"`
	WindowMs int64    `json:"windowMs"`
}
