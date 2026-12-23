"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { DependencyList } from "react";
import { ApiError, research, toApiError } from "@/lib/api";
import type { Paged, Scan, ScanProgress, ScanStatus } from "@/lib/types";
import { isTerminalScan } from "@/lib/constants";

// ---------------------------------------------------------------------------
// useAsync — run an async function, expose loading / error / data / refetch.
// `deps` should be a stable array of primitives or memoized values.
// ---------------------------------------------------------------------------

export interface AsyncState<T> {
  data: T | null;
  loading: boolean;
  error: ApiError | null;
}

export function useAsync<T>(
  fn: () => Promise<T>,
  deps: DependencyList,
  opts: { enabled?: boolean } = {},
): AsyncState<T> & { refetch: () => void } {
  const [state, setState] = useState<AsyncState<T>>({
    data: null,
    loading: false,
    error: null,
  });
  const [tick, setTick] = useState(0);
  // Key of the fetch that last settled (succeeded or failed). While a fetch
  // is in flight the current key differs, so "loading" is derived at render
  // time instead of being reset synchronously inside the effect.
  const [settledKey, setSettledKey] = useState("");
  const fnRef = useRef(fn);
  const enabled = opts.enabled !== false;

  // `deps` should be a stable array of primitives or memoized values.
  let depsJSON: string;
  try {
    depsJSON = JSON.stringify(deps);
  } catch {
    depsJSON = "";
  }
  const fetchKey = enabled ? `${tick}|${depsJSON}` : "";
  const loading = enabled ? fetchKey !== settledKey : false;

  // Keep the latest fetch function available to the fetch effect without
  // making it a dependency (a fresh closure would otherwise refire every
  // render). Refs must not be written during render, so sync in an effect.
  useEffect(() => {
    fnRef.current = fn;
  });

  useEffect(() => {
    if (!enabled) {
      return;
    }
    let cancelled = false;
    const key = fetchKey;
    fnRef
      .current()
      .then((data) => {
        if (cancelled) return;
        setState({ data, loading: false, error: null });
        setSettledKey(key);
      })
      .catch((err) => {
        if (cancelled) return;
        setState({ data: null, loading: false, error: toApiError(err) });
        setSettledKey(key);
      });
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, tick, ...deps]);

  const refetch = useCallback(() => setTick((t) => t + 1), []);

  return { ...state, loading, refetch };
}

// ---------------------------------------------------------------------------
// usePagedList — pagination-aware wrapper for list endpoints. Auto-resets to
// page 1 whenever the filter `params` change.
// ---------------------------------------------------------------------------

export interface PagedListState<T> {
  items: T[];
  total: number;
  page: number;
  limit: number;
  meta: Paged<T>["meta"] | null;
  loading: boolean;
  error: ApiError | null;
  refetch: () => void;
  setPage: (page: number) => void;
  canPrev: boolean;
  canNext: boolean;
}

export function usePagedList<
  T,
  P extends Record<string, unknown> & { page?: number; limit?: number },
>(
  fetcher: (p: P) => Promise<Paged<T>>,
  params: P,
  limit: number,
): PagedListState<T> {
  const [page, setPage] = useState(1);
  const paramsKey = JSON.stringify(params);

  // Reset to the first page whenever the filters change.
  const firstRender = useRef(true);
  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false;
      return;
    }
    setPage(1);
  }, [paramsKey]);

  const result = useAsync(
    () => fetcher({ ...params, page, limit }),
    [paramsKey, page, limit],
  );

  const items = result.data?.items ?? [];
  const total = result.data?.meta?.total ?? 0;
  return {
    items,
    total,
    page,
    limit,
    meta: result.data?.meta ?? null,
    loading: result.loading,
    error: result.error,
    refetch: result.refetch,
    setPage,
    canPrev: page > 1,
    canNext: page * limit < total,
  };
}

// ---------------------------------------------------------------------------
// useScan — full scan lifecycle for a research detail view.
// Loads the scan record, then polls the lightweight progress endpoint while the
// scan is active (queued / running) and stops once it reaches a terminal
// state. On reaching a terminal state it re-loads the full record for final
// counters. Exposes `start` and `cancel` actions that talk to the backend.
// ---------------------------------------------------------------------------

export interface UseScanOptions {
  enabled?: boolean;
  pollMs?: number;
}

export interface UseScanResult {
  scan: Scan | null;
  progress: ScanProgress | null;
  status: ScanStatus | "";
  active: boolean;
  loading: boolean;
  error: ApiError | null;
  refresh: () => void;
  start: () => Promise<void>;
  cancel: () => Promise<void>;
}

export function useScan(id: number, opts: UseScanOptions = {}): UseScanResult {
  const enabled = opts.enabled !== false;
  const pollMs = opts.pollMs ?? 3000;

  const [scan, setScan] = useState<Scan | null>(null);
  const [progress, setProgress] = useState<ScanProgress | null>(null);
  const [status, setStatus] = useState<ScanStatus | "">("");
  const [error, setError] = useState<ApiError | null>(null);
  // Key of the scan record for which the full load last settled. While a load
  // is in flight the current key differs, so "loading" is derived at render
  // time instead of being reset synchronously inside an effect.
  const [settledKey, setSettledKey] = useState("");
  const loadKey = enabled ? String(id) : "";
  const loading = enabled && loadKey !== settledKey;

  const active = status === "queued" || status === "running";

  const loadFull = useCallback(async () => {
    if (!enabled) return;
    try {
      const s = await research.get(id);
      setScan(s);
      setProgress(s.progress);
      setStatus(s.status);
      setError(null);
    } catch (err) {
      setError(toApiError(err));
    } finally {
      setSettledKey(String(id));
    }
  }, [id, enabled]);

  // Initial load. The record fetch is an external system; state is updated in
  // the callbacks once it resolves, never synchronously in the effect body.
  useEffect(() => {
    if (!enabled) {
      return;
    }
    let cancelled = false;
    research
      .get(id)
      .then((s) => {
        if (cancelled) return;
        setScan(s);
        setProgress(s.progress);
        setStatus(s.status);
        setError(null);
        setSettledKey(String(id));
      })
      .catch((err) => {
        if (cancelled) return;
        setError(toApiError(err));
        setSettledKey(String(id));
      });
    return () => {
      cancelled = true;
    };
  }, [id, enabled]);

  // Poll the progress endpoint while the scan is active.
  useEffect(() => {
    if (!enabled || !active) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;

    const tick = async () => {
      try {
        const p = await research.progress(id);
        if (cancelled) return;
        setProgress(p.progress);
        setStatus(p.status);
        if (!isTerminalScan(p.status)) {
          timer = setTimeout(tick, pollMs);
        } else {
          await loadFull();
        }
      } catch (err) {
        if (!cancelled) setError(toApiError(err));
      }
    };

    tick();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [id, enabled, active, pollMs, loadFull]);

  const start = useCallback(async () => {
    try {
      const r = await research.start(id);
      setScan(r.scan);
      setProgress(r.scan.progress);
      setStatus(r.scan.status);
      setError(null);
    } catch (err) {
      setError(toApiError(err));
    }
  }, [id]);

  const cancel = useCallback(async () => {
    try {
      await research.cancel(id);
      await loadFull();
    } catch (err) {
      setError(toApiError(err));
    }
  }, [id, loadFull]);

  return {
    scan,
    progress,
    status,
    active,
    loading: enabled ? loading : false,
    error,
    refresh: loadFull,
    start,
    cancel,
  };
}
