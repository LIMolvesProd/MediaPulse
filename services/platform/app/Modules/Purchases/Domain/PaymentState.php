<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Domain;

enum PaymentState: string
{
    case Pending = 'pending';
    case Held = 'held';
    case Captured = 'captured';
    case Declined = 'declined';
    case Voided = 'voided';
    case Refunded = 'refunded';

    public function canAdvanceTo(self $next): bool
    {
        return match ($this) {
            $next, self::Pending => true,
            self::Held => in_array($next, [self::Captured, self::Voided, self::Refunded], true),
            self::Captured => $next === self::Refunded,
            self::Declined, self::Voided, self::Refunded => false,
        };
    }
}
