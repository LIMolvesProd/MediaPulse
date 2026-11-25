<?php

declare(strict_types=1);

namespace App\Modules\Ingestion\Presentation;

use App\Modules\Ingestion\Application\ImportMentions;
use App\Modules\Ingestion\Application\SourceBatch;
use App\Modules\Ingestion\Domain\MentionVersionConflict;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use InvalidArgumentException;
use JsonException;
use RuntimeException;

final class SimulatorWebhookController
{
    public function __invoke(Request $request, ImportMentions $import): Response|JsonResponse
    {
        $token = config('ingestion.webhook_token');
        if (! is_string($token) || $token === '' || $request->getUser() !== 'simulator'
            || ! hash_equals($token, (string) $request->getPassword())) {
            abort(404);
        }

        $workspace = filter_var(config('ingestion.webhook_workspace_id'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        if ($workspace === false) {
            return $this->error(503, 'temporarily_unavailable', 'The simulator workspace is not configured.');
        }

        try {
            $publication = json_decode($request->getContent(), true, flags: JSON_THROW_ON_ERROR);
            if (! $request->isJson() || ! is_array($publication)
                || array_diff(array_keys($publication), ['external_id', 'version', 'published_at', 'text']) !== []) {
                throw new InvalidArgumentException('Invalid publication.');
            }

            $import->processBatch($workspace, 'webhook', new SourceBatch([$publication], null));
        } catch (JsonException|InvalidArgumentException) {
            return $this->error(400, 'invalid_request', 'The request does not match the contract.');
        } catch (MentionVersionConflict) {
            return $this->error(409, 'version_conflict', 'The same publication version has different content.');
        } catch (RuntimeException $error) {
            report($error);

            return $this->error(503, 'temporarily_unavailable', 'Try again later.');
        }

        return response()->noContent();
    }

    private function error(int $status, string $code, string $message): JsonResponse
    {
        return response()->json(['code' => $code, 'message' => $message], $status);
    }
}
