{{- define "hub.name" -}}
{{- if contains "kazami" .Release.Name }}{{ .Release.Name | trunc 50 | trimSuffix "-" }}{{ else }}{{ printf "%s-kazami" .Release.Name | trunc 50 | trimSuffix "-" }}{{ end }}
{{- end }}

{{- define "hub.secret" -}}
{{ .Values.existingSecret | default (include "hub.name" .) }}
{{- end }}

{{- define "hub.select" -}}
app.kubernetes.io/name: kazami-hub
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "hub.labels" -}}
{{ include "hub.select" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "hub.url" -}}
{{- $url := required "publicUrl is required: the address that people and agents open, for example https://kazami.example.com" .Values.publicUrl | trimSuffix "/" }}
{{- $host := (urlParse $url).hostname }}
{{- if and (hasPrefix "http://" $url) (ne $host "localhost") (not (hasSuffix ".local" $host)) }}
{{- fail "publicUrl must use https; http is allowed only for localhost and names like kazami.kazami.svc.cluster.local" }}
{{- end }}
{{- $url }}
{{- end }}
