// Package programs describes the programs that Kazami knows by itself: how to recognize them, how to
// read them, and which numbers, graphs and rules they get. A description is a file, there is no code
// for one program. The UI reads the same files.
package programs

import (
	"embed"
	"encoding/json"
	"path"
	"slices"
	"strings"
)

// Type is a description.
type Type struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Kind is the group of services: data or web.
	Kind string `json:"kind"`
	// Scheme and Port are of the address of a program.
	Scheme string `json:"scheme"`
	Port   int    `json:"port"`
	// Images are the last parts of names of images.
	Images []string `json:"images"`
	// Up is the metric that is 1 while the program answers.
	Up      string   `json:"up"`
	Numbers []Number `json:"numbers"`
	Charts  []Chart  `json:"charts"`
	Rules   []Rule   `json:"rules"`
	Logs    Logs     `json:"logs"`
}

// Logs tells about the logs of a program: the usual folder of its files and how to read fields from
// lines of the usual format. The patterns are offered to people, nothing is applied without them.
type Logs struct {
	Folder   string `json:"folder"`
	Patterns []struct {
		Pattern string `json:"pattern"`
		// Example is a line that the pattern fits.
		Example string `json:"example"`
	} `json:"patterns"`
}

// Number is one of the main numbers of a program; the first two are in the list of services.
//
// Queries have places for values: $filter is a list of matchers, $by is a grouping or nothing, and
// $window is the window of rate.
type Number struct {
	Key  string `json:"key"`
	Expr string `json:"expr"`
	// Max is the limit of the number, empty if it has none.
	Max string `json:"max"`
	// Format is count, rate, bytes or percent.
	Format string `json:"format"`
}

// Chart is a graph of the page of a service.
type Chart struct {
	ID     string `json:"id"`
	Series []struct {
		Expr string `json:"expr"`
	} `json:"series"`
	Limit string `json:"limit"`
}

// Rule is an alert rule that fits every program of the type.
type Rule struct {
	Key       string  `json:"key"`
	Expr      string  `json:"expr"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	ForS      int64   `json:"forS"`
	Severity  string  `json:"severity"`
}

//go:embed types/*.json
var files embed.FS

// All lists the types.
var All = load()

func load() []Type {
	var out []Type
	list, err := files.ReadDir("types")
	if err != nil {
		panic(err)
	}
	for _, f := range list {
		raw, err := files.ReadFile("types/" + f.Name())
		if err != nil {
			panic(err)
		}
		var one Type
		if err := json.Unmarshal(raw, &one); err != nil {
			panic(f.Name() + ": " + err.Error())
		}
		out = append(out, one)
	}
	return out
}

// Find returns a type by its id, nil if there is none.
func Find(id string) *Type {
	i := slices.IndexFunc(All, func(t Type) bool { return t.ID == id })
	if i < 0 {
		return nil
	}
	return &All[i]
}

// OfImage recognizes a program by the name of its image, "" if it is not known.
func OfImage(image string) string {
	name, _, _ := strings.Cut(image, "@")
	name, _, _ = strings.Cut(path.Base(name), ":")
	for _, t := range All {
		if slices.Contains(t.Images, name) {
			return t.ID
		}
	}
	return ""
}

// PortOf is the usual port of an address with a scheme, "" if it is not known.
func PortOf(scheme string) string {
	switch scheme {
	case "https":
		return "443"
	case "postgres":
		return "5432"
	case "mysql":
		return "3306"
	case "redis":
		return "6379"
	}
	return "80"
}

// Query puts values into a query.
func Query(expr, filter, by, window string) string {
	return strings.NewReplacer("$filter", filter, "$by", by, "$window", window).Replace(expr)
}
