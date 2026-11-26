<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Отчёт по упоминаниям</title>
</head>
<body>
    <main>
        <h1>Отчёт по упоминаниям</h1>
        <table>
            <thead>
                <tr><th scope="col">Источник</th><th scope="col">Упоминания</th></tr>
            </thead>
            <tbody>
                @foreach ($summary['by_source'] as $source => $count)
                    <tr><th scope="row">{{ $source }}</th><td>{{ $count }}</td></tr>
                @endforeach
            </tbody>
            <tfoot>
                <tr><th scope="row">Всего</th><td>{{ $summary['total_mentions'] }}</td></tr>
            </tfoot>
        </table>
    </main>
</body>
</html>
