// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modelos Claude',
    openai: 'Modelos GPT',
    google: 'Modelos Gemini',
    localName: 'Servidor propio',
    local: 'API compatible con OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Opcional',
    key: 'Clave de API',
  },
  quality: {
    high: {
      label: 'Potente',
      text: 'Lleva bien las investigaciones: escribe consultas de métricas, relaciona gráficos y logs y rara vez saca conclusiones erróneas.',
    },
    mid: {
      label: 'Medio',
      text: 'Responde bien a preguntas directas, pero en investigaciones largas puede saltarse pasos y equivocarse en las consultas.',
    },
    low: {
      label: 'Básico',
      text: 'Vale para resúmenes breves. A menudo confunde hosts y métricas y se equivoca en las consultas: verifica sus respuestas antes de fiarte.',
    },
  },
  speed: {
    slower: 'más lento',
    fast: 'rápido',
    veryFast: 'muy rápido',
    gpu: 'depende de la GPU',
  },
  ownHardware: 'hardware propio',
  price: '{input} / {output} por 1 M de tokens',
}
