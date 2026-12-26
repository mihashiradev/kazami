// LLM providers and models for Kazami AI (data/llm). Model names are not translated.
export default {
  providers: {
    anthropic: 'Claude-Modelle',
    openai: 'GPT-Modelle',
    google: 'Gemini-Modelle',
    localName: 'Selbst gehostet',
    local: 'OpenAI-kompatible API: Ollama, vLLM, LM Studio',
    keyOptional: 'Optional',
    key: 'API-Schlüssel',
  },
  quality: {
    high: {
      label: 'Stark',
      text: 'Führt Untersuchungen sicher durch: schreibt Abfragen für Metriken, bringt Diagramme und Logs zusammen, zieht selten falsche Schlüsse.',
    },
    mid: {
      label: 'Mittel',
      text: 'Beantwortet direkte Fragen gut, überspringt aber bei langen Untersuchungen mitunter Schritte und macht Fehler in Abfragen.',
    },
    low: {
      label: 'Einfach',
      text: 'Reicht für kurze Zusammenfassungen. Verwechselt oft Hosts und Metriken und macht Fehler in Abfragen – prüfen Sie die Antworten, bevor Sie ihnen vertrauen.',
    },
  },
  speed: {
    slower: 'langsamer',
    fast: 'schnell',
    veryFast: 'sehr schnell',
    gpu: 'je nach GPU',
  },
  ownHardware: 'eigene Hardware',
  price: '{input} / {output} pro 1 Mio. Token',
}
