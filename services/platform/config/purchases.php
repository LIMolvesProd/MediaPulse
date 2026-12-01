<?php

return [
    'internal_token' => env('PLATFORM_PURCHASE_TOKEN'),
    'payments_url' => env('PAYMENTS_BASE_URL'),
    'bank_account_id' => 'acct-demo',
    'kafka' => [
        'brokers' => env('KAFKA_BROKERS'),
        'topic' => env('KAFKA_TOPIC_PAYMENT_EVENTS', 'payments.payment-state-changed'),
        'group' => env('KAFKA_PAYMENT_INBOX_GROUP', 'platform-payment-inbox'),
    ],
    'catalog' => [
        'reports-10' => ['package_code' => 'reports-10', 'price_kopecks' => 50000, 'report_count' => 10],
    ],
];
