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
}
