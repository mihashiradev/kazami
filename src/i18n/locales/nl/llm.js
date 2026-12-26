// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Claude-modellen',
    openai: 'GPT-modellen',
    google: 'Gemini-modellen',
    localName: 'Zelf gehost',
    local: 'OpenAI-compatibele API: Ollama, vLLM, LM Studio',
    keyOptional: 'Optioneel',
    key: 'API-sleutel',
  },
  quality: {
    high: {
      label: 'Sterk',
      text: 'Voert onderzoeken goed uit: schrijft query’s naar metrics, legt verbanden tussen grafieken en logs, trekt zelden verkeerde conclusies.',
    },
    mid: {
      label: 'Gemiddeld',
      text: 'Beantwoordt directe vragen goed, maar kan bij lange onderzoeken stappen overslaan en fouten maken in query’s.',
    },
    low: {
      label: 'Basis',
      text: 'Geschikt voor korte samenvattingen. Haalt vaak hosts en metrics door elkaar en maakt fouten in query’s. Controleer de antwoorden voordat je erop vertrouwt.',
    },
  },
  speed: {
    slower: 'langzamer',
    fast: 'snel',
    veryFast: 'zeer snel',
    gpu: 'afhankelijk van GPU',
  },
  ownHardware: 'eigen hardware',
  price: '{input} / {output} per 1M tokens',
}
