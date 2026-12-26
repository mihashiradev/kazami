// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modelli Claude',
    openai: 'Modelli GPT',
    google: 'Modelli Gemini',
    localName: 'Self-hosted',
    local: 'API compatibile con OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Facoltativa',
    key: 'Chiave API',
  },
  quality: {
    high: {
      label: 'Potente',
      text: 'Conduce le analisi con sicurezza: scrive query sulle metriche, confronta grafici e log, sbaglia di rado le conclusioni.',
    },
    mid: {
      label: 'Medio',
      text: 'Risponde bene alle domande dirette, ma nelle analisi lunghe può saltare dei passaggi e sbagliare le query.',
    },
    low: {
      label: 'Semplice',
      text: 'Va bene per brevi riepiloghi. Spesso confonde host e metriche e sbaglia le query: verifica le risposte prima di fidarti.',
    },
  },
  speed: {
    slower: 'più lento',
    fast: 'veloce',
    veryFast: 'molto veloce',
    gpu: 'dipende dalla GPU',
  },
  ownHardware: 'hardware proprio',
  price: '{input} / {output} per 1 mln di token',
}
