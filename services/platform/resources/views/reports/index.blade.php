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
        @error('period')
            <p role="alert">Выбери период отчёта.</p>
        @enderror

        <form method="post" action="{{ route('workspaces.reports.store', $workspace) }}">
            @csrf
            <button type="submit" name="period" value="daily">Создать отчёт за сегодня (UTC)</button>
            <button type="submit" name="period" value="all">Создать отчёт за весь период</button>
        </form>

        <form method="post" action="{{ route('workspaces.reports.store', $workspace) }}">
            @csrf
            <fieldset>
                <legend>Отчёт за выбранный период (UTC)</legend>
                <label for="report-from">С</label>
                <input type="date" id="report-from" name="from" value="{{ old('from') }}" required>
                @error('from')
                    <p role="alert">{{ $message }}</p>
                @enderror
                <label for="report-to">По</label>
                <input type="date" id="report-to" name="to" value="{{ old('to') }}" required>
                @error('to')
                    <p role="alert">{{ $message }}</p>
                @enderror
                <button type="submit" name="period" value="range">Создать отчёт за выбранный период</button>
            </fieldset>
        </form>

        @if ($reports->isEmpty())
            <p>Отчётов пока нет.</p>
        @else
            <table>
                <thead>
                    <tr><th scope="col">Создан</th><th scope="col">Период</th><th scope="col">Статус</th><th scope="col">Скачать</th></tr>
                </thead>
                <tbody>
                    @foreach ($reports as $report)
                        <tr>
                            <td>{{ $report->created_at }}</td>
                            <td>
                                @if ($report->report_day === null)
                                    Весь период
                                @elseif ($report->report_end_day === null || $report->report_end_day === $report->report_day)
                                    {{ $report->report_day }} (UTC)
                                @else
                                    {{ $report->report_day }} — {{ $report->report_end_day }} (UTC)
                                @endif
                            </td>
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
