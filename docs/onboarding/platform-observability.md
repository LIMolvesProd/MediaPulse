# Как посмотреть метрики Platform

Если Platform уже работает в kind-кластере `mediapulse` и отдаёт `/metrics`, начни здесь. Команды для установки или обновления Platform раскрываются внизу.

## 1. Запусти Prometheus и Grafana

Выполни две команды в PowerShell из корня проекта. Если Prometheus и Grafana уже запущены с актуальной конфигурацией, переходи к шагу 2.

```powershell
kubectl --context kind-mediapulse -n mediapulse apply -k observability
kubectl --context kind-mediapulse -n mediapulse rollout status deployment/platform-prometheus deployment/platform-grafana --timeout=180s
```

## 2. Открой две вкладки терминала

**Вкладка 1 — Grafana.** Оставь команду работать и открой [дашборд Platform HTTP](http://127.0.0.1:3000/d/platform-http/platform-http).

```powershell
kubectl --context kind-mediapulse -n mediapulse port-forward service/platform-grafana 3000:3000
```

**Вкладка 2 — Platform.** Эту команду тоже оставь работать.

```powershell
kubectl --context kind-mediapulse -n mediapulse port-forward service/platform 8081:80
```

## 3. Отправь запросы и посмотри графики

Открой [страницу входа Platform](http://127.0.0.1:8081/login) и обнови её несколько раз с паузами в несколько секунд. Чтобы отправить запросы автоматически, используй Postman.

### Проверка через Postman

1. В Postman Desktop создай коллекцию `Platform Observability` и сохрани в ней один запрос `GET http://127.0.0.1:8081/login`.
2. Открой коллекцию и нажми **Run**. Выбери запуск **Functional → Local**. В некоторых версиях этот вариант называется **Run manually**.
3. В **Run configuration** укажи **Iterations** = `10` и **Add a delay of** (или **Delay**) = `2000 ms`. Пауза распределит запросы на несколько опросов Prometheus.
4. Нажми **Start run** или **Run Platform Observability**. В результатах ожидаются десять ответов `200 OK`.

Подожди около 10 секунд и обнови Grafana. На графике запросов проверь линию `200`, а на графике задержки — `p90`, `p95` и `p99`. В конце нажми `Ctrl+C` в обеих вкладках терминала, чтобы закрыть локальный доступ. [Документация Postman Runner](https://learning.postman.com/docs/tests-and-scripts/running-collections/intro-to-collection-runs/#configure-a-collection-run)

<details>
<summary>Как проверить JSON-лог и показания /metrics</summary>

В третьей вкладке отправь запрос с ID `demo-123`, найди этот ID в логах и посмотри показания `/metrics`.

```powershell
curl.exe -s -o NUL -D - -H 'X-Correlation-ID: demo-123' http://127.0.0.1:8081/login
kubectl --context kind-mediapulse -n mediapulse logs deployment/platform --tail=100 | Select-String -SimpleMatch 'demo-123'
curl.exe -s http://127.0.0.1:8081/metrics | Select-String 'platform_http_'
```

Ожидаются ответ `200` с тем же ID, JSON-запись `http.request` и метрики Platform. Счётчики Platform и история локального Prometheus сбрасываются при замене соответствующих Pod.

`/metrics` показывает исходные данные в виде текста. Например, строка `platform_http_requests_total{method="GET",route="/login",status="200"} 12` означает, что текущий Pod обработал 12 таких запросов с момента запуска. Prometheus опрашивает этот счётчик каждые пять секунд, а Grafana показывает скорость запросов, рассчитанную по изменению счётчика.

</details>

## Подготовка Platform

<details>
<summary>Platform уже запущена, но образ нужно обновить</summary>

Эти команды пересобирают образ `mediapulse-platform:local`, загружают его в kind и обновляют Platform. Выполни их из корня проекта, затем вернись к шагу 1.

```powershell
docker build --tag mediapulse-platform:local services/platform
kind load docker-image mediapulse-platform:local --name mediapulse
kubectl --context kind-mediapulse -n mediapulse rollout restart deployment/platform
kubectl --context kind-mediapulse -n mediapulse rollout status deployment/platform --timeout=90s
```

</details>

<details>
<summary>Кластера ещё нет, нужно установить Platform с нуля</summary>

Нужны Docker, kind, kubectl и Helm. Из корня проекта последовательно выполни три блока. Первый создаёт кластер, второй запускает базу, третий устанавливает Platform.

```powershell
kind create cluster --name mediapulse --config deploy/infrastructure/kind/cluster.yaml
kubectl --context kind-mediapulse create namespace mediapulse
```

Создай локальные пароли и ключ приложения. Общий манифест PostgreSQL создаёт базы для обоих сервисов, поэтому ему нужны оба пароля.

```powershell
$adminPassword = [Guid]::NewGuid().ToString('N')
$platformPassword = [Guid]::NewGuid().ToString('N')
$paymentsPassword = [Guid]::NewGuid().ToString('N')
$appKeyBytes = New-Object byte[] 32
$random = [Security.Cryptography.RandomNumberGenerator]::Create()
$random.GetBytes($appKeyBytes)
$random.Dispose()
$appKey = 'base64:' + [Convert]::ToBase64String($appKeyBytes)

$cluster = @('--context', 'kind-mediapulse', '-n', 'mediapulse')
kubectl @cluster create secret generic postgres-auth --from-literal="password=$adminPassword"
kubectl @cluster create secret generic platform-config --from-literal="APP_KEY=$appKey" --from-literal="DB_PASSWORD=$platformPassword"
kubectl @cluster create secret generic payments-config --from-literal="DB_PASSWORD=$paymentsPassword"
kubectl @cluster apply -f deploy/infrastructure/postgres/postgres.yaml
kubectl @cluster rollout status statefulset/postgres --timeout=180s
```

Собери образ и установи Platform. После установки вернись к шагу 1.

```powershell
docker build --tag mediapulse-platform:local services/platform
kind load docker-image mediapulse-platform:local --name mediapulse
helm upgrade --install mediapulse deploy/helm/mediapulse --kube-context kind-mediapulse --namespace mediapulse -f deploy/helm/mediapulse/values-local.yaml --set payments.enabled=false --wait
```

</details>
