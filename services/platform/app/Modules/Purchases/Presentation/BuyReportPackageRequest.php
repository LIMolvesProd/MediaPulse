<?php

declare(strict_types=1);

namespace App\Modules\Purchases\Presentation;

use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

final class BuyReportPackageRequest extends FormRequest
{
    /** @return array<string, list<mixed>> */
    public function rules(): array
    {
        return [
            'package_code' => ['required', 'string', Rule::in(array_keys(config('purchases.catalog')))],
            'purchase_key' => ['required', 'uuid'],
        ];
    }
}
