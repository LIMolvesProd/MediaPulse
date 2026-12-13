# Локальный запуск: Payments и Simulator

Инструкция для Go-части MediaPulse. Platform запускается отдельно по своему README.

## Docker Compose

```powershell
cd services/payments
docker compose up -d --build
```

Поднимаются PostgreSQL, Kafka, Redis, Simulator, Payments API и `payments-worker`.

| Сервис | Адрес |
|---|---|
| Payments API | http://localhost:8081 |
| Simulator (банк и источники) | http://localhost:8091 |
| PostgreSQL Payments | `localhost:5433` |
| PostgreSQL Simulator | `localhost:5434` |
| Kafka | `localhost:9092` |

Prometheus и Grafana вынесены в профиль `obs`:

```powershell
docker compose --profile obs up -d --build
```

| Сервис | Адрес |
|---|---|
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3000 |

Проверка:

```powershell
curl.exe -s http://localhost:8081/health
curl.exe -s http://localhost:8081/ready
curl.exe -s http://localhost:8081/metrics | Select-Object -First 5
docker compose logs -f worker
```

## Запуск без Docker для приложений

```powershell
cd services/payments
docker compose up -d postgres simulator-db redis kafka simulator
Copy-Item .env.example .env
go run ./cmd/api
go run ./cmd/worker
```

`DATABASE_URL`, `BANK_BASE_URL` и `KAFKA_BROKERS` в `.env.example` уже указывают на порты compose.
Для saga recovery нужен Platform: задайте `PLATFORM_BASE_URL` и `PLATFORM_PURCHASE_TOKEN`.

## Банк и сценарии отказов

Simulator использует отдельную БД и идемпотентные команды банка.

```powershell
# Счёт для демонстрации
curl.exe -s http://localhost:8091/bank/accounts/acct-demo

# Операция записана, но ответ потерян
curl.exe -s -D - -o NUL -X POST http://localhost:8091/bank/authorize `
  -H "Content-Type: application/json" `
  -H "Idempotency-Key: demo-auth" `
  -H "X-Bank-Fault: drop_response" `
  -d "{\"account_id\":\"acct-demo\",\"amount_kopecks\":50000,\"currency\":\"RUB\"}"

# Поиск записанной операции по ключу идемпотентности
curl.exe -s "http://localhost:8091/bank/operations?idempotency_key=demo-auth"
```

Задержанный webhook включается переменной `BANK_WEBHOOK_DELAY` у Simulator.
Повторная отправка уже записанной операции:

```powershell
curl.exe -s -X POST http://localhost:8091/bank/operations/<operation_id>/notify
```

## Проверки

```powershell
make payments-test
```

или:

```powershell
cd services/payments; go test ./...
cd tools/simulator; go test ./...
```

Сценарии устойчивости: `tests/resilience/payments-resilience.ps1`.

## Что дальше

- Kubernetes: [local-kubernetes.md](local-kubernetes.md).
- Восстановление платежей: [../runbooks/payments-recovery.md](../runbooks/payments-recovery.md).
