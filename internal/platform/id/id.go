// Package id makes identifiers that sort by creation time.
package id

import (
	"bufio"
	"crypto/rand"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

// ulid.Make takes its randomness from the clock: two programs that start at the same moment
// would make the same ids.
var (
	mu     sync.Mutex
	source = ulid.Monotonic(bufio.NewReader(rand.Reader), 0)
)

// New returns a ULID. Within one process every next id is greater than the previous one.
func New() string {
	mu.Lock()
	defer mu.Unlock()
	return ulid.MustNew(ulid.Timestamp(time.Now()), source).String()
}

// Max is greater than any id.
const Max = "~"
