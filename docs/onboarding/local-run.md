# Локальный запуск и наблюдение (задача 1.7)

## Payments: API + PostgreSQL

```powershell
cd services/payments
docker compose up -d --build
```

Проверки:

```powershell
Invoke-WebRequest http://localhost:8081/health | Select-Object -Expand Content
Invoke-WebRequest http://localhost:8081/ready | Select-Object -Expand Content
Invoke-WebRequest http://localhost:8081/metrics | Select-Object -Expand Content
```

Логи JSON со структурированными полями и `correlation_id`:

```powershell
docker compose logs api -f
```

Передайте свой correlation id:

```powershell
Invoke-WebRequest http://localhost:8081/health -Headers @{ "X-Correlation-ID" = "demo-123" }
```

## Метрики и дашборд (Prometheus + Grafana)

```powershell
cd services/payments
docker compose --profile obs up -d --build
```

| Сервис | URL |
|--------|-----|
| Payments API | http://localhost:8081 |
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3000 (admin / admin, anonymous Viewer) |

В Grafana: папка **MediaPulse** → дашборд **Payments HTTP** (rate, p95/p99, 5xx).

Targets Prometheus: Status → Targets → job `payments` должен быть **UP**.

## Kind + Helm

См. [local-kubernetes.md](local-kubernetes.md).

## Ошибочная конфигурация

Без `DATABASE_URL` процесс payments завершается при старте с ошибкой валидации конфига (не «молча» падает позже).