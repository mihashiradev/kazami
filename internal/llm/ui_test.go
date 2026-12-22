package llm

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The wizard of the first start and the demo show the models before anybody can ask the hub.
func TestCatalogueOfUIIsFresh(t *testing.T) {
	all := []Model{}
	for _, p := range Providers {
		all = append(all, Models(p)...)
	}
	var want bytes.Buffer
	e := json.NewEncoder(&want)
	e.SetIndent("", "  ")
	require.NoError(t, e.Encode(all))
	path := filepath.Join("..", "..", "src", "data", "llmModels.json")
	if os.Getenv("KAZAMI_UPDATE") != "" {
		require.NoError(t, os.WriteFile(path, want.Bytes(), 0o600))
	}
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, want.String(), string(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n"))), "run KAZAMI_UPDATE=1 go test ./internal/llm")
}
