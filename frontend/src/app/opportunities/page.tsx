"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import type { ReactNode } from "react";
import { Suspense, useMemo, useState } from "react";
import { opportunities } from "@/lib/api";
import { usePagedList } from "@/lib/hooks";
import { formatNumber, formatPercent } from "@/lib/format";
import {
  OPPORTUNITY_STATUSES,
  OPPORTUNITY_STATUS_LABELS,
} from "@/lib/constants";
import type { Opportunity, OpportunityStatus } from "@/lib/types";
import { oppStatusTone, scoreTone } from "@/lib/tones";
import { PageHeader } from "@/components/ui/PageHeader";
import { Card, CardHeader } from "@/components/ui/Card";
import { Badge } from "@/components/ui/Badge";
import { EmptyState } from "@/components/ui/EmptyState";
import { ErrorState } from "@/components/ui/ErrorState";
import { Pagination } from "@/components/ui/Pagination";
import { Spinner } from "@/components/ui/Spinner";
import { controlClass } from "@/components/ui/Field";

const PAGE_SIZE = 15;

function OpportunitiesPageContent() {
  const searchParams = useSearchParams();
  const [filters, setFilters] = useState({
    scan_id: searchParams.get("scan_id") ?? "",
    status: "",
    min_score: "",
    target_user: "",
  });

  const set = (key: string, value: string) =>
    setFilters((f) => ({ ...f, [key]: value }));

  const params = useMemo(
    () => ({
      scan_id: filters.scan_id ? Number(filters.scan_id) : undefined,
      status: (filters.status || undefined) as OpportunityStatus | undefined,
      min_score: filters.min_score ? Number(filters.min_score) : undefined,
      target_user: filters.target_user || undefined,
    }),
    [filters.scan_id, filters.status, filters.min_score, filters.target_user],
  );

  const list = usePagedList<Opportunity, typeof params>(
    (p) => opportunities.list(p),
    params,
    PAGE_SIZE,
  );

  const hasActiveFilters = Object.values(filters).some((v) => v !== "");

  return (
    <>
      <PageHeader
        title="Opportunities"
        description="Ranked ideas for products, tools and services."
      />

      <Card className="mb-4">
        <CardHeader title="Filters" />
        <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4 sm:p-5">
          <LabeledFilter label="Scan">
            <input
              type="number"
              min={1}
              placeholder="Any"
              className={controlClass}
              value={filters.scan_id}
              onChange={(e) => set("scan_id", e.target.value)}
            />
          </LabeledFilter>
          <LabeledFilter label="Status">
            <select
              className={controlClass}
              value={filters.status}
              onChange={(e) => set("status", e.target.value)}
            >
              <option value="">Any</option>
              {OPPORTUNITY_STATUSES.map((s) => (
                <option key={s} value={s}>
                  {OPPORTUNITY_STATUS_LABELS[s]}
                </option>
              ))}
            </select>
          </LabeledFilter>
          <LabeledFilter label="Min score">
            <input
              type="number"
              min={0}
              max={100}
              placeholder="Any"
              className={controlClass}
              value={filters.min_score}
              onChange={(e) => set("min_score", e.target.value)}
            />
          </LabeledFilter>
          <LabeledFilter label="Target user">
            <input
              placeholder="e.g. developers"
              className={controlClass}
              value={filters.target_user}
              onChange={(e) => set("target_user", e.target.value)}
            />
          </LabeledFilter>
        </div>
      </Card>

      <Card>
        <CardHeader
          title={
            <>
              {formatNumber(list.total)} opportunity
              {list.total === 1 ? "" : "ies"}
            </>
          }
          description="Open any result to see the score breakdown, notes and supporting evidence."
        />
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
                title="Couldn't load opportunities"
                onRetry={list.refetch}
              />
            </div>
          ) : list.items.length === 0 ? (
            <EmptyState
              title={
                hasActiveFilters ? "No opportunities match" : "No opportunities yet"
              }
              description={
                hasActiveFilters
                  ? "Try widening your filters."
                  : "Opportunities are generated when a research scan completes."
              }
              className="m-4"
            />
          ) : (
            <>
              <ul className="divide-y divide-neutral-100">
                {list.items.map((item) => (
                  <OppListItem key={item.id} item={item} />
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

export default function OpportunitiesPage() {
  return (
    <Suspense
      fallback={
        <div className="flex items-center justify-center py-24">
          <Spinner className="h-6 w-6 text-neutral-400" />
        </div>
      }
    >
      <OpportunitiesPageContent />
    </Suspense>
  );
}

function OppListItem({ item }: { item: Opportunity }) {
  return (
    <li className="px-4 py-3 sm:px-5">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <Badge tone={oppStatusTone(item.status)}>
              {OPPORTUNITY_STATUS_LABELS[item.status]}
            </Badge>
            {item.band && <Badge tone="neutral">{item.band}</Badge>}
          </div>
          <Link
            href={`/opportunities/${item.id}`}
            className="mt-1 block truncate text-sm font-semibold text-neutral-900 hover:text-indigo-600"
          >
            {item.title}
          </Link>
          <p className="mt-0.5 line-clamp-1 text-xs text-neutral-500">
            {item.problem_statement}
          </p>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1.5">
          <Badge tone={scoreTone(item.score_total)}>{item.score_total} pts</Badge>
          <span className="tnum text-xs text-neutral-500">
            {formatPercent(item.confidence)} · {formatNumber(item.evidence_count)}{" "}
            evidence
          </span>
        </div>
      </div>
    </li>
  );
}

function LabeledFilter({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <label className="block">
      <span className="mb-1 block text-xs font-medium text-neutral-500">
        {label}
      </span>
      {children}
    </label>
  );
}
