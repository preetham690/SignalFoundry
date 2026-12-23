"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { opportunities } from "@/lib/api";
import { useAsync } from "@/lib/hooks";
import {
  formatDateTime,
  formatNumber,
  formatPercent,
} from "@/lib/format";
import {
  OPPORTUNITY_STATUSES,
  OPPORTUNITY_STATUS_LABELS,
} from "@/lib/constants";
import type {
  OpportunityNote,
  OpportunityStatus,
} from "@/lib/types";
import { oppStatusTone, scoreTone } from "@/lib/tones";
import { PageHeader } from "@/components/ui/PageHeader";
import { Card, CardHeader } from "@/components/ui/Card";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { ScoreBar } from "@/components/ui/ScoreBar";
import { Spinner } from "@/components/ui/Spinner";
import { controlClass } from "@/components/ui/Field";
import { ExternalIcon } from "@/components/ui/icons";

export default function OpportunityDetailPage() {
  const params = useParams<{ id: string }>();
  const id = Number(params.id);
  const enabled = Number.isFinite(id) && id > 0;

  const detail = useAsync(
    () => opportunities.get(id),
    [id],
    { enabled },
  );
  const evidenceRes = useAsync(
    () => opportunities.listEvidence(id),
    [id],
    { enabled },
  );

  const opp = detail.data?.opportunity;
  const [statusOverride, setStatusOverride] = useState<OpportunityStatus | "">(
    "",
  );

  const [saving, setSaving] = useState(false);
  const [statusSaved, setStatusSaved] = useState(false);

  const [extraNotes, setExtraNotes] = useState<OpportunityNote[]>([]);
  const [noteBody, setNoteBody] = useState("");
  const [addingNote, setAddingNote] = useState(false);

  const notes = [...(detail.data?.notes ?? []), ...extraNotes];

  if (detail.loading) {
    return (
      <div className="flex flex-col items-center justify-center py-24">
        <Spinner className="h-6 w-6 text-neutral-400" />
        <p className="mt-3 text-sm text-neutral-500">Loading opportunity…</p>
      </div>
    );
  }

  if (detail.error || !opp) {
    return (
      <>
        <PageHeader
          title={`Opportunity ${id}`}
          description="Opportunity detail."
        />
        <Card>
          <div className="px-4 py-6 sm:px-5">
            <p className="text-sm text-neutral-600">
              {detail.error?.message ?? "Opportunity not found."}
            </p>
            <div className="mt-3">
              <Button variant="secondary" size="sm" onClick={detail.refetch}>
                Try again
              </Button>
            </div>
          </div>
        </Card>
      </>
    );
  }

  async function saveStatus() {
    if (!opp || !statusOverride || statusOverride === opp.status) return;
    setSaving(true);
    setStatusSaved(false);
    try {
      await opportunities.patch(id, { status: statusOverride });
      setStatusOverride("");
      setStatusSaved(true);
      detail.refetch();
    } finally {
      setSaving(false);
    }
  }

  async function addNote() {
    const body = noteBody.trim();
    if (!body) return;
    setAddingNote(true);
    try {
      const note = await opportunities.addNote(id, { body });
      setExtraNotes((prev) => [...prev, note]);
      setNoteBody("");
    } finally {
      setAddingNote(false);
    }
  }

  const evidenceItems = evidenceRes.data ?? [];

  return (
    <>
      <PageHeader
        title={opp.title}
        description="Opportunity detail, score breakdown and evidence."
        action={
          <div className="flex items-center gap-2">
            {opp.band && <Badge tone="neutral">{opp.band}</Badge>}
            <Badge tone={scoreTone(opp.score_total)} dot>
              {opp.score_total} / 100
            </Badge>
            <Badge tone={oppStatusTone(opp.status)}>
              {OPPORTUNITY_STATUS_LABELS[opp.status]}
            </Badge>
          </div>
        }
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">

          <Card>
            <CardHeader
              title="Score breakdown"
              description={`Total ${opp.score_total} / 100 · confidence ${formatPercent(opp.confidence)}`}
            />
            <div className="space-y-4 p-4 sm:p-5">
              {opp.scores.length > 0 ? (
                opp.scores.map((s) => (
                  <ScoreBar
                    key={s.dimension}
                    dimension={s.dimension}
                    score={s.score}
                    explanation={s.explanation}
                    isManual={s.is_manual}
                  />
                ))
              ) : (
                <p className="text-sm text-neutral-500">
                  No per-dimension scores recorded.
                </p>
              )}
            </div>
          </Card>

          <Card>
            <CardHeader title="The opportunity" />
            <div className="space-y-4 p-4 sm:p-5">
              <Block label="Problem" text={opp.problem_statement} />
              <Block label="Proposed product" text={opp.proposed_product} />
              <Block label="Differentiation" text={opp.differentiation} />
              <Block label="Identified gap" text={opp.identified_gap} />
              <Block label="Problem frequency" text={opp.problem_frequency} />
              <List label="Target users" items={opp.target_users} />
              <List label="Current workarounds" items={opp.current_workarounds} />
              <List label="Existing solutions" items={opp.existing_solutions} />
              <List label="Open source foundation" items={opp.open_source_foundation} />
              <List label="Risks" items={opp.risks} />
              <List label="Assumptions" items={opp.assumptions} />
            </div>
          </Card>

          <Card>
            <CardHeader title="Status & notes" />
            <div className="space-y-5 p-4 sm:p-5">
              <div>
                <label className="block">
                  <span className="text-xs font-semibold uppercase tracking-wide text-neutral-400">
                    Status
                  </span>
                </label>
                <div className="mt-1.5 flex items-center gap-2">
                  <select
                    className={controlClass + " max-w-[200px]"}
                    value={statusOverride || opp.status}
                    onChange={(e) => {
                      setStatusOverride(e.target.value as OpportunityStatus);
                      setStatusSaved(false);
                    }}
                  >
                    {OPPORTUNITY_STATUSES.map((s) => (
                      <option key={s} value={s}>
                        {OPPORTUNITY_STATUS_LABELS[s]}
                      </option>
                    ))}
                  </select>
                  <Button
                    size="sm"
                    variant="primary"
                    loading={saving}
                    disabled={!statusOverride || statusOverride === opp.status}
                    onClick={saveStatus}
                  >
                    Save status
                  </Button>
                  {statusSaved && (
                    <span className="text-xs font-medium text-emerald-600">
                      Saved
                    </span>
                  )}
                </div>
              </div>

              <div>
                <span className="text-xs font-semibold uppercase tracking-wide text-neutral-400">
                  Notes
                </span>
                <div className="mt-2 space-y-2">
                  {notes.length === 0 && (
                    <p className="text-sm text-neutral-400">No notes yet.</p>
                  )}
                  {notes.map((n) => (
                    <div
                      key={n.id}
                      className="rounded-lg border border-neutral-200 bg-neutral-50 p-3"
                    >
                      <p className="whitespace-pre-wrap text-sm text-neutral-700">
                        {n.body}
                      </p>
                      <p className="mt-1 text-xs text-neutral-400">
                        {formatDateTime(n.created_at)}
                      </p>
                    </div>
                  ))}
                </div>
                <div className="mt-3">
                  <textarea
                    className={controlClass}
                    rows={3}
                    placeholder="Add a note…"
                    value={noteBody}
                    onChange={(e) => setNoteBody(e.target.value)}
                  />
                  <div className="mt-2">
                    <Button
                      size="sm"
                      variant="secondary"
                      loading={addingNote}
                      disabled={!noteBody.trim()}
                      onClick={addNote}
                    >
                      Add note
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          </Card>
        </div>


        {/* Supporting evidence */}
        <div className="space-y-6">
          {/* Evidence Independence Metrics */}
          {opp.evidence_independence && (
            <Card>
              <CardHeader
                title="Evidence independence"
                description="Provenance of supporting evidence (not market validation)."
              />
              <div className="space-y-3 p-4 sm:p-5">
                <div className="grid grid-cols-2 gap-3">
                  <div className="rounded-lg border border-neutral-200 bg-neutral-50 p-3">
                    <div className="tnum text-lg font-semibold text-neutral-900">
                      {formatNumber(opp.evidence_independence.supporting_issue_count)}
                    </div>
                    <div className="text-[11px] uppercase tracking-wide text-neutral-400">
                      Supporting issues
                    </div>
                  </div>
                  <div className="rounded-lg border border-neutral-200 bg-neutral-50 p-3">
                    <div className="tnum text-lg font-semibold text-neutral-900">
                      {formatNumber(opp.evidence_independence.supporting_repository_count)}
                    </div>
                    <div className="text-[11px] uppercase tracking-wide text-neutral-400">
                      Distinct repositories
                    </div>
                  </div>
                  <div className="rounded-lg border border-neutral-200 bg-neutral-50 p-3">
                    <div className="tnum text-lg font-semibold text-neutral-900">
                      {formatNumber(opp.evidence_independence.supporting_author_count)}
                    </div>
                    <div className="text-[11px] uppercase tracking-wide text-neutral-400">
                      Distinct authors
                    </div>
                  </div>
                  <div className="rounded-lg border border-neutral-200 bg-neutral-50 p-3">
                    <div className="tnum text-lg font-semibold text-neutral-900">
                      {formatNumber(opp.evidence_independence.independent_repository_count)}
                    </div>
                    <div className="text-[11px] uppercase tracking-wide text-neutral-400">
                      Independent repos
                    </div>
                  </div>
                </div>
                <Badge tone="neutral">{opp.evidence_independence.signal_label}</Badge>
                {(opp.evidence_independence.oldest_evidence_at || opp.evidence_independence.latest_evidence_at) && (
                  <p className="text-xs text-neutral-500">
                    Evidence date range:{" "}
                    {opp.evidence_independence.oldest_evidence_at || "unknown"} —{" "}
                    {opp.evidence_independence.latest_evidence_at || "unknown"}
                  </p>
                )}
              </div>
            </Card>
          )}

          <Card>
            <CardHeader
              title={`Supporting evidence (${formatNumber(evidenceItems.length)})`}
              description="GitHub records behind this opportunity."
            />
            <div>
              {evidenceRes.loading ? (
                <div className="flex items-center gap-2 px-4 py-4 text-sm text-neutral-500 sm:px-5">
                  <Spinner className="h-4 w-4" /> Loading…
                </div>
              ) : evidenceRes.error ? (
                <div className="px-4 py-4 sm:px-5">
                  <p className="text-sm text-red-600">
                    {evidenceRes.error.message}
                  </p>
                </div>
              ) : evidenceItems.length === 0 ? (
                <p className="px-4 py-4 text-sm text-neutral-500 sm:px-5">
                  No linked evidence records.
                </p>
              ) : (
                <ul className="divide-y divide-neutral-100">
                  {evidenceItems.map((e) => (
                    <li key={e.id} className="px-4 py-3 sm:px-5">
                      <Link
                        href={`/evidence/${e.id}`}
                        className="block truncate text-sm font-medium text-neutral-900 hover:text-indigo-600"
                      >
                        {e.title}
                      </Link>
                      <div className="mt-1 flex items-center justify-between gap-2">
                        <span className="font-mono text-xs text-neutral-400">
                          {e.repository}
                        </span>
                        <a
                          href={e.source_url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-indigo-600 hover:underline"
                        >
                          <ExternalIcon className="h-3.5 w-3.5" />
                          Source
                        </a>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </Card>

          <div className="px-1 text-xs text-neutral-400">
            <p>
              Updated {formatDateTime(opp.updated_at)} ·{" "}
              {formatNumber(opp.evidence_count)} evidence records
            </p>
            <Link
              href="/opportunities"
              className="mt-1 block text-neutral-500 hover:text-neutral-700"
            >
              ← Back to opportunities
            </Link>
          </div>
        </div>
      </div>
    </>
  );
}

function Block({ label, text }: { label: string; text: string }) {
  if (!text) return null;
  return (
    <div>
      <h4 className="text-xs font-semibold uppercase tracking-wide text-neutral-400">
        {label}
      </h4>
      <p className="mt-1 text-sm leading-relaxed text-neutral-700">{text}</p>
    </div>
  );
}

function List({ label, items }: { label: string; items: string[] }) {
  if (!items || items.length === 0) return null;
  return (
    <div>
      <h4 className="text-xs font-semibold uppercase tracking-wide text-neutral-400">
        {label}
      </h4>
      <ul className="mt-1 space-y-1">
        {items.map((it, i) => (
          <li key={i} className="flex gap-2 text-sm text-neutral-700">
            <span className="text-neutral-300">•</span>
            <span>{it}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
