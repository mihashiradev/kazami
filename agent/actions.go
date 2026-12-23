package agent

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/deliver"
	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// actionLimit is longer than people let containers finish their work.
	actionLimit = 5 * time.Minute
	// actionPause is short: a person waits for the action.
	actionPause = 10 * time.Second
	// answerTries is how many times the result is sent. After that nobody waits for it.
	answerTries = 5
)

// actions does what the hub asks for. It exists only with KAZAMI_ACTIONS=true: the hub cannot turn
// it on. The agent asks itself, so nothing has to be open on the machine.
type actions struct {
	*agent
	actor *docker.Actor

	mu   sync.Mutex
	busy map[string]bool // containers by id
}

func (a *actions) run(ctx context.Context) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	var pause deliver.Pause
	last := ""
	known := false
	for ctx.Err() == nil {
		orders, err := a.ask(ctx, &agentproto.ActionPoll{})
		if err == nil {
			pause.Reset()
			last = ""
			known = true
			for _, one := range orders {
				wg.Go(func() { a.do(ctx, one) })
			}
			continue
		}
		if ctx.Err() != nil {
			break
		}
		// The first report may still be on its way, then the hub does not know this host yet.
		if !known && deliver.StatusOf(err) == http.StatusConflict {
			known = true
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
			continue
		}
		if text := err.Error(); text != last {
			last = text
			a.log.Warn("the hub does not tell what to do with containers", "error", err)
		}
		wait := pause.After(err)
		if status := deliver.StatusOf(err); status == 0 || status/100 == 5 || status == http.StatusConflict {
			wait = min(wait, actionPause)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	return nil
}

func (a *actions) ask(ctx context.Context, in *agentproto.ActionPoll) ([]*agentproto.Action, error) {
	raw, err := proto.Marshal(in)
	if err != nil {
		return nil, err
	}
	zip, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true))
	if err != nil {
		return nil, err
	}
	answer, err := a.hub.Post(ctx, agentproto.PathActions, "zstd", zip.EncodeAll(raw, nil))
	if err != nil {
		return nil, err
	}
	var out agentproto.ActionOrders
	if err := proto.Unmarshal(answer, &out); err != nil {
		return nil, err
	}
	return out.GetActions(), nil
}

func (a *actions) do(ctx context.Context, order *agentproto.Action) {
	name, err := a.act(ctx, order)
	done := &agentproto.ActionResult{Id: order.GetId()}
	if err != nil {
		done.Error = err.Error()
		a.log.Warn("an action from the hub has failed", "action", order.GetKind(), "container", name, "error", err)
	} else {
		a.log.Info("did what the hub asked for", "action", order.GetKind(), "container", name)
	}
	var pause deliver.Pause
	for range answerTries {
		if _, err = a.ask(ctx, &agentproto.ActionPoll{Done: done}); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause.After(err)):
		}
	}
}

// act checks an order once more: the word of the hub is not enough.
func (a *actions) act(ctx context.Context, order *agentproto.Action) (string, error) {
	box, err := a.find(order.GetContainerId())
	if err != nil {
		return "", err
	}
	name := box.Name()
	switch {
	case box.Swarm():
		return name, errors.New("this is a task of Swarm, change its service instead")
	case box.NoActions():
		return name, errors.New("the label kazami.actions=false of the container forbids it")
	case !a.take(box.ID):
		return name, errors.New("another action with this container has not ended yet")
	}
	defer a.free(box.ID)
	ctx, cancel := context.WithTimeout(ctx, actionLimit)
	defer cancel()
	return name, a.actor.Do(ctx, box.ID, order.GetKind())
}

func (a *actions) find(id string) (*containers.Container, error) {
	all, _, err := a.boxes.Current()
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, docker.ErrNotFound
}

func (a *actions) take(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy[id] {
		return false
	}
	a.busy[id] = true
	return true
}

func (a *actions) free(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.busy, id)
}
