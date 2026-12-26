// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modèles Claude',
    openai: 'Modèles GPT',
    google: 'Modèles Gemini',
    localName: 'Auto-hébergé',
    local: 'API compatible OpenAI : Ollama, vLLM, LM Studio',
    keyOptional: 'Facultatif',
    key: 'Clé API',
  },
  quality: {
    high: {
      label: 'Puissant',
      text: 'Mène les investigations avec assurance : écrit des requêtes de métriques, recoupe graphiques et logs, tire rarement de mauvaises conclusions.',
    },
    mid: {
      label: 'Moyen',
      text: 'Répond bien aux questions directes, mais peut sauter des étapes et se tromper de requête dans les longues investigations.',
    },
    low: {
      label: 'Basique',
      text: 'Convient aux résumés courts. Confond souvent les hôtes et les métriques et se trompe de requête : vérifiez ses réponses avant de vous y fier.',
    },
  },
  speed: {
    slower: 'plus lent',
    fast: 'rapide',
    veryFast: 'très rapide',
    gpu: 'selon le GPU',
  },
  ownHardware: 'votre matériel',
  price: '{input} / {output} par million de tokens',
}
