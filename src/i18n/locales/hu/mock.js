// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 óra', h6: '6 óra', h24: '24 óra', d7: '7 nap' },
  alert: {
    diskFull: 'A lemez 90% felett telített',
    restartLoop: 'Folyton újrainduló konténer',
    agentSilent: 'Az ügynök nem jelentkezik',
    healthFailed: 'Sikertelen állapotellenőrzés',
    restarts: '{name} · {n} újraindulás | {name} · {n} újraindulás',
    noHeartbeat: 'nincs életjel',
  },
  channel: { retry: '429 · újrapróbálás {s} s múlva' },
}
