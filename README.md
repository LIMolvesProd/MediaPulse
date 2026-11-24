# MediaPulse

Мониторинг упоминаний: Platform (PHP), Payments (Go), Simulator (Go).

## Быстрый старт

| Сервис | Локально | Kubernetes |
|--------|----------|------------|
| Payments + метрики | [docs/onboarding/local-run.md](docs/onboarding/local-run.md) | [docs/onboarding/local-kubernetes.md](docs/onboarding/local-kubernetes.md) |
| Platform | `services/platform` | то же |

```powershell
cd services/payments
docker compose --profile obs up -d --build
```

- API: http://localhost:8081  
- Grafana: http://localhost:3000  
- Prometheus: http://localhost:9090  

## Разработка

- Ветки: `feat/*` → PR в `develop`
- Границы: [docs/architecture/service-boundaries.md](docs/architecture/service-boundaries.md)

```bash
make payments-test
make images-local
```
