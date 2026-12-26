// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Claude-modellek',
    openai: 'GPT-modellek',
    google: 'Gemini-modellek',
    localName: 'Saját szerver',
    local: 'OpenAI-kompatibilis API: Ollama, vLLM, LM Studio',
    keyOptional: 'Nem kötelező',
    key: 'API-kulcs',
  },
  quality: {
    high: {
      label: 'Erős',
      text: 'Magabiztosan végigviszi a vizsgálatokat: lekérdezéseket ír a metrikákhoz, összeveti a grafikonokat a naplókkal, ritkán von le téves következtetést.',
    },
    mid: {
      label: 'Közepes',
      text: 'A közvetlen kérdésekre jól válaszol, de a hosszú vizsgálatokban kihagyhat lépéseket, és hibázhat a lekérdezésekben.',
    },
    low: {
      label: 'Alap',
      text: 'Rövid összefoglalókhoz megfelel. Gyakran összekeveri a gazdagépeket és a metrikákat, és hibázik a lekérdezésekben: ellenőrizze a válaszait, mielőtt megbízik bennük.',
    },
  },
  speed: {
    slower: 'lassabb',
    fast: 'gyors',
    veryFast: 'nagyon gyors',
    gpu: 'a GPU-tól függ',
  },
  ownHardware: 'saját hardver',
  price: '{input} / {output} 1M tokenenként',
}
