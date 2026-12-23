"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import type { ReactNode } from "react";
import { Suspense, useMemo, useState } from "react";
import { evidence } from "@/lib/api";
import { usePagedList } from "@/lib/hooks";
import {
  formatNumber,
  formatPercent,
  truncate,
} from "@/lib/format";
import {
  CLASSIFICATIONS,
  CLASSIFICATION_LABELS,
} from "@/lib/constants";
import type { EvidenceClassification, EvidenceItem } from "@/lib/types";
import { classificationTone } from "@/lib/tones";
import { PageHeader } from "@/components/ui/PageHeader";
import { Card, CardHeader } from "@/components/ui/Card";
import { Badge } from "@/components/ui/Badge";
import { EmptyState } from "@/components/ui/EmptyState";
import { ErrorState } from "@/components/ui/ErrorState";
import { Pagination } from "@/components/ui/Pagination";
import { Spinner } from "@/components/ui/Spinner";
import { controlClass } from "@/components/ui/Field";
import { ExternalIcon } from "@/components/ui/icons";

const PAGE_SIZE = 20;

function EvidencePageContent() {
  const searchParams = useSearchParams();
  const [filters, setFilters] = useState({
    scan_id: searchParams.get("scan_id") ?? "",
    classification: "",
    min_engagement: "",
    min_confidence: "",
    date_from: "",
    date_to: "",
  });

  const set = (key: string, value: string) =>
    setFilters((f) => ({ ...f, [key]: value }));

  const params = useMemo(
    () => ({
      scan_id: filters.scan_id ? Number(filters.scan_id) : undefined,
      classification: filters.classification || undefined,
      min_engagement: filters.min_engagement
        ? Number(filters.min_engagement)
        : undefined,
      min_confidence: filters.min_confidence
        ? Number(filters.min_confidence)
        : undefined,
      date_from: filters.date_from || undefined,
      date_to: filters.date_to || undefined,
    }),
    [
      filters.scan_id,
      filters.classification,
      filters.min_engagement,
      filters.min_confidence,
      filters.date_from,
      filters.date_to,
    ],
  );

  const list = usePagedList<EvidenceItem, typeof params>(
    (p) => evidence.list(p),
    params,
    PAGE_SIZE,
  );

  const hasActiveFilters = Object.values(filters).some((v) => v !== "");

  return (
    <>
      <PageHeader
        title="Evidence explorer"
        description="Raw GitHub issues & comments captured by your scans."
      />

      <Card className="mb-4">
        <CardHeader title="Filters" />
        <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-2 lg:grid-cols-3 sm:p-5">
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
          <LabeledFilter label="Classification">
            <select
              className={controlClass}
              value={filters.classification}
              onChange={(e) => set("classification", e.target.value)}
            >
              <option value="">Any</option>
              {CLASSIFICATIONS.map((c) => (
                <option key={c} value={c}>
                  {CLASSIFICATION_LABELS[c] ?? c}
                </option>
              ))}
            </select>
          </LabeledFilter>
          <LabeledFilter label="Min engagement">
            <input
              type="number"
              min={0}
              placeholder="Any"
              className={controlClass}
              value={filters.min_engagement}
              onChange={(e) => set("min_engagement", e.target.value)}
            />
          </LabeledFilter>
          <LabeledFilter label="Min confidence (0–1)">
            <input
              type="number"
              min={0}
              max={1}
              step={0.1}
              placeholder="Any"
              className={controlClass}
              value={filters.min_confidence}
              onChange={(e) => set("min_confidence", e.target.value)}
            />
          </LabeledFilter>
          <LabeledFilter label="From">
            <input
              type="date"
              className={controlClass}
              value={filters.date_from}
              onChange={(e) => set("date_from", e.target.value)}
            />
          </LabeledFilter>
          <LabeledFilter label="To">
            <input
              type="date"
              className={controlClass}
              value={filters.date_to}
              onChange={(e) => set("date_to", e.target.value)}
            />
          </LabeledFilter>
        </div>
      </Card>

      <Card>
        <CardHeader
          title={
            <>
              {formatNumber(list.total)} record{list.total === 1 ? "" : "s"}
            </>
          }
          description="Each record links to a detail view and its original GitHub source."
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
                title="Couldn't load evidence"
                onRetry={list.refetch}
              />
            </div>
          ) : list.items.length === 0 ? (
            <EmptyState
              title={
                hasActiveFilters
                  ? "No evidence matches these filters"
                  : "No evidence yet"
              }
              description={
                hasActiveFilters
                  ? "Try widening your filters."
                  : "Run a research scan to capture evidence from GitHub."
              }
              className="m-4"
            />
          ) : (
            <>
              <ul className="divide-y divide-neutral-100">
                {list.items.map((item) => (
                  <EvidenceListItem key={item.id} item={item} />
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

export default function EvidencePage() {
  return (
    <Suspense
      fallback={
        <div className="flex items-center justify-center py-24">
          <Spinner className="h-6 w-6 text-neutral-400" />
        </div>
      }
    >
      <EvidencePageContent />
    </Suspense>
  );
}

function EvidenceListItem({ item }: { item: EvidenceItem }) {
  return (
    <li className="px-4 py-3 sm:px-5">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-mono text-xs text-neutral-500">
              {item.repository}
              {item.issue_number > 0 ? ` · #${item.issue_number}` : ""}
            </span>
            <Badge tone="neutral">{item.source_type}</Badge>
            <Badge tone={classificationTone(item.classification)}>
              {CLASSIFICATION_LABELS[item.classification as EvidenceClassification] ??
                item.classification}
            </Badge>
          </div>
          <Link
            href={`/evidence/${item.id}`}
            className="mt-1 block truncate text-sm font-medium text-neutral-900 hover:text-indigo-600"
          >
            {item.title}
          </Link>
          <p className="mt-0.5 line-clamp-1 text-xs text-neutral-500">
            {truncate(item.extracted_problem || item.content, 140)}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-4">
          <Metric label="engagement" value={String(item.engagement)} />
          <Metric label="confidence" value={formatPercent(item.confidence)} />
          <a
            href={item.source_url}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded-md px-2 py-1.5 text-xs font-medium text-indigo-600 hover:bg-indigo-50"
          >
            <ExternalIcon className="h-3.5 w-3.5" />
            Source
          </a>
        </div>
      </div>
    </li>
  );
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div className="text-right">
      <div className="tnum text-sm font-semibold text-neutral-800">{value}</div>
      <div className="text-[10px] uppercase tracking-wide text-neutral-400">
        {label}
      </div>
    </div>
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
