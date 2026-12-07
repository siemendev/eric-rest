{{- define "eric-rest.name" -}}
{{- .Chart.Name | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "eric-rest.fullname" -}}
{{- if contains .Chart.Name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}

{{- define "eric-rest.selectorLabels" -}}
app.kubernetes.io/name: {{ include "eric-rest.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "eric-rest.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" }}
{{ include "eric-rest.selectorLabels" . }}
{{- with .Chart.AppVersion }}
app.kubernetes.io/version: {{ . | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "eric-rest.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "eric-rest.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "eric-rest.image" -}}
{{- $variant := printf "%s%s" .Values.package (ternary "-slim" "" .Values.slim) }}
{{- $tag := .Values.image.tag | default (ternary $variant (printf "%s-%s" .Chart.AppVersion $variant) (empty .Chart.AppVersion)) }}
{{- if .Values.image.digest }}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" .Values.image.repository $tag }}
{{- end }}
{{- end }}

{{- define "eric-rest.manufacturerId" -}}
{{- if kindIs "string" .Values.manufacturerId }}
{{- .Values.manufacturerId }}
{{- else }}
{{- printf "%05d" (int .Values.manufacturerId) }}
{{- end }}
{{- end }}

{{- define "eric-rest.tokensSecret" -}}
{{- if .Values.auth.existingSecret }}
{{- .Values.auth.existingSecret }}
{{- else if .Values.auth.tokens }}
{{- printf "%s-tokens" (include "eric-rest.fullname" .) }}
{{- end }}
{{- end }}

{{- define "eric-rest.scheme" -}}
{{- ternary "https" "http" (not (empty .Values.tls.existingSecret)) }}
{{- end }}
