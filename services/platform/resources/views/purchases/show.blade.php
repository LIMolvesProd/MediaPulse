<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Статус покупки · {{ $workspace->name }}</title>
</head>
<body>
    <main>
        <p><a href="{{ route('workspaces.purchase.index', $workspace) }}">К пакету и квоте</a></p>
        <h1>Статус покупки</h1>
        <p>{{ $order->report_count }} отчётов за {{ number_format($order->price_kopecks / 100, 2, ',', ' ') }} ₽</p>

        @error('purchase')
            <p role="alert">{{ $message }}</p>
        @enderror

        <dl>
            <dt>Заказ</dt>
            <dd>{{ match ($order->status) {
                'created' => 'Создан',
                'processing' => 'Обрабатывается',
                'completed' => 'Завершён',
                'failed' => 'Закрыт с ошибкой',
            } }}</dd>
            <dt>Платёж</dt>
            <dd>{{ match ($paymentState?->value) {
                'pending' => 'Ожидает обработки',
                'held' => 'Деньги удержаны',
                'captured' => 'Деньги списаны',
                'declined' => 'Банк отклонил платёж',
                'voided' => 'Холд снят',
                'refunded' => 'Деньги возвращены',
                null => 'Статус пока неизвестен',
            } }}</dd>
            <dt>Пакет</dt>
            <dd>{{ match ($order->package_status) {
                'reserved' => 'Зарезервирован',
                'active' => 'Пакет начислен',
                'cancelled' => 'Резерв отменён',
                null => 'Ожидает начисления',
            } }}</dd>
        </dl>

        @if ($order->package_status === 'active')
            <p><a href="{{ route('workspaces.reports.index', $workspace) }}">Перейти к созданию отчёта</a></p>
        @endif

        <p><a href="{{ route('workspaces.purchase.show', [$workspace, $order->id]) }}">Обновить статус</a></p>
        @if ($canContinue)
            <form method="post" action="{{ route('workspaces.purchase.retry', [$workspace, $order->id]) }}">
                @csrf
                <button type="submit">Продолжить оплату</button>
            </form>
        @endif
    </main>
</body>
</html>
