// Centralized API client for the SignalFoundry backend.
//
// Every network request in the app flows through `request<T>` so that envelope
// unwrapping, structured errors and timeouts are handled in exactly one place.
// Pages/components must use the endpoint functions below (never raw fetch) so
// no API call is duplicated.

import type {
  AddNoteRequest,
  CancelScanResponse,
  CreateScanRequest,
  CreateScanResponse,
  EvidenceIndependence,
  EvidenceItem,
  LLMTestRequest,
  LLMTestResult,
  ListEvidenceParams,
  ListOpportunitiesParams,
  ListScansParams,
  ManualScoreAdjustment,
  Meta,
  Opportunity,
  OpportunityDetail,
  OpportunityNote,
  OpportunityStatus,
  Paged,
  PatchOpportunityRequest,
  Scan,
  ScanProgressResponse,
  SettingsSummary,
  StartScanResponse,
} from "@/lib/types";

export const API_BASE: string =
  process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080/api/v1";

/** Default request timeout in milliseconds. */
export const DEFAULT_TIMEOUT_MS = 15_000;

/** Structured error thrown for any failed API call. */
export class ApiError extends Error {
  readonly code: string;
  readonly status: number;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

interface RequestOptions {
  method?: "GET" | "POST" | "PATCH" | "PUT" | "DELETE";
  body?: unknown;
  timeoutMs?: number;
}

/**
 * Perform a request against the backend and unwrap the `{ data, meta, error }`
 * envelope. Throws {@link ApiError} on HTTP errors, timeouts or network
 * failures.
 */
export async function request<T>(
  path: string,
  opts: RequestOptions = {},
): Promise<T> {
  const controller = new AbortController();
  const timeoutMs = opts.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  const timer = setTimeout(() => controller.abort(), timeoutMs);

  try {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (opts.body !== undefined) headers["Content-Type"] = "application/json";

    const res = await fetch(`${API_BASE}${path}`, {
      method: opts.method ?? "GET",
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
      signal: controller.signal,
      cache: "no-store",
    });

    let envelope: {
      data?: T;
      meta?: Meta;
      error?: { code: string; message: string };
    };
    try {
      envelope = await res.json();
    } catch {
      envelope = {};
    }

    if (!res.ok) {
      throw new ApiError(
        res.status,
        envelope.error?.code ?? "UNKNOWN",
        envelope.error?.message ?? `Request failed (HTTP ${res.status})`,
      );
    }

    return envelope.data as T;
  } catch (err) {
    if (err instanceof ApiError) throw err;
    if (err instanceof DOMException && err.name === "AbortError") {
      throw new ApiError(
        0,
        "TIMEOUT",
        "The request timed out. Is the backend running?",
      );
    }
    // `fetch` network failure (backend unreachable, CORS, etc.)
    throw new ApiError(
      0,
      "NETWORK_ERROR",
      "Unable to reach the SignalFoundry backend.",
    );
  } finally {
    clearTimeout(timer);
  }
}

/** Serialize a params object into a query string, omitting empty values. */
export function toQuery<T extends Record<string, unknown>>(
  params: T,
): string {
  const usp = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null) continue;
    if (typeof value === "number" && Number.isNaN(value)) continue;
    if (typeof value === "string" && value === "") continue;
    usp.set(key, String(value));
  }
  const qs = usp.toString();
  return qs ? `?${qs}` : "";
}

/** Normalize any thrown value into an {@link ApiError}. */
export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err;
  return new ApiError(
    0,
    "UNKNOWN",
    err instanceof Error ? err.message : String(err),
  );
}

// ---------------------------------------------------------------------------
// Research
// ---------------------------------------------------------------------------

export const research = {
  list(params: ListScansParams = {}): Promise<Paged<Scan>> {
    const { status, page, limit } = params;
    const qs = toQuery({
      status: status || undefined,
      page: page,
      limit: limit,
    });
    return request<Paged<Scan>>(`/research${qs}`).then((d) => ({
      ...d,
      items: d.items ?? [],
    }));
  },

  get(id: number): Promise<Scan> {
    return request<Scan>(`/research/${id}`);
  },

  create(body: CreateScanRequest): Promise<CreateScanResponse> {
    return request<CreateScanResponse>("/research", {
      method: "POST",
      body,
    });
  },

  start(id: number): Promise<StartScanResponse> {
    return request<StartScanResponse>(`/research/${id}/start`, {
      method: "POST",
    });
  },

  cancel(id: number): Promise<CancelScanResponse> {
    return request<CancelScanResponse>(`/research/${id}/cancel`, {
      method: "POST",
    });
  },

  progress(id: number): Promise<ScanProgressResponse> {
    return request<ScanProgressResponse>(`/research/${id}/progress`);
  },
};

