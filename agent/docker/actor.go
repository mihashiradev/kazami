package docker

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Actor starts and stops containers. The agent makes one only if its owner has allowed that on the
// machine itself, so without the permission there is no code that could change something.
type Actor struct{ http *http.Client }

// NewActor makes an actor. Nothing is connected yet.
func NewActor(socket string) *Actor {
	return &Actor{&http.Client{Transport: &http.Transport{DialContext: dial(socket), IdleConnTimeout: time.Minute}}}
}

// Do starts, stops or restarts a container and waits for the end. A container gets the time that
// its owner has set to finish its work. It is no error if the container is in that state already.
func (a *Actor) Do(ctx context.Context, id, kind string) error {
	switch kind {
	case agentproto.ActionStart, agentproto.ActionStop, agentproto.ActionRestart:
	default:
		return fmt.Errorf("unknown action %q", kind)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker/containers/"+url.PathEscape(id)+"/"+kind, nil)
	if err != nil {
		return err
	}
	res, err := a.http.Do(req)
	if err != nil {
		return plain(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 == 2 || res.StatusCode == http.StatusNotModified {
		return nil
	}
	return refusal(res)
}
