package live

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBus(t *testing.T) {
	b := New()
	b.Publish("a", Event{Topic: Hosts}) // nobody listens
	one, stop := b.Subscribe("a")
	other, _ := b.Subscribe("b")
	b.Publish("a", Event{Topic: Hosts, Project: "p"})
	require.Equal(t, Event{Topic: Hosts, Project: "p"}, <-one.C)
	require.Empty(t, other.C)

	for range waiting + 5 { // a slow page does not hold the hub
		b.Publish("a", Event{Topic: Containers})
	}
	require.Len(t, one.C, waiting)
	require.Len(t, one.Missed, 1)
	stop()
	stop()
	b.Close()
	_, open := <-other.C
	require.False(t, open)
	late, stop := b.Subscribe("a")
	stop()
	_, open = <-late.C
	require.False(t, open)
	b.Publish("a", Event{})
}
