// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Claude-modeller',
    openai: 'GPT-modeller',
    google: 'Gemini-modeller',
    localName: 'Egen server',
    local: 'OpenAI-kompatibelt API: Ollama, vLLM, LM Studio',
    keyOptional: 'Valfritt',
    key: 'API-nyckel',
  },
  quality: {
    high: {
      label: 'Stark',
      text: 'Utreder på egen hand: skriver frågor mot mätvärden, jämför diagram och loggar och drar sällan fel slutsatser.',
    },
    mid: {
      label: 'Medel',
      text: 'Svarar bra på direkta frågor men kan hoppa över steg och skriva fel frågor i långa utredningar.',
    },
    low: {
      label: 'Enkel',
      text: 'Duger för korta sammanfattningar. Blandar ofta ihop värdar och mätvärden och skriver fel frågor – kontrollera svaren innan du litar på dem.',
    },
  },
  speed: {
    slower: 'långsammare',
    fast: 'snabb',
    veryFast: 'mycket snabb',
    gpu: 'beror på GPU:n',
  },
  ownHardware: 'egen hårdvara',
  price: '{input} / {output} per miljon tokens',
}
