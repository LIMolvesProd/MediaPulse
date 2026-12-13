# Payments: восстановление после сбоя

Стенд: Payments API, `payments-worker`, Simulator и Kafka. Worker публикует Outbox и продолжает незавершённые покупки. PHP-очередь Platform здесь не описана.

## Потерянный ответ банка

Банк записал операцию, а HTTP-ответ не дошёл. Шаг Saga остаётся `unknown`.

1. Worker перед повтором команды читает статус.
2. Если известен `operation_id`, вызывается `GET /bank/operations/{id}`.
3. Если ответ потерян целиком, вызывается `GET /bank/operations?idempotency_key=...`.
4. `succeeded` продолжает покупку. `declined` останавливает её. `404` значит, что банк команду не записал: worker повторяет её с тем же ключом.
5. Ответы `5xx`, `408` и `429` считаются временным сбоем и повторяются с backoff. Остальные `4xx` — окончательный отказ: circuit breaker не открывается, покупка завершается компенсацией.
6. Повторный refund с тем же ключом возвращает прежнюю операцию и не зачисляет деньги второй раз.

Проверка на Simulator:

```bash
curl -s -D - -o /dev/null -X POST http://127.0.0.1:8090/bank/authorize \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-auth' \
  -H 'X-Bank-Fault: drop_response' \
  -d '{"account_id":"acct-demo","amount_kopecks":50000,"currency":"RUB"}'
curl -s 'http://127.0.0.1:8090/bank/operations?idempotency_key=demo-auth'
```

Первый ответ — `500`. Второй показывает уже записанную операцию.

## Падение между шагами Saga

Состояние шага лежит в PostgreSQL. После старта worker забирает незавершённые платежи (`pending`, `held`, `captured` без `activate`).

- Временный сбой планирует повтор с задержкой. Задержка удваивается и ограничена 5 минутами.
- После `SAGA_MAX_ATTEMPTS` (по умолчанию 5) worker компенсирует: `void` или `refund` в банке и `cancel` резерва в Platform.
- Блокировка строки снимается по таймауту, поэтому упавший worker не держит платёж бесконечно.

```bash
kubectl -n mediapulse rollout restart deployment/payments-worker
kubectl -n mediapulse logs deployment/payments-worker --tail=50
```

В логе ожидаются `saga recovered` или `saga retry scheduled`. Деньги при этом не списываются повторно.

## Падение после записи Outbox

Платёж и событие фиксируются одной транзакцией. Если процесс умер после commit и до подтверждения Kafka, запись остаётся с пустым `published_at`. Следующий запуск публикует тот же `event_id`. Повторная публикация не создаёт второй платёж.

Несколько реплик worker берут разные строки через `FOR UPDATE SKIP LOCKED`.

## Задержанный webhook

Simulator может отправить уведомление позже (`BANK_WEBHOOK_DELAY`). Payments принимает его на `POST /webhooks/bank` только с верной подписью `X-Bank-Signature`. Повтор с тем же `notification_id` возвращает `duplicate: true` и не меняет состояние.

Повторная отправка уже записанной операции:

```bash
curl -s -X POST http://127.0.0.1:8090/bank/operations/<operation_id>/notify
```

## Что смотреть

| Симптом | Куда смотреть |
|---|---|
| Покупка не двигается | логи `payments-worker`, поля `payment_id` и `next_attempt_at` |
| Банк недоступен | circuit breaker открыт, в логе временная ошибка, повторы идут с задержкой |
| Событие не ушло в Kafka | `payments.outbox.published_at IS NULL` |
| Двойное зачисление | один `idempotency_key` на refund и один `operation_id` |
