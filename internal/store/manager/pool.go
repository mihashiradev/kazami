package manager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

// pool keeps the open stores of one kind: metrics, logs or traces.
type pool[S interface{ Close() error }] struct {
	kind    string // also the name of the directory
	log     *slog.Logger
	now     func() time.Time
	path    func(Key) string // the directory of all data of a project
	engine  func(ctx context.Context, k Key, dir string) (S, error)
	opening chan struct{}

	mu      sync.Mutex
	closed  bool
	stores  map[Key]*entry[S]
	errors  uint64
	openers sync.WaitGroup
}

// entry is a store that is open, is being opened, has failed to open or is being closed.
type entry[S any] struct {
	ready   chan struct{} // closed when the opening is over
	store   S
	open    bool // there is a store
	err     error
	retryAt time.Time

	refs      int
	closing   bool
	drained   chan struct{} // closed when nobody uses a closing store
	gone      chan struct{} // closed when the entry is out of the map
	lastWrite time.Time
	lastRead  time.Time
}

func newEntry[S any]() *entry[S] {
	return &entry[S]{ready: make(chan struct{}), drained: make(chan struct{}), gone: make(chan struct{})}
}

// lease keeps a store open.
type lease struct {
	once sync.Once
	end  func()
}

// Release lets the manager close the store again.
func (l *lease) Release() { l.once.Do(l.end) }

func (p *pool[S]) lease(e *entry[S]) *lease {
	return &lease{end: func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if e.refs--; e.refs == 0 && e.closing {
			close(e.drained)
		}
	}}
}

type use int

const (
	reading use = iota
	writing
	keeping // the daily round, it does not make a store look busy
)

func (p *pool[S]) dir(k Key) string { return filepath.Join(p.path(k), p.kind) }

func (p *pool[S]) acquire(ctx context.Context, k Key, why use) (store S, l *lease, err error) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return store, nil, ErrBusy
		}
		e := p.stores[k]
		if e == nil {
			if why != writing && !exists(p.dir(k)) {
				p.mu.Unlock()
				return store, nil, ErrNoData
			}
			e = newEntry[S]()
			p.stores[k] = e
			p.openers.Add(1)
			// The next request needs the store even if this one gives up.
			go p.open(context.WithoutCancel(ctx), k, e)
		}
		wait := e.ready
		if e.closing {
			wait = e.gone
		}
		p.mu.Unlock()

		select {
		case <-wait:
		case <-ctx.Done():
			return store, nil, fmt.Errorf("%w: %w", ErrBusy, ctx.Err())
		}

		p.mu.Lock()
		switch now := p.now(); {
		case e.closing:
			p.mu.Unlock()
			continue
		case e.err != nil:
			err := e.err
			if errors.Is(err, ErrUnknown) || !now.Before(e.retryAt) {
				if p.stores[k] == e {
					delete(p.stores, k)
				}
				if !errors.Is(err, ErrUnknown) {
					p.mu.Unlock()
					continue
				}
			}
			p.mu.Unlock()
			return store, nil, err
		default:
			e.refs++
			switch why {
			case writing:
				e.lastWrite = now
			case reading:
				e.lastRead = now
			}
			p.mu.Unlock()
			return e.store, p.lease(e), nil
		}
	}
}

// peek returns a store only if it is open now, and does not make it look busy.
func (p *pool[S]) peek(k Key) (store S, l *lease) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.stores[k]
	if e == nil || !e.open || e.closing {
		return store, nil
	}
	e.refs++
	return e.store, p.lease(e)
}

// broken lists the stores that could not be opened.
func (p *pool[S]) broken() (out []Key) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, e := range p.stores {
		if e.err != nil && errors.Is(e.err, ErrBroken) {
			out = append(out, k)
		}
	}
	return out
}

