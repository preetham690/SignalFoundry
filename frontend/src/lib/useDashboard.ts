"use client";

import { useEffect, useState } from "react";
import {
  evidence,
  opportunities,
  research,
  toApiError,
  type ApiError,
} from "@/lib/api";
import type {
  Opportunity,
  Paged,
  Scan,
  ScanStatus,
} from "@/lib/types";

export interface DashboardData {
  scans: Paged<Scan> | null;
  evidenceTotal: number | null;
  opportunities: Paged<Opportunity> | null;
  scanStatusCounts: Partial<Record<ScanStatus, number>>;
  loading: boolean;
  error: ApiError | null;
  refetch: () => void;
}

/**
 * Aggregates the figures shown on the Overview dashboard from the real list
 * endpoints. Totals are read from each response's `meta.total` (fetched with a
 * small `limit`) so the dashboard is cheap to load without large payloads.
 */
export function useDashboard(): DashboardData {
  const [scans, setScans] = useState<Paged<Scan> | null>(null);
  const [oppList, setOppList] = useState<Paged<Opportunity> | null>(null);
  const [evidenceTotal, setEvidenceTotal] = useState<number | null>(null);
  const [scanStatusCounts, setScanStatusCounts] = useState<
    Partial<Record<ScanStatus, number>>
  >({});
  const [errorForTick, setErrorForTick] = useState<{
    tick: number;
    error: ApiError;
  } | null>(null);
  // The tick whose request last settled. While a request is in flight the
  // current tick is ahead of it, which is exactly "loading" — derived at
  // render time instead of being reset synchronously inside the effect.
  const [settledTick, setSettledTick] = useState(-1);
  const [tick, setTick] = useState(0);

  const loading = tick > settledTick;
  // Errors belong to the tick that produced them; a newer in-flight request
  // immediately hides the previous one (same visible behaviour as clearing
  // the error on refetch start).
  const error = errorForTick?.tick === tick ? errorForTick.error : null;

  useEffect(() => {
    let cancelled = false;

    const statusCounts: Partial<Record<ScanStatus, number>> = {};

    Promise.allSettled([
      research.list({ page: 1, limit: 6 }),
      evidence.list({ page: 1, limit: 1 }),
      opportunities.list({ page: 1, limit: 5 }),
      research.list({ status: "running", limit: 1 }),
      research.list({ status: "queued", limit: 1 }),
      research.list({ status: "failed", limit: 1 }),
      research.list({ status: "completed", limit: 1 }),
      research.list({ status: "cancelled", limit: 1 }),
    ]).then((results) => {
      if (cancelled) return;
      const [
        scansRes,
        evidenceRes,
        oppRes,
        running,
        queued,
        failed,
        completed,
        cancelledScan,
      ] = results;

      // Surface the first hard error (e.g. network down) but still render
      // whatever data resolved.
      const firstError = results.find(
        (r) => r.status === "rejected",
      ) as PromiseSettledResult<unknown> | undefined;

      setScans(scansRes.status === "fulfilled" ? scansRes.value : null);
      setEvidenceTotal(
        evidenceRes.status === "fulfilled" ? evidenceRes.value.meta.total : null,
      );
      setOppList(oppRes.status === "fulfilled" ? oppRes.value : null);

      statusCounts.running = running.status === "fulfilled" ? running.value.meta.total : 0;
      statusCounts.queued = queued.status === "fulfilled" ? queued.value.meta.total : 0;
      statusCounts.failed = failed.status === "fulfilled" ? failed.value.meta.total : 0;
      statusCounts.completed =
        completed.status === "fulfilled" ? completed.value.meta.total : 0;
      statusCounts.cancelled =
        cancelledScan.status === "fulfilled" ? cancelledScan.value.meta.total : 0;
      setScanStatusCounts(statusCounts);

      setErrorForTick(
        firstError && firstError.status === "rejected"
          ? { tick, error: toApiError(firstError.reason) }
          : null,
      );
      setSettledTick(tick);
    });

    return () => {
      cancelled = true;
    };
  }, [tick]);

  const refetch = () => setTick((t) => t + 1);

  return {
    scans,
    evidenceTotal,
    opportunities: oppList,
    scanStatusCounts,
    loading,
    error,
    refetch,
  };
}
