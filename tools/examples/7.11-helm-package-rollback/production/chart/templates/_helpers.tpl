{{- define "web-chart.name" -}}
{{ .Release.Name }}-web
{{- end -}}

{{- define "web-chart.labels" -}}
app.kubernetes.io/name: web
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
