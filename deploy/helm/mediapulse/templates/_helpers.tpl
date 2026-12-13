{{- define "mediapulse.payments.env" -}}
env:
  - name: HTTP_PORT
    value: {{ .Values.payments.httpPort | default "8080" | quote }}
  - name: LOG_LEVEL
    value: {{ .Values.payments.logLevel | default "info" | quote }}
  - name: SHUTDOWN_TIMEOUT
    value: {{ .Values.payments.shutdownTimeout | default "10s" | quote }}
  - name: RUN_MIGRATIONS
    value: "false"
  - name: DB_PASSWORD
    valueFrom:
      secretKeyRef:
        name: {{ .Values.payments.secretName }}
        key: DB_PASSWORD
  - name: DB_HOST
    value: {{ required "Set payments.database.host" .Values.payments.database.host | quote }}
  - name: DATABASE_URL
    value: "postgres://{{ .Values.payments.database.user | default "payments" }}:$(DB_PASSWORD)@$(DB_HOST):5432/payments?sslmode=disable"
  - name: BANK_BASE_URL
    value: {{ .Values.payments.bankBaseURL | default "" | quote }}
  - name: PLATFORM_BASE_URL
    value: {{ .Values.payments.platformBaseURL | default "" | quote }}
  - name: KAFKA_BROKERS
    value: {{ .Values.payments.kafkaBrokers | default "" | quote }}
  - name: KAFKA_TOPIC_PAYMENT_EVENTS
    value: {{ .Values.payments.kafkaTopic | default "payments.payment-state-changed" | quote }}
  - name: PLATFORM_PURCHASE_TOKEN
    valueFrom:
      secretKeyRef:
        name: {{ .Values.payments.secretName }}
        key: PLATFORM_PURCHASE_TOKEN
        optional: true
  - name: BANK_WEBHOOK_SECRET
    valueFrom:
      secretKeyRef:
        name: {{ .Values.payments.secretName }}
        key: BANK_WEBHOOK_SECRET
        optional: true
{{- end }}

{{- define "mediapulse.platform.env" -}}
{{- $worker := .Values.platform.worker | default dict -}}
envFrom:
  - secretRef:
      name: {{ .Values.platform.secretName }}
{{- if $worker.enabled }}
  - secretRef:
      name: rabbitmq-auth
{{- end }}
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
{{- if $worker.enabled }}
  - name: RABBITMQ_HOST
    value: {{ $worker.rabbitmqHost | default "rabbitmq" | quote }}
{{- end }}
{{- end }}
