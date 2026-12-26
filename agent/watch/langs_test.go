package watch_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/watch"
	"github.com/mihashiradev/kazami/internal/i18n"
)

// The agent has its own texts, so a new language of the hub needs them too.
func TestLanguagesOfTheHub(t *testing.T) {
	for _, lang := range i18n.Langs {
		require.True(t, slices.Contains(watch.Langs, string(lang)), lang)
	}
}
