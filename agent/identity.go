package agent

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"

	"github.com/oklog/ulid/v2"

	"github.com/mihashiradev/kazami/agent/logs"
	"github.com/mihashiradev/kazami/internal/platform/id"
)

// identity is the file with the id of the host.
type identity struct {
	ID      string `json:"id"`
	Machine string `json:"machine"`
}

// hostID returns the id of the host. It is kept in a file, so a host may change its name. If the
// file is lost, the same machine gets the same id again. A copy of the whole disk gets a new one:
// systems make a new machine id for a copy.
func hostID(path, machine, hostname string) (string, error) {
	var known identity
	raw, err := os.ReadFile(path) //nolint:gosec // our own file
	if err == nil && json.Unmarshal(raw, &known) == nil {
		if _, err := ulid.ParseStrict(known.ID); err == nil && (known.Machine == machine || machine == "") {
			return known.ID, nil
		}
	}
	next := identity{ID: id.New(), Machine: machine}
	if machine != "" {
		sum := sha256.Sum256([]byte("kazami-agent\n" + machine + "\n" + hostname))
		next.ID = ulid.ULID(sum[:16]).String()
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return next.ID, err // what cannot be read is not overwritten
	}
	if raw, err = json.Marshal(next); err != nil {
		return next.ID, err
	}
	return next.ID, logs.WriteFile(path, raw)
}
