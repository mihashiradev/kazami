// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 d' },
  alert: {
    diskFull: 'Dysk zajęty w ponad 90%',
    restartLoop: 'Kontener w pętli restartów',
    agentSilent: 'Agent milczy',
    healthFailed: 'Healthcheck nie przechodzi',
    restarts: '{name} · {n} restart | {name} · {n} restarty | {name} · {n} restartów',
    noHeartbeat: 'brak heartbeatu',
  },
  channel: { retry: '429 · ponowienie za {s} s' },
}
