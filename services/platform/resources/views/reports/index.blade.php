<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Отчёты · {{ $workspace->name }}</title>
</head>
<body>
    <main>
        <p><a href="{{ route('workspaces.show', $workspace) }}">{{ $workspace->name }}</a></p>
        <h1>Отчёты</h1>
        <p><a href="{{ route('workspaces.purchase.index', $workspace) }}">Квота и покупка отчётов</a></p>

        @if (session('status'))
            <p role="status">{{ session('status') }}</p>
        @endif
        @error('report')
            <p role="alert">{{ $message }}</p>
        @enderror

        <form method="post" action="{{ route('workspaces.reports.store', $workspace) }}">
            @csrf
            <button type="submit">Создать отчёт</button>
        </form>

        @if ($reports->isEmpty())
            <p>Отчётов пока нет.</p>
        @else
            <table>
                <thead>
                    <tr><th scope="col">Создан</th><th scope="col">Статус</th><th scope="col">Скачать</th></tr>
                </thead>
                <tbody>
                    @foreach ($reports as $report)
                        <tr>
                            <td>{{ $report->created_at }}</td>
                            <td>{{ match ($report->status) {
                                'queued' => 'В очереди',
                                'running' => 'В работе',
                                'ready' => 'Готов',
                                'failed' => 'Ошибка',
                            } }}</td>
                            <td>
                                @if ($report->status === 'ready')
                                    <a href="{{ route('workspaces.reports.download', [$workspace, $report->id, 'html']) }}">HTML</a>
                                    <a href="{{ route('workspaces.reports.download', [$workspace, $report->id, 'csv']) }}">CSV</a>
                                @endif
                            </td>
                        </tr>
                    @endforeach
                </tbody>
            </table>
        @endif
    </main>
</body>
</html>
