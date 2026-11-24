.PHONY: payments-test payments-image platform-image images-local payments-obs

payments-test:
	cd services/payments && go test ./...

payments-image:
	docker build -t mediapulse-payments:local services/payments

platform-image:
	docker build -t mediapulse-platform:local services/platform

images-local: payments-image platform-image

payments-obs:
	cd services/payments && docker compose --profile obs up -d --build