func (p *pool[S]) open(ctx context.Context, k Key, e *entry[S]) {
	defer p.openers.Done()
	p.opening <- struct{}{}
	defer func() { <-p.opening }()

	store, err := p.safeOpen(ctx, k)
	if err != nil && !errors.Is(err, ErrUnknown) {
		p.log.ErrorContext(ctx, "store cannot be opened", "kind", p.kind, "org_id", k.Org, "store_id", k.Store, "error", err)
		err = fmt.Errorf("%w: %w", ErrBroken, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil && !errors.Is(err, ErrUnknown) {
		p.errors++
	}
	e.store, e.open, e.err, e.retryAt = store, err == nil, err, p.now().Add(retryAfter)
	close(e.ready)
}

// safeOpen turns a panic of the engine on broken files into an error: other projects must work.
func (p *pool[S]) safeOpen(ctx context.Context, k Key) (s S, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	return p.engine(ctx, k, p.dir(k))
}

// shut closes a store and then calls after, while nobody can open the store again.
func (p *pool[S]) shut(ctx context.Context, k Key, only func(*entry[S]) bool, after func() error) error {
	p.mu.Lock()
	e := p.stores[k]
	for e != nil && e.closing {
		p.mu.Unlock()
		select {
		case <-e.gone:
		case <-ctx.Done():
			return ctx.Err()
		}
		p.mu.Lock()
		e = p.stores[k]
	}
	if e != nil {
		// Wait for the opening: an entry has no store before that.
		p.mu.Unlock()
		select {
		case <-e.ready:
		case <-ctx.Done():
			return ctx.Err()
		}
		p.mu.Lock()
		if p.stores[k] != e || e.closing {
			p.mu.Unlock()
			return p.shut(ctx, k, only, after)
		}
	}
	if e == nil || only != nil && !only(e) {
		if only != nil {
			p.mu.Unlock()
			return nil
		}
		e = newEntry[S]()
		close(e.ready)
		p.stores[k] = e
	}
	e.closing = true
	if e.refs == 0 {
		close(e.drained)
	}
	p.mu.Unlock()

	<-e.drained // queries have a timeout, so this ends
	var err error
	if e.open {
		err = e.store.Close()
	}
	if after != nil {
		err = errors.Join(err, after())
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.stores, k)
	close(e.gone)
	return err
}

// each calls fn for the open stores that fit. They stay open meanwhile.
func (p *pool[S]) each(fits func(S) bool, fn func(Key, S)) {
	type item struct {
		k     Key
		store S
		*lease
	}
	p.mu.Lock()
	var list []item
	for k, e := range p.stores {
		if e.open && !e.closing && fits(e.store) {
			e.refs++
			list = append(list, item{k, e.store, p.lease(e)})
		}
	}
	p.mu.Unlock()
	for _, i := range list {
		fn(i.k, i.store)
		i.Release()
	}
}

// closeIdle closes the stores that nobody writes to or reads from.
func (p *pool[S]) closeIdle(ctx context.Context) {
	now := p.now()
	idle := func(e *entry[S]) bool {
		return e.open && e.refs == 0 && now.Sub(e.lastWrite) >= idleWrite && now.Sub(e.lastRead) >= idleRead
	}
	p.mu.Lock()
	var list []Key
	for k, e := range p.stores {
		if !e.closing && idle(e) {
			list = append(list, k)
		}
	}
	p.mu.Unlock()
	for _, k := range list {
		if err := p.shut(ctx, k, idle, nil); err != nil {
			p.log.ErrorContext(ctx, "store did not close well", "kind", p.kind, "store_id", k.Store, "error", err)
		}
	}
}

// count returns the number of open stores and of failed openings.
func (p *pool[S]) count() Kind {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := Kind{Errors: p.errors}
	for _, e := range p.stores {
		if e.open && !e.closing {
			out.Open++
		}
	}
	return out
}

// close closes all stores. New requests get ErrBusy.
func (p *pool[S]) close(ctx context.Context) error {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.openers.Wait()
	p.mu.Lock()
	keys := make([]Key, 0, len(p.stores))
	for k := range p.stores {
		keys = append(keys, k)
	}
	p.mu.Unlock()

	errs := make([]error, len(keys))
	var wg sync.WaitGroup
	for i, k := range keys {
		wg.Go(func() {
			p.opening <- struct{}{} // not all at once: every store writes to the disk
			defer func() { <-p.opening }()
			errs[i] = p.shut(ctx, k, nil, nil)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}
