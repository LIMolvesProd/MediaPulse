# MediaPulse

Мониторинг упоминаний: Platform (PHP), Payments (Go), Simulator (Go).

## Быстрый старт

| Сервис | Локально (Docker Compose) | Kubernetes (kind) |
|--------|---------------------------|-------------------|
| Payments | [services/payments/README.md](services/payments/README.md) | [docs/onboarding/local-kubernetes.md](docs/onboarding/local-kubernetes.md) |
| Platform | см. `services/platform` | то же |

## Разработка

- Ветки: `feat/*` → PR в `develop`
- Границы сервисов: [docs/architecture/service-boundaries.md](docs/architecture/service-boundaries.md)

## Makefile

```bash
make payments-test
make images-local
```