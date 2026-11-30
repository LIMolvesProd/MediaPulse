<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Пакеты отчётов · {{ $workspace->name }}</title>
</head>
<body>
    <main>
        <p><a href="{{ route('workspaces.reports.index', $workspace) }}">К отчётам</a></p>
        <h1>Пакеты отчётов</h1>
        <dl>
            <dt>Доступно бесплатных отчётов</dt>
            <dd>{{ $available['free'] }}</dd>
            <dt>Доступно купленных отчётов</dt>
            <dd>{{ $available['paid'] }}</dd>
        </dl>

        @if ($errors->any())
            <p role="alert">{{ $errors->first() }}</p>
        @endif

        @if ($activeOrder)
            <p><a href="{{ route('workspaces.purchase.show', [$workspace, $activeOrder->id]) }}">Открыть текущий заказ</a></p>
        @elseif ($configured)
            @foreach ($catalog as $package)
                <form method="post" action="{{ route('workspaces.purchase.store', $workspace) }}">
                    @csrf
                    <input type="hidden" name="package_code" value="{{ $package['package_code'] }}">
                    <input type="hidden" name="purchase_key" value="{{ $purchaseKey }}">
                    <button type="submit">Купить {{ $package['report_count'] }} отчётов за {{ number_format($package['price_kopecks'] / 100, 2, ',', ' ') }} ₽</button>
                </form>
            @endforeach
        @else
            <p role="status">Покупка сейчас недоступна.</p>
        @endif
    </main>
</body>
</html>
