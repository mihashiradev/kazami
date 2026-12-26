{{- define "agent.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{- define "agent.secret" -}}
{{ .Values.existingSecret | default "kazami-agent" }}
{{- end }}

{{- define "agent.labels" -}}
app.kubernetes.io/name: kazami-agent
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/* What both parts have in common. A change of the settings starts them again. */}}
{{- define "agent.pod" -}}
metadata:
  labels:
    app: {{ .part }}
    # It must not collect its own log.
    kazami.logs: "false"
  annotations:
    checksum/settings: {{ print (include (print .root.Template.BasePath "/secret.yaml") .root) (include (print .root.Template.BasePath "/settings.yaml") .root) | sha256sum }}
{{- end }}
