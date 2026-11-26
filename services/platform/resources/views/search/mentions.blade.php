<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Поиск упоминаний · {{ $workspace->name }}</title>
</head>
<body>
    <main>
        <p><a href="{{ route('workspaces.show', $workspace) }}">{{ $workspace->name }}</a></p>
        <h1>Поиск упоминаний</h1>

        @if ($errors->any())
            <ul role="alert">
                @foreach ($errors->all() as $error)
                    <li>{{ $error }}</li>
                @endforeach
            </ul>
        @endif

        <form method="get" action="{{ route('workspaces.mentions.index', $workspace) }}">
            <label>Текст <input name="q" value="{{ $filters['q'] ?? '' }}" maxlength="200"></label>
            <label>Источник
                <select name="source">
                    <option value="">Все источники</option>
                    @foreach ($sources as $source)
                        <option value="{{ $source }}" @selected(($filters['source'] ?? null) === $source)>{{ $source }}</option>
                    @endforeach
                </select>
            </label>
            <label>С даты (UTC) <input type="date" name="from" value="{{ $filters['from'] ?? '' }}"></label>
            <label>По дату (UTC) <input type="date" name="to" value="{{ $filters['to'] ?? '' }}"></label>
            <label>Тема
                <select name="topic">
                    <option value="">Все темы</option>
                    @foreach ($topics as $topic)
                        <option value="{{ $topic->id }}" @selected((int) ($filters['topic'] ?? 0) === (int) $topic->id)>{{ $topic->name }}</option>
                    @endforeach
                </select>
            </label>
            <button type="submit">Найти</button>
        </form>

        @forelse ($mentions as $mention)
            @if ($loop->first)
                <p>Показано {{ count($mentions) }} упоминаний. Лимит 50.</p>
            @endif
            <article>
                <h2>{{ $mention['external_id'] }}</h2>
                <p>{{ $mention['source_key'] }} · {{ $mention['published_at'] }}</p>
                <p>{{ $mention['text'] }}</p>
            </article>
        @empty
            <p>Упоминания не найдены.</p>
        @endforelse
    </main>
</body>
</html>
