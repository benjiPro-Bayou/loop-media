{{- define "loop.labels" -}}
app.kubernetes.io/part-of: loop
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}

{{- define "loop.image" -}}
{{- $root := index . 0 -}}{{- $img := index . 1 -}}
{{- if $img.digest -}}
{{ $root.Values.images.registry }}/{{ $img.name }}@{{ $img.digest }}
{{- else -}}
{{ $root.Values.images.registry }}/{{ $img.name }}:{{ required "set images.tag (commit SHA) or a digest for every image" $root.Values.images.tag }}
{{- end -}}
{{- end }}

{{/* Pod and container hardening shared by every workload: non-root,
     read-only root filesystem, no privilege escalation, no capabilities. */}}
{{- define "loop.podSecurity" -}}
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  fsGroup: 65532
  seccompProfile: { type: RuntimeDefault }
{{- end }}

{{- define "loop.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: { drop: [ALL] }
{{- end }}

{{- define "loop.meshAnnotations" -}}
{{- if .Values.linkerd.inject }}
linkerd.io/inject: enabled
{{- end }}
{{- end }}
