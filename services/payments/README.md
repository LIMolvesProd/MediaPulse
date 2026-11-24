# Payments (Go)

Платёжный сервис MediaPulse.

## Docker: API + БД

```powershell
cd services/payments
docker compose up -d --build
```

С метриками (задача **1.7**):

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
docker compose up -d postgres
Copy-Item .env.example .env
go run ./cmd/api
```

## Эндпоинты и наблюдаемость

- Структурированные JSON-логи (`slog`), `X-Correlation-ID`.
- Метрики: `payments_http_requests_total`, `payments_http_request_duration_seconds`.
- Дашборд Grafana: **Payments HTTP**.

## Kubernetes

[docs/onboarding/local-kubernetes.md](../../docs/onboarding/local-kubernetes.md)

## Переменные

См. [.env.example](.env.example).
