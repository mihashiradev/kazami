// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Modelos Claude',
    openai: 'Modelos GPT',
    google: 'Modelos Gemini',
    localName: 'Servidor próprio',
    local: 'API compatível com OpenAI: Ollama, vLLM, LM Studio',
    keyOptional: 'Opcional',
    key: 'Chave de API',
  },
  quality: {
    high: {
      label: 'Forte',
      text: 'Conduz investigações com segurança: escreve consultas de métricas, relaciona gráficos com logs e raramente tira conclusões erradas.',
    },
    mid: {
      label: 'Médio',
      text: 'Responde bem a perguntas diretas, mas em investigações longas pode saltar passos e errar nas consultas.',
    },
    low: {
      label: 'Básico',
      text: 'Serve para resumos curtos. Confunde muitas vezes hosts e métricas e erra nas consultas — convém confirmar as respostas antes de confiar nelas.',
    },
  },
  speed: {
    slower: 'mais lento',
    fast: 'rápido',
    veryFast: 'muito rápido',
    gpu: 'depende da GPU',
  },
  ownHardware: 'hardware próprio',
  price: '{input} / {output} por 1M de tokens',
}
