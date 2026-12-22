// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Моделі Claude',
    openai: 'Моделі GPT',
    google: 'Моделі Gemini',
    localName: 'Власний сервер',
    local: 'OpenAI-сумісний API: Ollama, vLLM, LM Studio',
    keyOptional: 'Необов’язково',
    key: 'Ключ API',
  },
  quality: {
    high: {
      label: 'Сильна',
      text: 'Впевнено веде розслідування: пише запити до метрик, зіставляє графіки й логи, рідко помиляється у висновках.',
    },
    mid: {
      label: 'Середня',
      text: 'Добре відповідає на прямі запитання, але в довгих розслідуваннях може пропускати кроки й помилятися в запитах.',
    },
    low: {
      label: 'Базова',
      text: 'Годиться для коротких зведень. Часто плутає хости й метрики, помиляється в запитах — відповідям не можна довіряти без перевірки.',
    },
  },
  speed: {
    slower: 'повільніше',
    fast: 'швидко',
    veryFast: 'дуже швидко',
    gpu: 'залежить від GPU',
  },
  ownHardware: 'власне залізо',
  price: '{input} / {output} за млн токенів',
}
