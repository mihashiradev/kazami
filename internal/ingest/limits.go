package ingest

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	// A decoded request takes much more memory than its bytes: an empty point is two bytes in a
	// request and a hundred in memory. So the hub counts the parts of a request before decoding.
	maxParts = 1_000_000
	minParts = 100_000
	// partMemory is what a part takes in memory after decoding and translation, roughly.
	partMemory = 256
	// maxDepth is how deep values may be nested. Decoders call themselves for every level.
	maxDepth = 64
	// maxBuckets is the limit for a histogram or a summary.
	maxBuckets = 500
	// maxReport limits the report of an agent: a thousand containers take about 500 KB.
	maxReport = 8 << 20
	// maxQuestion is for a question about actions with the text of an error.
	maxQuestion = 64 << 10
)

var (
	errTooManyParts = fmt.Errorf("%w: too many points, labels or lines in one request, send smaller ones", errTooLarge)
	errDepth        = errors.New("the values are nested too deep")
)

// shape tells which fields of a message are messages too, by their numbers.
type shape [16]*shape

func shapes(fields map[int]*shape) *shape {
	var s shape
	for n, sub := range fields {
		s[n] = sub
	}
	return &s
}

var (
	leaf     = &shape{}
	anyValue = func() *shape {
		value := &shape{}
		pair := shapes(map[int]*shape{2: value})
		value[5] = shapes(map[int]*shape{1: value}) // a list
		value[6] = shapes(map[int]*shape{1: pair})  // a map
		return value
	}()
	keyValue = shapes(map[int]*shape{2: anyValue})
	resource = shapes(map[int]*shape{1: keyValue, 3: leaf})
	scope    = shapes(map[int]*shape{3: keyValue})
	exemplar = shapes(map[int]*shape{7: keyValue})

	metricsShape = func() *shape {
		points := func(point map[int]*shape) *shape { return shapes(map[int]*shape{1: shapes(point)}) }
		numbers := points(map[int]*shape{5: exemplar, 7: keyValue})
		metric := shapes(map[int]*shape{
			5: numbers, 7: numbers, 9: points(map[int]*shape{8: exemplar, 9: keyValue}),
			10: points(map[int]*shape{1: keyValue, 8: leaf, 9: leaf, 11: exemplar}),
			11: points(map[int]*shape{6: leaf, 7: keyValue}), 12: keyValue,
		})
		return shapes(map[int]*shape{1: shapes(map[int]*shape{1: resource, 2: shapes(map[int]*shape{1: scope, 2: metric})})})
	}()
	logsShape = func() *shape {
		record := shapes(map[int]*shape{5: anyValue, 6: keyValue})
		return shapes(map[int]*shape{1: shapes(map[int]*shape{1: resource, 2: shapes(map[int]*shape{1: scope, 2: record})})})
	}()
	tracesShape = func() *shape {
		event, link := shapes(map[int]*shape{3: keyValue}), shapes(map[int]*shape{4: keyValue})
		span := shapes(map[int]*shape{9: keyValue, 11: event, 13: link, 15: leaf})
		return shapes(map[int]*shape{1: shapes(map[int]*shape{1: resource, 2: shapes(map[int]*shape{1: scope, 2: span})})})
	}()
	remoteShape = func() *shape {
		histogram := shapes(map[int]*shape{8: leaf, 11: leaf})
		return shapes(map[int]*shape{1: shapes(map[int]*shape{1: leaf, 2: leaf, 3: shapes(map[int]*shape{1: leaf}), 4: histogram}), 3: leaf})
	}()
	clusterShape = shapes(map[int]*shape{4: leaf, 5: shapes(map[int]*shape{11: leaf, 14: leaf}), 9: leaf, 10: leaf})
	reportShape  = shapes(map[int]*shape{5: leaf, 6: shapes(map[int]*shape{15: leaf}), 7: shapes(map[int]*shape{6: leaf}), 8: leaf, 10: leaf})
)

// checkProto counts the messages inside of a message and refuses too many of them.
func checkProto(raw []byte, of *shape, limit int) error {
	left := limit
	return walk(raw, of, &left, maxDepth)
}

func walk(raw []byte, of *shape, left *int, depth int) error {
	if depth == 0 {
		return errDepth
	}
	for len(raw) > 0 {
		number, kind, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return protowire.ParseError(n)
		}
		raw = raw[n:]
		if kind != protowire.BytesType || int(number) >= len(of) || of[number] == nil {
			if n = protowire.ConsumeFieldValue(number, kind, raw); n < 0 {
				return protowire.ParseError(n)
			}
			raw = raw[n:]
			continue
		}
		inner, n := protowire.ConsumeBytes(raw)
		if n < 0 {
			return protowire.ParseError(n)
		}
		raw = raw[n:]
		if *left--; *left < 0 {
			return errTooManyParts
		}
		if of[number] != leaf {
			if err := walk(inner, of[number], left, depth-1); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkJSON does the same with JSON: it counts objects and lists.
func checkJSON(raw []byte, limit int) error {
	depth, parts, text := 0, 0, false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case text && c == '\\':
			i++
		case c == '"':
			text = !text
		case text:
		case c == '{' || c == '[':
			parts++
			// Every level of a message is two levels of JSON: a list and an object in it.
			if depth++; depth > 2*maxDepth {
				return errDepth
			}
			if parts > limit {
				return errTooManyParts
			}
		case c == '}' || c == ']':
			depth--
		}
	}
	return nil
}

// budget divides the memory of the hub between requests that are unpacked at the same time.
func budget(memory int64) (slots, parts int) {
	slots, parts = 16, maxParts
	if memory > 0 {
		slots = min(slots, max(2, int(memory/2/(maxParts*partMemory))))
		parts = min(parts, max(minParts, int(memory/2/int64(slots)/partMemory)))
	}
	return slots, parts
}
