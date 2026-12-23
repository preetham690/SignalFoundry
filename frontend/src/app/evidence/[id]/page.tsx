"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import type { ReactNode } from "react";
import { evidence } from "@/lib/api";
import { useAsync } from "@/lib/hooks";
import {
  formatDateTime,
  formatNumber,
  formatPercent,
} from "@/lib/format";
import type { EvidenceClassification } from "@/lib/types";
import { CLASSIFICATION_LABELS } from "@/lib/constants";
import { classificationTone } from "@/lib/tones";
import { PageHeader } from "@/components/ui/PageHeader";
import { Card, CardHeader } from "@/components/ui/Card";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Spinner } from "@/components/ui/Spinner";
import { ExternalIcon } from "@/components/ui/icons";

export default function EvidenceDetailPage() {
  const params = useParams<{ id: string }>();
  const id = Number(params.id);
  const { data, loading, error, refetch } = useAsync(
    () => evidence.get(id),
    [id],
  );

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center py-24">
        <Spinner className="h-6 w-6 text-neutral-400" />
        <p className="mt-3 text-sm text-neutral-500">Loading evidence…</p>
      </div>
    );
  }

  if (error || !data) {
    return (
      <>
        <PageHeader
          title={`Evidence ${id}`}
          description="Evidence record detail."
        />
        <Card>
          <div className="px-4 py-6 sm:px-5">
            <p className="text-sm text-neutral-600">
              {error?.message ?? "Record not found."}
            </p>
            <div className="mt-3">
              <Button variant="secondary" size="sm" onClick={refetch}>
                Try again
              </Button>
            </div>
          </div>
        </Card>
      </>
    );
  }

  const e = data;

  return (
    <>
      <PageHeader
        title={e.title}
        description="Evidence record captured from GitHub."
        action={
          <div className="flex items-center gap-2">
            <Badge tone="neutral">{e.source_type}</Badge>
            <Badge tone={classificationTone(e.classification)}>
              {CLASSIFICATION_LABELS[
                e.classification as EvidenceClassification
              ] ??
                e.classification}
            </Badge>
          </div>
        }
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardHeader title="Problem" />
            <p className="whitespace-pre-wrap p-4 text-sm leading-relaxed text-neutral-700 sm:p-5">
              {e.extracted_problem || "No extracted problem recorded."}
            </p>
          </Card>

          <Card>
            <CardHeader title="Source content" />
            <div className="p-4 sm:p-5">
              <p className="whitespace-pre-wrap break-words rounded-lg bg-neutral-50 p-4 font-mono text-xs leading-relaxed text-neutral-600">
                {e.content}
              </p>
            </div>
          </Card>
        </div>

        <div className="space-y-6">
          <Card>
            <CardHeader title="Details" />
            <dl className="divide-y divide-neutral-100">
              <Row label="Repository" value={e.repository} mono />
              <Row
                label="Issue"
                value={e.issue_number > 0 ? `#${e.issue_number}` : "—"}
              />
              <Row label="Author" value={e.author || "—"} />
              <Row label="Source" value="" action={<SourceLink url={e.source_url} />} />
              <Row
                label="Engagement"
                value={formatNumber(e.engagement)}
              />
              <Row label="Confidence" value={formatPercent(e.confidence)} />
              <Row label="Scan" value={`#${e.scan_id}`} />
              <Row label="Captured" value={formatDateTime(e.created_at)} />
            </dl>
          </Card>

          <div>
            <a
              href={e.source_url}
              target="_blank"
              rel="noopener noreferrer"
              className="flex w-full items-center justify-center gap-2 rounded-md border border-neutral-300 bg-white px-3.5 py-2 text-sm font-medium text-neutral-700 shadow-sm transition-colors hover:bg-neutral-50"
            >
              <ExternalIcon className="h-4 w-4" />
              Open original on GitHub
            </a>
            <Link
              href="/evidence"
              className="mt-2 block text-center text-xs text-neutral-500 hover:text-neutral-700"
            >
              Back to evidence
            </Link>
          </div>
        </div>
      </div>
    </>
  );
}

function Row({
  label,
  value,
  mono,
  action,
}: {
  label: string;
  value: string;
  mono?: boolean;
  action?: ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-4 px-4 py-2.5 sm:px-5">
      <dt className="text-xs font-medium uppercase tracking-wide text-neutral-400">
        {label}
      </dt>
      <dd
        className={
          "text-sm text-neutral-800 " + (mono ? "font-mono text-xs" : "")
        }
      >
        {action ?? (value || "—")}
      </dd>
    </div>
  );
}

function SourceLink({ url }: { url: string }) {
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      className="text-xs font-medium text-indigo-600 hover:underline"
    >
      View source
    </a>
  );
}
