# Payments (Go)

Платёжный сервис MediaPulse. Задача **1.3**: HTTP API, конфигурация, PostgreSQL, миграции, graceful shutdown, health/readiness.

## Запуск в Docker (API + БД)

```powershell
cd services/payments
docker compose up -d --build
```

Проверки:

```powershell
curl http://localhost:8081/health
curl http://localhost:8081/ready
docker compose ps
```

Логи API: `docker compose logs api -f`

Остановка: `docker compose down` (данные БД сохраняются). С удалением тома: `docker compose down -v`

Postgres с хоста (опционально): `localhost:5433`, пользователь/БД `payments`.

## Локальный запуск Go без образа API

Только БД в Docker:

```powershell
docker compose up -d postgres
Copy-Item .env.example .env
go run ./cmd/api
```

Отдельно миграции: `go run ./cmd/migrate`

## Эндпоинты

- `GET /health` — процесс жив.
- `GET /ready` — доступна БД (ping пула).
- `GET /metrics` — метрики Prometheus.
- Заголовок `X-Correlation-ID` пробрасывается или генерируется.

## Kubernetes

См. [docs/onboarding/local-kubernetes.md](../../docs/onboarding/local-kubernetes.md).

## Переменные окружения

См. [.env.example](.env.example).