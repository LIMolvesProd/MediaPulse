<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Domain;

use DomainException;

final class MentionVersionConflict extends DomainException {}
