// Ready settings for programs that send data to the hub

export const prometheusConfig = ({ url, token }) => ({
  key: 'prometheus',
  label: 'Prometheus',
  lang: 'yaml',
  title: 'prometheus.yml',
  code: ['remote_write:', `  - url: ${url}`, '    authorization:', `      credentials: ${token}`].join('\n'),
})

export const alloyConfig = ({ url, token }) => ({
  key: 'alloy',
  label: 'Grafana Alloy',
  lang: 'yaml',
  title: 'config.alloy',
  code: ['prometheus.remote_write "kazami" {', '  endpoint {', `    url          = "${url}"`, `    bearer_token = "${token}"`, '  }', '}'].join('\n'),
})

/** signals: what to send: metrics, logs, traces; grpc: the endpoint is given as "host:port" */
export function collectorConfig({ endpoint, token, signals, grpc = false }) {
  const exporter = grpc ? 'otlp/kazami' : 'otlphttp/kazami'
  return {
    key: 'collector',
    label: 'OTel Collector',
    lang: 'yaml',
    title: 'otel-collector.yaml',
    code: [
      'exporters:',
      `  ${exporter}:`,
      `    endpoint: ${endpoint}`,
      '    headers:',
      `      Authorization: Bearer ${token}`,
      '',
      'service:',
      '  pipelines:',
      ...signals.map((s) => `    ${s}: { receivers: [otlp], exporters: [${exporter}] }`),
    ].join('\n'),
  }
}
