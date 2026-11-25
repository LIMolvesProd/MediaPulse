<?php

declare(strict_types=1);

namespace App\Modules\Search\Presentation;

use App\Modules\Identity\Domain\Workspace;
use App\Modules\Search\Application\SearchMentions;
use Illuminate\Http\Client\HttpClientException;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\Rule;
use Illuminate\View\View;
use RuntimeException;

final class MentionSearchController
{
    public function __invoke(Request $request, Workspace $workspace, SearchMentions $search): View
    {
        $workspaceId = (int) $workspace->getKey();
        $filters = $request->validate([
            'q' => ['nullable', 'string', 'max:200'],
            'source' => ['nullable', 'string', 'max:255'],
            'from' => ['nullable', 'date_format:Y-m-d'],
            'to' => ['nullable', 'date_format:Y-m-d', Rule::when($request->filled('from'), 'after_or_equal:from')],
            'topic' => ['nullable', 'integer', Rule::exists('monitoring_topics', 'id')->where('workspace_id', $workspaceId)],
        ]);

        try {
            $mentions = $search->run($workspaceId, $filters);
        } catch (HttpClientException|RuntimeException) {
            abort(503, 'Поиск упоминаний временно недоступен.');
        }

        return view('search.mentions', [
            'workspace' => $workspace,
            'filters' => $filters,
            'mentions' => $mentions,
            'topics' => DB::table('monitoring_topics')->where('workspace_id', $workspaceId)->orderBy('name')->get(['id', 'name']),
            'sources' => DB::table('mentions')->where('workspace_id', $workspaceId)->distinct()->orderBy('source_key')->pluck('source_key'),
        ]);
    }
}
