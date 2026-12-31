{{/*
Expand the name of the chart.
*/}}
{{- define "kor.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "kor.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Allow the release namespace to be overridden for multi-namespace deployments in combined charts
*/}}
{{- define "kor.namespace" -}}
{{- if .Values.namespaceOverride }}
{{- .Values.namespaceOverride }}
{{- else }}
{{- .Release.Namespace }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "kor.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "kor.labels" -}}
helm.sh/chart: {{ include "kor.chart" . }}
{{ include "kor.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.additionalLabels }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "kor.selectorLabels" -}}
app.kubernetes.io/name: {{ include "kor.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "kor.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "kor.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Port the exporter listens on in the Pod
*/}}
{{- define "kor.exporterPort" -}}
{{- .Values.prometheusExporter.service.targetPort | default 8080 | int -}}
{{- end }}

{{/*
Path the exporter serves the metrics on
*/}}
{{- define "kor.exporterMetricsPath" -}}
{{- .Values.prometheusExporter.serviceMonitor.telemetryPath | default "/metrics" -}}
{{- end }}

{{/*
Check if Role should be created
*/}}
{{- define "kor.createRole" -}}
{{- $create := toString (dig "rbac" "create" false (merge (dict) .Values)) -}}
{{- if or (eq $create "true") (eq $create "role") -}}
true
{{- end -}}
{{- end }}

{{/*
Check if ClusterRole should be created
*/}}
{{- define "kor.createClusterRole" -}}
{{- $create := toString (dig "rbac" "create" false (merge (dict) .Values)) -}}
{{- if or (eq $create "true") (eq $create "clusterrole") -}}
true
{{- end -}}
{{- end }}

{{/*
Generate resource rules
*/}}
{{- define "kor.resourceRules" -}}
{{- range .Values.rbac.rules }}
- apiGroups:
{{- range .apiGroups }}
    - {{ . | quote }}
{{- end }}
  resources:
    {{- toYaml .resources | nindent 4 }}
  verbs:
  {{- if .verbs }}
    {{- toYaml .verbs | nindent 4 }}
  {{- else }}
    - get
    - list
    - watch
  {{- end }}
{{- end }}
{{- end }}
