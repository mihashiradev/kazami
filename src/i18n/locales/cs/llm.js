// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modely Claude',
    openai: 'Modely GPT',
    google: 'Modely Gemini',
    localName: 'Vlastní server',
    local: 'API kompatibilní s OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Nepovinné',
    key: 'API klíč',
  },
  quality: {
    high: {
      label: 'Silný',
      text: 'Jistě vede i složitá šetření: píše dotazy na metriky, dává do souvislosti grafy a logy a málokdy dojde ke špatnému závěru.',
    },
    mid: {
      label: 'Střední',
      text: 'Dobře odpovídá na přímé otázky, ale při dlouhém šetření může vynechat krok nebo chybovat v dotazech.',
    },
    low: {
      label: 'Základní',
      text: 'Stačí na krátká shrnutí. Často plete hostitele a metriky a chybuje v dotazech – než jeho odpovědím uvěříte, ověřte si je.',
    },
  },
  speed: {
    slower: 'pomalejší',
    fast: 'rychlý',
    veryFast: 'velmi rychlý',
    gpu: 'podle GPU',
  },
  ownHardware: 'vlastní hardware',
  price: '{input} / {output} za 1M tokenů',
}
