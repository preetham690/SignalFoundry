"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useScan } from "@/lib/hooks";
import {
  formatDateTime,
  formatNumber,
  joinList,
} from "@/lib/format";
import { SCAN_STATUS_LABELS, isTerminalScan } from "@/lib/constants";
import { scanStatusTone } from "@/lib/tones";
import { PageHeader } from "@/components/ui/PageHeader";
import { Button } from "@/components/ui/Button";
import { Card, CardHeader } from "@/components/ui/Card";
import { Badge } from "@/components/ui/Badge";
import { ProgressBar } from "@/components/ui/ProgressBar";
import { Spinner } from "@/components/ui/Spinner";

export default function ScanDetailPage() {
  const params = useParams<{ id: string }>();
  const id = Number(params.id);
  const {
    scan,
    progress,
    status,
    active,
    loading,
    error,
    start,
    cancel,
  } = useScan(id, { enabled: Number.isFinite(id) });

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center py-24">
        <Spinner className="h-6 w-6 text-neutral-400" />
        <p className="mt-3 text-sm text-neutral-500">Loading scan…</p>
      </div>
    );
  }

  if (error && !scan) {
    return (
      <>
        <PageHeader title={`Scan ${id}`} description="Scan details & progress." />
        <Card>
          <div className="px-4 py-6 sm:px-5">
            <p className="text-sm text-neutral-600">{error.message}</p>
            <code className="mt-1 block font-mono text-xs text-neutral-400">
              {error.code}
            </code>
          </div>
        </Card>
      </>
    );
  }

  if (!scan) return null;

  const discovered = progress?.repositories_discovered ?? 0;
  const processed = progress?.repositories_processed ?? 0;
  const repoPct =
    discovered > 0
      ? Math.round((processed / discovered) * 100)
      : active
        ? 0
        : 100;
  const showProgress = !isTerminalScan(status || undefined);

  return (
    <>
      <PageHeader
        title={scan.name}
        description="Scan details, progress and results."
        action={
          <div className="flex items-center gap-2">
            <Badge tone={scanStatusTone(status as keyof typeof SCAN_STATUS_LABELS)} dot>
              {SCAN_STATUS_LABELS[status as keyof typeof SCAN_STATUS_LABELS] ??
                status}
            </Badge>
            {(status === "queued" ||
              status === "failed" ||
              status === "cancelled") && (
              <Button variant="primary" onClick={start}>
                {status === "queued" ? "Start scan" : "Retry scan"}
              </Button>
            )}
            {active && (
              <Button variant="danger" onClick={cancel}>
                Cancel scan
              </Button>
            )}
          </div>
        }
      />

      {status === "failed" && (
        <Card className="mb-6 border-red-200 bg-red-50">
          <CardHeader title="Scan failed" />
          <div className="px-4 py-3 sm:px-5">
            <p className="text-sm text-red-700">
              {scan.error_message || "The scan did not complete successfully."}
            </p>
            <p className="mt-1 text-xs text-red-500">
              You can start it again to retry, or review the partial results below.
            </p>
          </div>
        </Card>
      )}
      {status === "cancelled" && (
        <Card className="mb-6 border-neutral-200 bg-neutral-50">
          <CardHeader title="Scan was cancelled" />
          <div className="px-4 py-3 sm:px-5">
            <p className="text-sm text-neutral-600">
              This scan was stopped before finishing. Partial results, if any, are
              shown below.
            </p>
          </div>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <Card>
            <CardHeader
              title="Progress"
              description={showProgress ? "Live · updates every few seconds" : "Final"}
            />
            <div className="space-y-5 p-4 sm:p-5">
              <div>
                <div className="mb-1.5 flex items-center justify-between text-sm">
                  <span className="text-neutral-600">
                    Phase:{" "}
                    <span className="font-medium text-neutral-800">
                      {progress?.phase || "—"}
                    </span>
                  </span>
                  <span className="tnum text-neutral-500">{repoPct}%</span>
                </div>
                <ProgressBar
                  value={processed}
                  max={Math.max(discovered, 1)}
                  tone={status === "failed" ? "danger" : "accent"}
                />
                <p className="mt-1 text-xs text-neutral-400">
                  {formatNumber(processed)} of {formatNumber(discovered)}{" "}
                  repositories processed
                </p>
              </div>

              <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                <Counter
                  label="Repos discovered"
                  value={progress?.repositories_discovered}
                />
                <Counter label="Issues collected" value={progress?.issues_collected} />
                <Counter
                  label="Evidence created"
                  value={progress?.evidence_records_created}
                />
                <Counter label="Opportunities" value={scan.opportunities_found} />
              </div>

              {progress?.last_error && active && (
                <p className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-700">
                  {progress.last_error}
                </p>
              )}
            </div>
          </Card>
        </div>

        {/* Configuration + results */}
        <div className="space-y-6">
          <Card>
            <CardHeader title="Configuration" />
            <dl className="space-y-3 p-4 text-sm sm:p-5">
              <ConfigRow label="Objective" value={scan.objective} />
              <ConfigRow label="Repo queries" value={joinList(scan.repo_queries)} mono />
              <ConfigRow
                label="Issue queries"
                value={joinList(scan.issue_queries)}
                mono
              />
              <ConfigRow label="Language" value={scan.language_filter || "—"} />
              <ConfigRow label="Min stars" value={String(scan.min_stars)} />
              <div className="grid grid-cols-2 gap-2 border-t border-neutral-100 pt-3">
                <MiniStat
                  label="Repos / run"
                  value={formatNumber(scan.limits.max_repositories)}
                />
                <MiniStat
                  label="Issues / repo"
                  value={formatNumber(scan.limits.max_issues_per_repo)}
                />
                <MiniStat
                  label="Comments / issue"
                  value={formatNumber(scan.limits.max_comments_per_issue)}
                />
                <MiniStat
                  label="Search pages"
                  value={formatNumber(scan.limits.max_search_pages)}
                />
              </div>
            </dl>
          </Card>

          <Card>
            <CardHeader title="Results" />
            <div className="grid grid-cols-2 gap-4 p-4 sm:grid-cols-3 sm:p-5">
              <Counter label="Repos" value={scan.repositories_inspected} />
              <Counter label="Issues" value={scan.issues_collected} />
              <Counter
                label="Evidence"
                value={progress?.evidence_records_created}
              />
              <Counter label="Clusters" value={undefined} />
              <Counter label="Opps" value={scan.opportunities_found} />
            </div>
            {status === "failed" && (
              <div className="border-t border-red-100 bg-red-50 p-4 sm:p-5">
                <p className="text-xs font-medium uppercase tracking-wide text-red-600">
                  Failed stage
                </p>
                <p className="mt-1 text-sm text-red-700">
                  {progress?.last_error || scan.error_message || "Unknown failure"}
                </p>
              </div>
            )}
            <div className="grid grid-cols-1 gap-2 border-t border-neutral-100 p-4 sm:grid-cols-2 sm:p-5">
              <Link
                href={`/evidence?scan_id=${scan.id}`}
                className="rounded-md border border-neutral-200 px-3 py-2 text-center text-sm font-medium text-neutral-700 hover:bg-neutral-50"
              >
                View evidence
              </Link>
              <Link
                href={`/opportunities?scan_id=${scan.id}`}
                className="rounded-md border border-neutral-200 px-3 py-2 text-center text-sm font-medium text-neutral-700 hover:bg-neutral-50"
              >
                View opportunities
              </Link>
            </div>
          </Card>
        </div>
      </div>

      <div className="mt-6 text-xs text-neutral-400">
        Created {formatDateTime(scan.created_at)}
        {scan.started_at && ` · started ${formatDateTime(scan.started_at)}`}
        {scan.completed_at && ` · finished ${formatDateTime(scan.completed_at)}`}
      </div>
    </>
  );
}

function Counter({ label, value }: { label: string; value?: number }) {
  return (
    <div className="rounded-lg border border-neutral-200 bg-neutral-50 p-3">
      <div className="tnum text-xl font-semibold text-neutral-900">
        {value != null ? formatNumber(value) : "—"}
      </div>
      <div className="text-[11px] uppercase tracking-wide text-neutral-400">
        {label}
      </div>
    </div>
  );
}

function ConfigRow({
  label,
  value,
  mono,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div>
      <dt className="text-xs font-medium uppercase tracking-wide text-neutral-400">
        {label}
      </dt>
      <dd
        className={
          "mt-0.5 break-words text-sm text-neutral-700 " + (mono ? "font-mono text-xs" : "")
        }
      >
        {value || "—"}
      </dd>
    </div>
  );
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="tnum text-sm font-semibold text-neutral-800">{value}</div>
      <div className="text-[11px] text-neutral-400">{label}</div>
    </div>
  );
}
