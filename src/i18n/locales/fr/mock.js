// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 j' },
  alert: {
    diskFull: 'Disque plein à plus de 90 %',
    restartLoop: 'Conteneur qui redémarre en boucle',
    agentSilent: 'Agent muet',
    healthFailed: 'Healthcheck en échec',
    restarts: '{name} · {n} redémarrage | {name} · {n} redémarrages',
    noHeartbeat: 'plus de heartbeat',
  },
  channel: { retry: '429 · nouvel essai dans {s} s' },
}
