{{- define "mediapulse.platform.env" -}}
envFrom:
  - secretRef:
      name: {{ .Values.platform.secretName }}
env:
  - name: APP_DEBUG
    value: "false"
  - name: DB_CONNECTION
    value: pgsql
  - name: DB_HOST
    value: {{ required "Set platform.database.host" .Values.platform.database.host | quote }}
  - name: DB_DATABASE
    value: platform
  - name: DB_USERNAME
    value: platform
  - name: LOG_CHANNEL
    value: stderr
{{- end }}
