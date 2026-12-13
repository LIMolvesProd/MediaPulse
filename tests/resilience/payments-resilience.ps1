# Resilience checks owned by Payments and the bank simulator.
Set-Location "$PSScriptRoot\..\..\services\payments"
go test ./internal/reconciliation/ ./internal/payment/saga/ ./internal/outbox/ ./internal/adapters/bank/ -count=1
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Set-Location "$PSScriptRoot\..\..\tools\simulator"
go test ./internal/bank/ -count=1
exit $LASTEXITCODE
