package kube

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const (
	pageSize = 250
	// watchFor is after what time the cluster ends a watch by itself. It is started again at once.
	watchFor = 5 * time.Minute
)

// table is a copy of all objects of one kind that the cluster keeps fresh.
type table[T object] struct {
	client *Client
	path   string
	query  url.Values
	// changed is called after every change, with what was and what is now. One of them may be nil.
	changed func(old, now *T)

	mu     sync.Mutex
	items  map[string]T
	synced bool
}

func newTable[T object](c *Client, path string, query url.Values) *table[T] {
	return &table[T]{client: c, path: path, query: query, changed: func(*T, *T) {}, items: map[string]T{}}
}

// all returns the objects and whether they have been read.
func (t *table[T]) all() (map[string]T, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return maps.Clone(t.items), t.synced
}

func (t *table[T]) clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.items, t.synced = map[string]T{}, false
}

// follow reads the list and all changes after it until the connection breaks. ready is called when the
// list is there.
func (t *table[T]) follow(ctx context.Context, ready func()) error {
	for first := true; ; first = false {
		version, err := t.list(ctx)
		if err != nil {
			return err
		}
		if first {
			ready()
		}
		for err == nil {
			version, err = t.watch(ctx, version)
		}
		if !errors.Is(err, errGone) {
			return err
		}
	}
}

func (t *table[T]) with(more ...string) url.Values {
	q := maps.Clone(t.query)
	if q == nil {
		q = url.Values{}
	}
	for i := 1; i < len(more); i += 2 {
		if more[i] != "" {
			q.Set(more[i-1], more[i])
		}
	}
	return q
}

func (t *table[T]) list(ctx context.Context) (version string, err error) {
	next, token := map[string]T{}, ""
	for {
		var page struct {
			Metadata struct{ ResourceVersion, Continue string }
			Items    []T
		}
		if err := t.client.json(ctx, t.path, t.with("limit", strconv.Itoa(pageSize), "continue", token), &page); err != nil {
			if statusOf(err) == http.StatusGone && token != "" { // the list has changed too much meanwhile
				next, token = map[string]T{}, ""
				continue
			}
			return "", err
		}
		for _, one := range page.Items {
			next[one.meta().UID] = one
		}
		version, token = page.Metadata.ResourceVersion, page.Metadata.Continue
		if token == "" {
			break
		}
	}
	t.mu.Lock()
	old := t.items
	t.items, t.synced = next, true
	t.mu.Unlock()
	for id, one := range next {
		if was, ok := old[id]; !ok {
			t.changed(nil, &one)
		} else if was.meta().ResourceVersion != one.meta().ResourceVersion {
			t.changed(&was, &one)
		}
	}
	for id, was := range old {
		if _, ok := next[id]; !ok {
			t.changed(&was, nil)
		}
	}
	return version, nil
}

// errGone means that the cluster has forgotten the changes since the last one that is known.
var errGone = errors.New("the changes are too old")

func (t *table[T]) watch(ctx context.Context, version string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, watchFor+callLimit)
	defer cancel()
	res, err := t.client.get(ctx, t.path, t.with("watch", "1", "allowWatchBookmarks", "true", "resourceVersion", version, "timeoutSeconds", strconv.Itoa(int(watchFor/time.Second))))
	if err != nil {
		if statusOf(err) == http.StatusGone {
			err = errGone
		}
		return version, err
	}
	defer func() { _ = res.Body.Close() }()
	started, in := time.Now(), json.NewDecoder(res.Body)
	for {
		var e struct {
			Type   string
			Object json.RawMessage
		}
		if err := in.Decode(&e); err != nil {
			if errors.Is(err, io.EOF) && time.Since(started) > time.Second { // its time is over
				return version, ctx.Err()
			}
			return version, plain(err)
		}
		if e.Type == "ERROR" {
			var status struct {
				Code    int
				Message string
			}
			_ = json.Unmarshal(e.Object, &status)
			if status.Code == http.StatusGone {
				return version, errGone
			}
			return version, &StatusError{status.Code, status.Message}
		}
		var one T
		if err := json.Unmarshal(e.Object, &one); err != nil {
			return version, err
		}
		m := one.meta()
		version = m.ResourceVersion
		if e.Type != "BOOKMARK" {
			t.apply(m.UID, &one, e.Type == "DELETED")
		}
	}
}

func (t *table[T]) apply(id string, now *T, deleted bool) {
	t.mu.Lock()
	var old *T
	if was, ok := t.items[id]; ok {
		old = &was
	}
	if deleted {
		delete(t.items, id)
		now = nil
	} else {
		t.items[id] = *now
	}
	t.mu.Unlock()
	if old != nil || now != nil {
		t.changed(old, now)
	}
}
