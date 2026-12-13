<?php

declare(strict_types=1);

namespace App\Modules\Reporting\Presentation;

use App\Modules\Identity\Domain\Workspace;
use App\Modules\Reporting\Application\ReportExports;
use App\Modules\Reporting\Application\RequestReport;
use App\Modules\Reporting\Domain\ReportPeriod;
use App\Modules\Reporting\Domain\ReportQuotaExhausted;
use App\Modules\Reporting\Domain\ReportStatus;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Validation\Rule;
use Illuminate\Validation\ValidationException;
use Illuminate\View\View;
use Symfony\Component\HttpFoundation\StreamedResponse;
use Throwable;

final class WorkspaceReportsController
{
    public function index(Workspace $workspace): View
    {
        return view('reports.index', [
            'workspace' => $workspace,
            'reports' => DB::table('report_snapshots')->where('workspace_id', $workspace->id)
                ->latest()->limit(50)->get(['id', 'status', 'created_at', 'report_day', 'report_end_day']),
        ]);
    }

    public function store(Request $request, Workspace $workspace, RequestReport $reports): RedirectResponse
    {
        $input = $request->validate([
            'period' => ['sometimes', 'required', Rule::enum(ReportPeriod::class)],
            'from' => ['exclude_unless:period,range', 'nullable', 'string'],
            'to' => ['exclude_unless:period,range', 'nullable', 'string'],
        ]);
        $period = ReportPeriod::from($input['period'] ?? ReportPeriod::All->value);

        try {
            $reports->run($workspace->id, $period, $input['from'] ?? null, $input['to'] ?? null);
        } catch (ValidationException $error) {
            throw $error;
        } catch (ReportQuotaExhausted) {
            return to_route('workspaces.reports.index', $workspace)
                ->withErrors(['report' => 'Квота отчётов исчерпана.']);
        } catch (Throwable $error) {
            report($error);

            return to_route('workspaces.reports.index', $workspace)
                ->withErrors(['report' => 'Не удалось поставить отчёт в очередь.']);
        }

        return to_route('workspaces.reports.index', $workspace)->with('status', 'Отчёт поставлен в очередь.');
    }

    public function download(Workspace $workspace, string $report, string $format, ReportExports $exports): StreamedResponse
    {
        $row = DB::table('report_snapshots')->where('workspace_id', $workspace->id)->where('id', $report)->first();
        abort_if($row === null, 404);
        abort_unless($row->status === ReportStatus::Ready->value, 409, 'Отчёт ещё не готов.');

        $headers = [
            'Content-Type' => ($format === 'html' ? 'text/html' : 'text/csv').'; charset=UTF-8',
            'Cache-Control' => 'private, no-store',
            'X-Content-Type-Options' => 'nosniff',
        ];
        $name = "report-{$report}.{$format}";

        if ($row->export_key === null) {
            $summary = json_decode((string) $row->summary, true, flags: JSON_THROW_ON_ERROR);

            return response()->streamDownload(static function () use ($exports, $format, $summary): void {
                echo $exports->render($format, $summary);
            }, $name, $headers);
        }

        $disk = Storage::disk('reports');
        $path = $exports->path($report, (string) $row->export_key, $format);
        abort_unless($disk->exists($path), 404);

        return $disk->download($path, $name, $headers);
    }
}
