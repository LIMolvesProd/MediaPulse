<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Application;

use RuntimeException;

final class PurchaseError extends RuntimeException
{
    public function __construct(
        public readonly int $status,
        public readonly string $errorCode,
        string $message,
        public readonly ?string $orderId = null,
    ) {
        parent::__construct($message);
    }
}
