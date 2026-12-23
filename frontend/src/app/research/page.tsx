"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { research } from "@/lib/api";
import { usePagedList } from "@/lib/hooks";
import {
  SCAN_STATUS_LABELS,
  SCAN_STATUSES,
} from "@/lib/constants";
import type { Scan, ScanStatus } from "@/lib/types";
import { formatNumber, formatRelative, joinList } from "@/lib/format";
import { scanStatusTone } from "@/lib/tones";
import { Badge } from "@/components/ui/Badge";
import { PageHeader } from "@/components/ui/PageHeader";
import { Button } from "@/components/ui/Button";
import { Card, CardHeader } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { ErrorState } from "@/components/ui/ErrorState";
import { Pagination } from "@/components/ui/Pagination";
import { Spinner } from "@/components/ui/Spinner";
import { controlClass } from "@/components/ui/Field";

const PAGE_SIZE = 10;

export default function ResearchPage() {
  const [status, setStatus] = useState<ScanStatus | "">("");

  const params = useMemo(
    () => ({ status, page: undefined, limit: undefined }),
    [status],
  );
  const list = usePagedList(
    (p) => research.list({ ...p, status: p.status }),
    params,
    PAGE_SIZE,
  );

  return (
    <>
      <PageHeader
        title="Research scans"
        description="Every scan you've queued, run or completed."
        action={
          <Link href="/research/new">
            <Button variant="primary">New scan</Button>
          </Link>
        }
      />

      <Card>
        <CardHeader
          title="All scans"
          description="Filter by lifecycle status."
        />
        <div className="flex flex-col gap-3 border-b border-neutral-100 px-4 py-3 sm:flex-row sm:items-center sm:px-5">
          <select
            aria-label="Filter by status"
            className={controlClass + " sm:max-w-[200px]"}
            value={status}
            onChange={(e) => setStatus(e.target.value as ScanStatus | "")}
          >
            <option value="">All statuses</option>
            {SCAN_STATUSES.map((s) => (
              <option key={s} value={s}>
                {SCAN_STATUS_LABELS[s]}
              </option>
            ))}
          </select>
        </div>

        <div>
          {list.loading ? (
            <div className="flex items-center justify-center py-16">
              <Spinner />
            </div>
          ) : list.error ? (
            <div className="p-4 sm:p-5">
              <ErrorState
                message={list.error.message}
                code={list.error.code}
                title="Couldn't load scans"
                onRetry={list.refetch}
              />
            </div>
          ) : list.items.length === 0 ? (
            <EmptyState
              title={
                status
                  ? `No ${SCAN_STATUS_LABELS[status as ScanStatus]} scans`
                  : "No scans"
              }
              description="Adjust your filters or create a new scan to get started."
              className="m-4"
            />
          ) : (
            <>
              <ul className="divide-y divide-neutral-100">
                {list.items.map((scan) => (
                  <ScanRow key={scan.id} scan={scan} />
                ))}
              </ul>
              <div className="border-t border-neutral-100 px-4 py-3 sm:px-5">
                <Pagination
                  page={list.page}
                  total={list.total}
                  limit={list.limit}
                  canPrev={list.canPrev}
                  canNext={list.canNext}
                  onPageChange={list.setPage}
                />
              </div>
            </>
          )}
        </div>
      </Card>
    </>
  );
}

function ScanRow({ scan }: { scan: Scan }) {
  return (
    <li className="px-4 py-4 sm:px-5">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <Link
              href={`/research/${scan.id}`}
              className="truncate text-sm font-semibold text-neutral-900 hover:text-indigo-600"
            >
              {scan.name}
            </Link>
            <Badge tone={scanStatusTone(scan.status)}>
              {SCAN_STATUS_LABELS[scan.status]}
            </Badge>
          </div>
          <p className="mt-1 line-clamp-2 text-xs text-neutral-500">
            {scan.objective || "No objective set"}
          </p>
          {(scan.repo_queries.length > 0 || scan.issue_queries.length > 0) && (
            <p className="mt-1 truncate font-mono text-[11px] text-neutral-400">
              {joinList(scan.repo_queries)}
              {scan.repo_queries.length > 0 &&
                scan.issue_queries.length > 0 &&
                " · "}
              {joinList(scan.issue_queries)}
            </p>
          )}
        </div>

        <div className="grid shrink-0 grid-cols-3 gap-4 text-right sm:border-l sm:border-neutral-100 sm:pl-4">
          <Metric label="Repos" value={formatNumber(scan.repositories_inspected)} />
          <Metric label="Issues" value={formatNumber(scan.issues_collected)} />
          <Metric
            label="Opportunities"
            value={formatNumber(scan.opportunities_found)}
          />
          <span className="col-span-3 mt-1 text-[11px] text-neutral-400">
            {formatRelative(scan.created_at)}
          </span>
        </div>
      </div>
    </li>
  );
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="tnum text-sm font-semibold text-neutral-800">{value}</div>
      <div className="text-[11px] uppercase tracking-wide text-neutral-400">
        {label}
      </div>
    </div>
  );
}
