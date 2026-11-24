# Вклад в MediaPulse

1. Ветка от актуальной `develop`: `feat/<краткое-имя>`.
2. Проверки до push:
   - Go: `cd services/payments && go test ./...`
   - PHP: `cd services/platform && php artisan test` (когда трогаете Platform)
3. PR в `develop`, шаблон PR заполнить.
4. Ревью второго участника обязательно.
5. После приёмки этапа — merge `develop` → `main` отдельным PR.