// Package id makes identifiers that sort by creation time.
package id

import (
	"github.com/oklog/ulid/v2"
)

// New returns a ULID. Within one process every next id is greater than the previous one.
func New() string { return ulid.Make().String() }

// Max is greater than any id.
const Max = "~"