// ---------------------------------------------------------------------------
// Evidence
// ---------------------------------------------------------------------------

export const evidence = {
  list(params: ListEvidenceParams = {}): Promise<Paged<EvidenceItem>> {
    const {
      scan_id,
      repository,
      classification,
      date_from,
      date_to,
      min_engagement,
      min_confidence,
      page,
      limit,
    } = params;
    // Numeric filters: only send a meaningful (> 0) value; 0 means "no filter".
    const qs = toQuery({
      scan_id: scan_id && scan_id > 0 ? scan_id : undefined,
      repository: repository || undefined,
      classification: classification || undefined,
      date_from: date_from || undefined,
      date_to: date_to || undefined,
      min_engagement:
        min_engagement && min_engagement > 0 ? min_engagement : undefined,
      min_confidence:
        typeof min_confidence === "number" && min_confidence > 0
          ? min_confidence
          : undefined,
      page: page,
      limit: limit,
    });
    return request<Paged<EvidenceItem>>(`/evidence${qs}`).then((d) => ({
      ...d,
      items: d.items ?? [],
    }));
  },

  get(id: number): Promise<EvidenceItem> {
    return request<EvidenceItem>(`/evidence/${id}`);
  },
};

// ---------------------------------------------------------------------------
// Opportunities
// ---------------------------------------------------------------------------

export const opportunities = {
  list(params: ListOpportunitiesParams = {}): Promise<Paged<Opportunity>> {
    const { status, min_score, scan_id, target_user, page, limit } = params;
    const qs = toQuery({
      status: status || undefined,
      min_score: min_score && min_score > 0 ? min_score : undefined,
      scan_id: scan_id && scan_id > 0 ? scan_id : undefined,
      target_user: target_user || undefined,
      page: page,
      limit: limit,
    });
    return request<Paged<Opportunity>>(`/opportunities${qs}`).then(
      (d) => ({
        ...d,
        items: d.items ?? [],
      }),
    );
  },

  get(id: number): Promise<OpportunityDetail> {
    return request<OpportunityDetail>(`/opportunities/${id}`);
  },

  patch(
    id: number,
    body: PatchOpportunityRequest,
  ): Promise<Opportunity> {
    return request<Opportunity>(`/opportunities/${id}`, {
      method: "PATCH",
      body,
    });
  },

  addNote(id: number, body: AddNoteRequest): Promise<OpportunityNote> {
    return request<OpportunityNote>(`/opportunities/${id}/notes`, {
      method: "POST",
      body,
    });
  },

  listEvidence(id: number): Promise<EvidenceItem[]> {
    return request<EvidenceItem[]>(`/opportunities/${id}/evidence`).then(
      (d) => d ?? [],
    );
  },
};

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

export const settings = {
  get(): Promise<SettingsSummary> {
    return request<SettingsSummary>("/settings");
  },

  testLLM(
    body: LLMTestRequest = {},
    timeoutMs: number = 30_000,
  ): Promise<LLMTestResult> {
    return request<LLMTestResult>("/settings/llm/test", {
      method: "POST",
      body,
      timeoutMs,
    });
  },
};

// ---------------------------------------------------------------------------
// Health
// ---------------------------------------------------------------------------

export const health = {
  check(): Promise<Record<string, unknown>> {
    return request<Record<string, unknown>>("/health");
  },
};

export type {
  CancelScanResponse,
  CreateScanRequest,
  CreateScanResponse,
  EvidenceIndependence,
  EvidenceItem,
  LLMTestRequest,
  LLMTestResult,
  ManualScoreAdjustment,
  Opportunity,
  OpportunityDetail,
  OpportunityNote,
  OpportunityStatus,
  Paged,
  PatchOpportunityRequest,
  Scan,
  ScanProgressResponse,
  SettingsSummary,
  StartScanResponse,
};
