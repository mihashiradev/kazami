// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modely Claude',
    openai: 'Modely GPT',
    google: 'Modely Gemini',
    localName: 'Vlastný server',
    local: 'API kompatibilné s OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Nepovinné',
    key: 'API kľúč',
  },
  quality: {
    high: {
      label: 'Silný',
      text: 'Vyšetrovanie zvláda s istotou: píše dopyty na metriky, dáva do súvislosti grafy a logy, k nesprávnym záverom dospeje zriedka.',
    },
    mid: {
      label: 'Stredný',
      text: 'Na priame otázky odpovedá dobre, ale pri dlhom vyšetrovaní môže vynechať kroky a pomýliť sa v dopytoch.',
    },
    low: {
      label: 'Základný',
      text: 'Stačí na krátke zhrnutia. Často si pletie hosty a metriky a mýli sa v dopytoch, odpovede si preto vždy overte.',
    },
  },
  speed: {
    slower: 'pomalší',
    fast: 'rýchly',
    veryFast: 'veľmi rýchly',
    gpu: 'závisí od GPU',
  },
  ownHardware: 'vlastný hardvér',
  price: '{input} / {output} za 1 mil. tokenov',
}
