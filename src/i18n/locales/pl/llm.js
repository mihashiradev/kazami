// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modele Claude',
    openai: 'Modele GPT',
    google: 'Modele Gemini',
    localName: 'Własny serwer',
    local: 'API zgodne z OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Opcjonalnie',
    key: 'Klucz API',
  },
  quality: {
    high: {
      label: 'Mocny',
      text: 'Pewnie prowadzi analizy: pisze zapytania o metryki, zestawia wykresy z logami, rzadko wyciąga błędne wnioski.',
    },
    mid: {
      label: 'Średni',
      text: 'Dobrze odpowiada na proste pytania, ale w długich analizach może pomijać kroki i mylić się w zapytaniach.',
    },
    low: {
      label: 'Podstawowy',
      text: 'Wystarcza do krótkich podsumowań. Często myli hosty i metryki oraz robi błędy w zapytaniach — sprawdzaj jego odpowiedzi, zanim im zaufasz.',
    },
  },
  speed: {
    slower: 'wolniejszy',
    fast: 'szybki',
    veryFast: 'bardzo szybki',
    gpu: 'zależy od GPU',
  },
  ownHardware: 'własny sprzęt',
  price: '{input} / {output} za 1 mln tokenów',
}
