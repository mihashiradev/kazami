package llm

import (
	"regexp"
	"strconv"
	"strings"
)

// How well a model investigates incidents.
const (
	High = "high"
	Mid  = "mid"
	Low  = "low"
)

// How fast a model answers.
const (
	Slower   = "slower"
	Fast     = "fast"
	VeryFast = "veryFast"
	OwnGPU   = "gpu"
)

// Price is in US dollars per million tokens.
type Price struct {
	Input  float64 // not from the cache
	Cached float64
	Write  float64 // to the cache
	Output float64
}

// Model is a model that Kazami AI can use.
type Model struct {
	Provider    string  `json:"provider" enum:"anthropic,openai,google,local"`
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Quality     string  `json:"quality" enum:"high,mid,low" description:"How well it investigates incidents"`
	Speed       string  `json:"speed" enum:"slower,fast,veryFast,gpu"`
	Recommended bool    `json:"recommended" description:"The first choice among the models of its provider"`
	Fast        bool    `json:"fast" description:"The first choice for short tasks"`
	InputUSD    float64 `json:"inputUsd" description:"Price of a million tokens, 0 for a server of your own"`
	OutputUSD   float64 `json:"outputUsd"`

	price Price
	// A prompt longer than this costs more, as a whole.
	longAbove int64
	long      Price
}

// The prices are of 2026-12-22, from the pages of the providers.
var catalog = []Model{
	{Provider: Anthropic, ID: "claude-opus-5-6", Name: "Claude Opus 5.6", Quality: High, Speed: Slower, price: Price{4, 0.20, 5, 20}},
	{Provider: Anthropic, ID: "claude-sonnet-5-6", Name: "Claude Sonnet 5.6", Quality: High, Speed: Fast, Recommended: true, price: Price{2, 0.10, 2.50, 10}},
	{
		Provider: Anthropic, ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5", Quality: Mid, Speed: VeryFast, Fast: true, price: Price{0.10, 0.01, 0.125, 0.50},
		longAbove: 100_000, long: Price{0.50, 0.05, 0.625, 2.50},
	},
	{
		Provider: OpenAI, ID: "gpt-6.3-astra", Name: "GPT-6.3 Astra", Quality: High, Speed: Slower, price: Price{8, 0.40, 10, 40},
		longAbove: 272_000, long: Price{16, 0.80, 20, 60},
	},
	{
		Provider: OpenAI, ID: "gpt-6.2-sol", Name: "GPT-6.2 Sol", Quality: High, Speed: Fast, Recommended: true, price: Price{2, 0.10, 2.50, 10},
		longAbove: 272_000, long: Price{4, 0.20, 5, 15},
	},
	{
		Provider: OpenAI, ID: "gpt-6-luna", Name: "GPT-6 Luna", Quality: Mid, Speed: VeryFast, Fast: true, price: Price{0.10, 0.01, 0.125, 0.50},
		longAbove: 272_000, long: Price{0.20, 0.02, 0.25, 0.75},
	},
	{Provider: Google, ID: "gemini-4-carbon", Name: "Gemini 4 Carbon", Quality: High, Speed: Slower, Recommended: true, price: Price{4, 0.20, 4, 20}},
	{Provider: Google, ID: "gemini-helium", Name: "Gemini Helium", Quality: Mid, Speed: Fast, price: Price{1.50, 0.075, 1.50, 7.50}},
	{Provider: Google, ID: "gemini-3.5-flash-lite", Name: "Gemini 3.5 Flash-Lite", Quality: Mid, Speed: VeryFast, Fast: true, price: Price{0.30, 0.03, 0.30, 2.50}},
}

// Anthropic may hand a declined question over to one of its other models. They are paid for at
// their own prices.
var others = map[string]Price{
	"claude-opus-5-5":   {4, 0.20, 5, 20},
	"claude-opus-5":     {5, 0.50, 6.25, 25},
	"claude-opus-4-8":   {5, 0.50, 6.25, 25},
	"claude-sonnet-5-5": {2, 0.10, 2.50, 10},
	"claude-sonnet-5":   {2, 0.20, 2.50, 10},
}

func init() {
	for i := range catalog {
		catalog[i].InputUSD, catalog[i].OutputUSD = catalog[i].price.Input, catalog[i].price.Output
	}
}

// Models lists the known models of a provider. A server of one's own has none: it tells about
// them itself.
func Models(provider string) (out []Model) {
	for _, m := range catalog {
		if m.Provider == provider {
			out = append(out, m)
		}
	}
	return out
}

// Known finds a model of the catalog.
func Known(provider, id string) (Model, bool) {
	for _, m := range catalog {
		if m.Provider == provider && m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

var reSize = regexp.MustCompile(`(?i)(?:^|[^a-z0-9.])(\d+(?:\.\d+)?)b(?:[^a-z0-9]|$)`)

const bigModel = 30 // billions of parameters

// LocalModel describes a model of one's own server as far as its name tells about it.
func LocalModel(id string) Model {
	m := Model{Provider: Local, ID: id, Name: id, Quality: Mid, Speed: OwnGPU}
	if size := reSize.FindStringSubmatch(id); size != nil {
		if n, err := strconv.ParseFloat(size[1], 64); err == nil && n < bigModel {
			m.Quality = Low
		}
	}
	return m
}

// Chats tells whether a model of one's own server is worth offering: such servers also list
// models that only turn texts into vectors.
func Chats(id string) bool {
	id = strings.ToLower(id)
	return !strings.Contains(id, "embed") && !strings.Contains(id, "rerank") && !strings.Contains(id, "whisper")
}

// Tokens is what a request has used.
type Tokens struct {
	Input  int64 `json:"input" description:"Not from the cache"`
	Cached int64 `json:"cached"`
	Write  int64 `json:"write" description:"Written to the cache"`
	Output int64 `json:"output" description:"With the reasoning"`
}

// Add sums up two requests.
func (t *Tokens) Add(o Tokens) {
	t.Input += o.Input
	t.Cached += o.Cached
	t.Write += o.Write
	t.Output += o.Output
}

// cost is the price of one request in dollars.
func cost(provider, model string, t Tokens) float64 {
	var p Price
	if m, ok := Known(provider, model); ok {
		p = m.price
		if m.longAbove > 0 && t.Input+t.Cached+t.Write > m.longAbove {
			p = m.long
		}
	} else {
		p = others[model]
	}
	return (float64(t.Input)*p.Input + float64(t.Cached)*p.Cached + float64(t.Write)*p.Write + float64(t.Output)*p.Output) / 1e6
}
