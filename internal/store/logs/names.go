package logs

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var reNotLabel = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

// LabelNames turns fields into names of labels for metrics and alerts: user.id becomes user_id. taken
// are names with a meaning of their own.
func LabelNames(fields []string, taken ...string) []string {
	out := make([]string, len(fields))
	for i, field := range fields {
		name := strings.Trim(reNotLabel.ReplaceAllString(strings.TrimPrefix(field, "@"), "_"), "_")
		if name == "" || name[0] >= '0' && name[0] <= '9' || field[0] == '@' || slices.Contains(taken, name) {
			name = strings.TrimSuffix("field_"+name, "_")
		}
		free := name
		for n := 2; slices.Contains(out[:i], free); n++ {
			free = name + "_" + strconv.Itoa(n)
		}
		out[i] = free
	}
	return out
}
