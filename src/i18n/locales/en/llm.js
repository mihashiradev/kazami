// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Claude models',
    openai: 'GPT models',
    google: 'Gemini models',
    localName: 'Self-hosted',
    local: 'OpenAI-compatible API: Ollama, vLLM, LM Studio',
    keyOptional: 'Optional',
    key: 'API key',
  },
  quality: {
    high: {
      label: 'Strong',
      text: 'Runs investigations confidently: writes metric queries, correlates charts and logs, rarely draws wrong conclusions.',
    },
    mid: {
      label: 'Medium',
      text: 'Answers direct questions well, but in long investigations may skip steps and get queries wrong.',
    },
    low: {
      label: 'Basic',
      text: 'Fine for short summaries. Often mixes up hosts and metrics and gets queries wrong — verify its answers before trusting them.',
    },
  },
  speed: {
    slower: 'slower',
    fast: 'fast',
    veryFast: 'very fast',
    gpu: 'depends on GPU',
  },
  ownHardware: 'own hardware',
  price: '{input} / {output} per 1M tokens',
}
