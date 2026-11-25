# MediaPulse


```powershell
cd services/payments
docker compose --profile obs up -d --build
```

- API: http://localhost:8081  
- Grafana: http://localhost:3000  
- Prometheus: http://localhost:9090  


```bash
make payments-test
make images-local
```
