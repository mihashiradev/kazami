// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Модели Claude',
    openai: 'Модели GPT',
    google: 'Модели Gemini',
    localName: 'Свой сервер',
    local: 'OpenAI-совместимый API: Ollama, vLLM, LM Studio',
    keyOptional: 'Необязательно',
    key: 'Ключ API',
  },
  quality: {
    high: {
      label: 'Сильная',
      text: 'Уверенно ведёт расследование: пишет запросы к метрикам, сопоставляет графики и логи, редко ошибается в выводах.',
    },
    mid: {
      label: 'Средняя',
      text: 'Хорошо отвечает на прямые вопросы, но в длинных расследованиях может пропускать шаги и ошибаться в запросах.',
    },
    low: {
      label: 'Базовая',
      text: 'Годится для кратких сводок. Часто путает хосты и метрики, ошибается в запросах — ответам нельзя доверять без проверки.',
    },
  },
  speed: {
    slower: 'медленнее',
    fast: 'быстро',
    veryFast: 'очень быстро',
    gpu: 'зависит от GPU',
  },
  ownHardware: 'своё железо',
  price: '{input} / {output} за млн токенов',
}
