# Локальный стенд: kind + Helm

## Требования

- Docker, kind, kubectl, Helm 3
- Образы: `mediapulse-platform:local`, `mediapulse-payments:local`, `mediapulse-simulator:local`

## Кластер и секреты

```bash
kind create cluster --config deploy/infrastructure/kind/cluster.yaml
kubectl create namespace mediapulse

kubectl -n mediapulse create secret generic platform-config \
  --from-literal=APP_KEY=base64:CHANGE_ME \
  --from-literal=DB_PASSWORD=platform-secret

kubectl -n mediapulse create secret generic payments-config \
  --from-literal=DB_PASSWORD=payments-secret \
  --from-literal=PLATFORM_PURCHASE_TOKEN=dev-token \
  --from-literal=BANK_WEBHOOK_SECRET=dev-bank-webhook-secret

kubectl -n mediapulse create secret generic simulator-config \
  --from-literal=DB_PASSWORD=simulator-secret
```

## PostgreSQL и образы

```bash
kubectl -n mediapulse apply -f deploy/infrastructure/postgres/postgres.yaml
kubectl -n mediapulse apply -f deploy/infrastructure/kafka/kafka.yaml
kubectl -n mediapulse wait --for=condition=ready pod -l app=postgres --timeout=120s
kubectl -n mediapulse wait --for=condition=ready pod -l app=kafka --timeout=180s

docker build -t mediapulse-platform:local services/platform
docker build -t mediapulse-payments:local services/payments
docker build -t mediapulse-simulator:local tools/simulator
kind load docker-image mediapulse-platform:local
kind load docker-image mediapulse-payments:local
kind load docker-image mediapulse-simulator:local
```

## Helm

```bash
helm upgrade --install mediapulse deploy/helm/mediapulse \
  -n mediapulse \
  -f deploy/helm/mediapulse/values.yaml \
  -f deploy/helm/mediapulse/values-local.yaml
```

## Smoke

```bash
kubectl -n mediapulse port-forward svc/payments 8080:8080
curl -s http://127.0.0.1:8080/health
curl -s http://127.0.0.1:8080/ready
curl -s http://127.0.0.1:8080/metrics | head
```

Аннотации `prometheus.io/scrape` на Deployment payments позволяют подключить Prometheus Operator / sidecar позже.
