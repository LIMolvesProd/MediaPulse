# Локальный стенд: kind + Helm (этап 1)

## Требования

- Docker
- [kind](https://kind.sigs.k8s.io/)
- kubectl, Helm 3
- Собранные образы: `mediapulse-platform:local`, `mediapulse-payments:local`

## 1. Кластер

```bash
kind create cluster --config deploy/infrastructure/kind/cluster.yaml
```

## 2. Секреты (один namespace, например `mediapulse`)

```bash
kubectl create namespace mediapulse

kubectl -n mediapulse create secret generic platform-config \
  --from-literal=APP_KEY=base64:CHANGE_ME \
  --from-literal=DB_PASSWORD=platform-secret

kubectl -n mediapulse create secret generic payments-config \
  --from-literal=DB_PASSWORD=payments-secret
```

Пароль `payments-secret` должен совпадать с тем, что используется при инициализации роли `payments` в PostgreSQL.

## 3. PostgreSQL

```bash
kubectl -n mediapulse apply -f deploy/infrastructure/postgres/postgres.yaml
kubectl -n mediapulse wait --for=condition=ready pod -l app=postgres --timeout=120s
```

## 4. Образы в kind

```bash
docker build -t mediapulse-platform:local services/platform
docker build -t mediapulse-payments:local services/payments
kind load docker-image mediapulse-platform:local
kind load docker-image mediapulse-payments:local
```

## 5. Helm

```bash
helm upgrade --install mediapulse deploy/helm/mediapulse \
  -n mediapulse \
  -f deploy/helm/mediapulse/values.yaml \
  -f deploy/helm/mediapulse/values-local.yaml
```

## 6. Проверка Payments

```bash
kubectl -n mediapulse port-forward svc/payments 8080:8080
curl -s http://127.0.0.1:8080/health
curl -s http://127.0.0.1:8080/ready
curl -s http://127.0.0.1:8080/metrics | head
```

## 7. Проверка Platform

```bash
kubectl -n mediapulse port-forward svc/platform 8081:80
curl -s -o /dev/null -w "%{http_code}" http://127.0.0.1:8081/up
```