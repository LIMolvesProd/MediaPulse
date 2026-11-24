<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Рабочие пространства · MediaPulse</title>
</head>
<body>
    <main>
        <h1>Рабочие пространства</h1>
        @if ($workspaces->isEmpty())
            <p>У вас пока нет рабочих пространств.</p>
        @else
            <ul>
                @foreach ($workspaces as $workspace)
                    <li><a href="{{ route('workspaces.show', $workspace) }}">{{ $workspace->name }}</a></li>
                @endforeach
            </ul>
        @endif
        <form method="post" action="{{ route('logout') }}">
            @csrf
            <button type="submit">Выйти</button>
        </form>
    </main>
</body>
</html>
