// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modele Claude',
    openai: 'Modele GPT',
    google: 'Modele Gemini',
    localName: 'Self-hosted',
    local: 'API compatibil cu OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Opțional',
    key: 'Cheie API',
  },
  quality: {
    high: {
      label: 'Puternic',
      text: 'Investighează cu siguranță: scrie interogări de metrici, corelează grafice și loguri, rareori trage concluzii greșite.',
    },
    mid: {
      label: 'Mediu',
      text: 'Răspunde bine la întrebări directe, dar în investigații lungi poate sări pași și poate greși interogările.',
    },
    low: {
      label: 'De bază',
      text: 'Potrivit pentru rezumate scurte. Încurcă des hosturile și metricile și greșește interogările: verificați răspunsurile înainte de a vă baza pe ele.',
    },
  },
  speed: {
    slower: 'mai lent',
    fast: 'rapid',
    veryFast: 'foarte rapid',
    gpu: 'depinde de GPU',
  },
  ownHardware: 'hardware propriu',
  price: '{input} / {output} la 1M de tokenuri',
}
