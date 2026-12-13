# Payments (Go)

Платёжный сервис MediaPulse.

## Docker: API + БД

```powershell
cd services/payments
docker compose up -d --build
```

```powershell
docker compose --profile obs up -d --build
```

| URL | Назначение |
|-----|------------|
| http://localhost:8081/health | liveness |
| http://localhost:8081/ready | readiness (ping БД) |
| http://localhost:8081/metrics | Prometheus |
| http://localhost:9090 | Prometheus UI |
| http://localhost:3000 | Grafana (admin/admin) |

Подробнее: [docs/onboarding/local-run.md](../../docs/onboarding/local-run.md).

## Локально без образа API

```powershell
docker compose up -d postgres redis kafka simulator
Copy-Item .env.example .env
go run ./cmd/api
go run ./cmd/worker
```

## Bank webhooks

`POST /webhooks/bank` принимает подписанные уведомления банка (`X-Bank-Signature: sha256=...`).
Повтор с тем же `notification_id` возвращает `duplicate: true` и не меняет состояние повторно.

Simulator шлёт webhook после authorize/capture/void/refund, если заданы
`PAYMENTS_BANK_WEBHOOK_URL` и `BANK_WEBHOOK_SECRET`. Повторная доставка:
`POST /bank/operations/{operation_id}/notify`.

## Resilience

- Банк: `BANK_TIMEOUT`, semaphore `BANK_MAX_CONCURRENT`, circuit breaker (`BANK_CB_*`).
- `5xx`, `408` и `429` — временный сбой: retry + backoff и учёт в circuit breaker. Прочие `4xx` — окончательный отказ и не открывают breaker.
- Сверка unknown-шага через `GET /bank/operations/{id}` или, если ответ потерян целиком, через `GET /bank/operations?idempotency_key=`. Команда повторяется только когда банк её не записывал.
- Временный сбой (`ErrTemporary`) → retry/backoff; окончательный decline → стоп/компенсация.
- Simulator: `X-Bank-Fault: drop_response` (операция записана, ответ «потерян»), `BANK_WEBHOOK_DELAY` для задержанных webhook.

## Worker (Outbox → Kafka, Saga recovery)

`cmd/worker` публикует `payment.state_changed` из Outbox и продолжает незавершённые Saga с backoff / компенсациями (`void` / `cancel` / `refund`). Несколько воркеров безопасны за счёт `FOR UPDATE SKIP LOCKED`.

## Эндпоинты и наблюдаемость

- Структурированные JSON-логи (`slog`), `X-Correlation-ID`.
- Метрики: `payments_http_requests_total`, `payments_http_request_duration_seconds`.
- Дашборд Grafana: **Payments HTTP**.
