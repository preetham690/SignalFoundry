"use client";

import Link from "next/link";
import { useDashboard } from "@/lib/useDashboard";
import { formatNumber, formatRelative } from "@/lib/format";
import { SCAN_STATUS_LABELS } from "@/lib/constants";
import { scanStatusTone, scoreTone } from "@/lib/tones";
import { Button } from "@/components/ui/Button";
import { Stat } from "@/components/ui/Stat";
import { Card, CardHeader } from "@/components/ui/Card";
import { Badge } from "@/components/ui/Badge";
import { EmptyState } from "@/components/ui/EmptyState";
import { ErrorState } from "@/components/ui/ErrorState";
import { PageHeader } from "@/components/ui/PageHeader";
import { Spinner } from "@/components/ui/Spinner";
import type { Scan, Opportunity } from "@/lib/types";

export default function OverviewPage() {
  const {
    scans,
    evidenceTotal,
    opportunities,
    scanStatusCounts,
    loading,
    error,
    refetch,
  } = useDashboard();

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center py-24">
        <Spinner className="h-6 w-6 text-neutral-400" />
        <p className="mt-3 text-sm text-neutral-500">Loading overview…</p>
      </div>
    );
  }

  if (error && !scans && !opportunities && evidenceTotal == null) {
    return (
      <>
        <PageHeader
          title="Overview"
          description="A live snapshot of your research workspace."
        />
        <ErrorState
          message={error.message}
          code={error.code}
          title="Couldn't load the overview"
          onRetry={refetch}
        />
      </>
    );
  }

  const totalScans = scans?.meta.total ?? 0;
  const totalOpps = opportunities?.meta.total ?? 0;
  const runningOrQueued =
    (scanStatusCounts.running ?? 0) + (scanStatusCounts.queued ?? 0);

  return (
    <>
      <PageHeader
        title="Overview"
        description="A live snapshot of your research workspace."
        action={
          <Link href="/research/new">
            <Button variant="primary">New scan</Button>
          </Link>
        }
      />

      {error && (
        <div className="mb-6">
          <ErrorState
            compact
            message={error.message}
            title="Some data is unavailable"
          />
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat
          label="Research scans"
          value={formatNumber(totalScans)}
          hint={
            runningOrQueued > 0
              ? `${runningOrQueued} currently active`
              : "none currently active"
          }
        />
        <Stat
          label="Evidence records"
          value={formatNumber(evidenceTotal)}
          hint="Issues & comments captured from GitHub"
        />
        <Stat
          label="Opportunities"
          value={formatNumber(totalOpps)}
          hint="Scored from collected signals"
        />
        <Stat
          label="Completed scans"
          value={formatNumber(scanStatusCounts.completed ?? 0)}
          hint={`${formatNumber(scanStatusCounts.failed ?? 0)} failed · ${formatNumber(
            scanStatusCounts.cancelled ?? 0,
          )} cancelled`}
        />
      </div>

      <div className="mt-6 grid grid-cols-1 gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader
            title="Recent scans"
            description="Your latest research scans and their status."
            action={
              <Link
                href="/research"
                className="text-xs font-medium text-indigo-600 hover:text-indigo-500"
              >
                View all
              </Link>
            }
          />
          <div>
            {scans && scans.items.length > 0 ? (
              <ul className="divide-y divide-neutral-100">
                {scans.items.map((scan) => (
                  <ScanRow key={scan.id} scan={scan} />
                ))}
              </ul>
            ) : (
              <EmptyState
                title="No scans yet"
                description="Create your first research scan to start collecting evidence."
                className="m-4"
                action={
                  <Link href="/research/new">
                    <Button variant="primary" size="sm">
                      Create a scan
                    </Button>
                  </Link>
                }
              />
            )}
          </div>
        </Card>

        <Card>
          <CardHeader
            title="Top opportunities"
            description="Highest-scoring opportunities."
            action={
              <Link
                href="/opportunities"
                className="text-xs font-medium text-indigo-600 hover:text-indigo-500"
              >
                View all
              </Link>
            }
          />
          <div>
            {opportunities && opportunities.items.length > 0 ? (
              <ul className="divide-y divide-neutral-100">
                {[...opportunities.items]
                  .sort((a, b) => b.score_total - a.score_total)
                  .map((opp) => (
                    <OppRow key={opp.id} opp={opp} />
                  ))}
              </ul>
            ) : (
              <EmptyState
                title="No opportunities yet"
                description="Run a scan and opportunities will appear here."
                className="m-4"
              />
            )}
          </div>
        </Card>
      </div>
    </>
  );
}

function ScanRow({ scan }: { scan: Scan }) {
  return (
    <li className="flex items-center justify-between gap-4 px-4 py-3 sm:px-5">
      <div className="min-w-0">
        <Link
          href={`/research/${scan.id}`}
          className="block truncate text-sm font-medium text-neutral-900 hover:text-indigo-600"
        >
          {scan.name}
        </Link>
        <div className="mt-0.5 text-xs text-neutral-500">
          {formatRelative(scan.created_at)} ·{" "}
          {formatNumber(scan.repositories_inspected)} repos ·{" "}
          {formatNumber(scan.opportunities_found)} opportunities
        </div>
      </div>
      <div className="flex shrink-0 items-center">
        <Badge tone={scanStatusTone(scan.status)}>
          {SCAN_STATUS_LABELS[scan.status]}
        </Badge>
      </div>
    </li>
  );
}

function OppRow({ opp }: { opp: Opportunity }) {
  return (
    <li className="px-4 py-3 sm:px-5">
      <Link
        href={`/opportunities/${opp.id}`}
        className="block text-sm font-medium text-neutral-900 hover:text-indigo-600"
      >
        {opp.title}
      </Link>
      <div className="mt-1 flex items-center gap-2">
        <Badge tone={scoreTone(opp.score_total)}>{opp.score_total} pts</Badge>
        <Badge tone="neutral">{opp.status}</Badge>
      </div>
    </li>
  );
}
