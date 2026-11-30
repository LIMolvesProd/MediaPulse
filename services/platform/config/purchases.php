<?php

return [
    'internal_token' => env('PLATFORM_PURCHASE_TOKEN'),
    'payments_url' => env('PAYMENTS_BASE_URL'),
    'bank_account_id' => 'acct-demo',
    'catalog' => [
        'reports-10' => ['package_code' => 'reports-10', 'price_kopecks' => 50000, 'report_count' => 10],
    ],
];
