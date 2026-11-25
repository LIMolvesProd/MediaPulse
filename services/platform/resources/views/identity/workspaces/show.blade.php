<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>{{ $workspace->name }} · MediaPulse</title>
</head>
<body>
    <main>
        <p><a href="{{ route('workspaces.index') }}">Рабочие пространства</a></p>
        <h1>{{ $workspace->name }}</h1>
        <p><a href="{{ route('workspaces.mentions.index', $workspace) }}">Поиск упоминаний</a></p>
        <p><a href="{{ route('workspaces.reports.index', $workspace) }}">Отчёты</a></p>
    </main>
</body>
</html>
