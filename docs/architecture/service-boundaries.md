# Границы сервисов MediaPulse (задача 1.2)

## Кто инициирует взаимодействие

| Сценарий | Инициатор | Исполнитель | Результат |
|----------|-----------|-------------|-----------|
| Вход пользователя | Браузер | Platform | Сессия |
| Сбор упоминаний | Platform (ETL) | Simulator (источники) | Нормализованные упоминания |
| Создание заказа | Platform | Platform (Billing) | Заказ |
| Создание платежа | Platform | Payments | Платёж |
| Холд / списание | Payments | Simulator (банк) | Операция в банке |
| Резерв / активация пакета | Payments | Platform (внутренний API) | Квота пакета |
| Webhook банка | Simulator | Payments | Обновление состояния денег |

## Наблюдаемость (1.7)

- HTTP-логи payments: JSON (`slog`), поле `correlation_id`.
- Заголовок `X-Correlation-ID` принимается и возвращается.
- Метрики: `GET /metrics` (`payments_http_requests_total`, `payments_http_request_duration_seconds`).
- Сбор: Prometheus; отображение: Grafana (дашборд Payments HTTP).
