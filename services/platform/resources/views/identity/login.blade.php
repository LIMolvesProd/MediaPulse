<!doctype html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Вход в MediaPulse</title>
</head>
<body>
    <main>
        <h1>Вход в MediaPulse</h1>
        <form method="post" action="{{ route('login.store') }}">
            @csrf
            <p>
                <label for="email">Электронная почта</label>
                <input id="email" name="email" type="email" autocomplete="username" value="{{ old('email') }}" required>
            </p>
            @error('email')
                <p role="alert">{{ $message }}</p>
            @enderror
            <p>
                <label for="password">Пароль</label>
                <input id="password" name="password" type="password" autocomplete="current-password" required>
            </p>
            @error('password')
                <p role="alert">{{ $message }}</p>
            @enderror
            <button type="submit">Войти</button>
        </form>
    </main>
</body>
</html>
