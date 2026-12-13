<?php

declare(strict_types=1);

namespace App\Modules\Messaging\Application;

final class PlatformJobQueues
{
    public const LIGHT = 'light';

    public const HEAVY = 'heavy';

    public const SHARED = 'reliable';

    public static function name(string $lane): string
    {
        return config('queue.connections.rabbitmq.queue').'.'.$lane;
    }

    /** @return non-empty-list<string> */
    public static function reliable(): array
    {
        return [self::name(self::SHARED), self::name(self::LIGHT), self::name(self::HEAVY)];
    }
}
