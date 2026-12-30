import { ChevronDown, ChevronRight, X } from 'lucide-react';
import type { SyncJob, SyncRun } from '../api/client';
import { formatBytes } from '../utils/format';

export type SyncActionType =
  | 'upload'
  | 'download'
  | 'delete_local'
  | 'delete_remote'
  | 'conflict_keep_both'
  | 'error';

export interface SyncActionDetail {
  action: SyncActionType;
  path: string;
  size?: number;
  error?: string;
}

interface SyncHistoryModalProps {
  job: SyncJob;
  runs: SyncRun[];
  loading: boolean;
  expandedRunId: string | null;
  onToggleExpand: (runId: string | null) => void;
  onClose: () => void;
  fmtDate: (ts: number | null | undefined) => string;
  fmtDuration: (start: number, end: number | null) => string;
  parseDetails: (raw?: string) => SyncActionDetail[];
  actionBadge: (action: SyncActionType) => { label: string; cls: string };
}

export function SyncHistoryModal({
  job,
  runs,
  loading,
  expandedRunId,
  onToggleExpand,
  onClose,
  fmtDate,
  fmtDuration,
  parseDetails,
  actionBadge,
}: SyncHistoryModalProps) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-3 backdrop-blur-sm sm:p-4">
      <div className="cloud-panel flex max-h-[85vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-700/80 shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-800/80 px-5 py-4">
          <h2 className="truncate text-sm font-semibold text-white">Historique — {job.name}</h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto p-4 text-xs">
          {loading ? (
            <div className="py-8 text-center text-slate-400">Chargement…</div>
          ) : runs.length === 0 ? (
            <div className="py-8 text-center text-slate-400">Aucune exécution enregistrée.</div>
          ) : (
            <div className="space-y-2.5">
              {runs.map((r) => {
                const details = parseDetails(r.detailsJson);
                const isExpanded = expandedRunId === r.id;
                const dur = fmtDuration(r.startedAt, r.finishedAt);
                return (
                  <div
                    key={r.id}
                    className="rounded-xl border border-slate-800/80 bg-slate-950/50 p-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={`font-semibold ${
                            r.status === 'ok'
                              ? 'text-emerald-300'
                              : r.status === 'partial' || r.status === 'guard_blocked'
                                ? 'text-amber-300'
                                : r.status === 'running'
                                  ? 'text-sky-300'
                                  : 'text-rose-300'
                          }`}
                        >
                          {r.status === 'ok'
                            ? 'Succès'
                            : r.status === 'partial'
                              ? 'Partiel'
                              : r.status === 'guard_blocked'
                                ? 'Garde-fou'
                                : r.status === 'running'
                                  ? 'En cours'
                                  : 'Échec'}
                        </span>
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                          {r.trigger === 'auto'
                            ? 'Auto'
                            : r.trigger === 'schedule'
                              ? 'Planifiée'
                              : 'Manuelle'}
                        </span>
                        {dur && <span className="font-mono text-[10px] text-slate-500">{dur}</span>}
                      </div>
                      <span className="text-[11px] text-slate-400">{fmtDate(r.startedAt)}</span>
                    </div>

                    <div className="mt-1.5 flex flex-wrap gap-3 text-[11px] text-slate-400">
                      <span>↑ {r.uploaded}</span>
                      <span>↓ {r.downloaded}</span>
                      <span>🗑 {r.deleted}</span>
                      {r.conflicts > 0 && <span className="text-amber-300">⚠ {r.conflicts}</span>}
                      {(r.failed || 0) > 0 && <span className="text-rose-300">✕ {r.failed}</span>}
                      <span>{formatBytes(r.bytesTransferred)}</span>
                    </div>

                    {r.errorMsg && (
                      <div className="mt-1.5 text-[11px] text-rose-300">{r.errorMsg}</div>
                    )}

                    {details.length > 0 && (
                      <div className="mt-2">
                        <button
                          type="button"
                          onClick={() => onToggleExpand(isExpanded ? null : r.id)}
                          className="inline-flex items-center gap-1 text-[11px] font-medium text-sky-400 hover:text-sky-300"
                        >
                          {isExpanded ? (
                            <ChevronDown className="h-3.5 w-3.5" />
                          ) : (
                            <ChevronRight className="h-3.5 w-3.5" />
                          )}
                          <span>
                            {isExpanded ? 'Masquer' : 'Voir'} le détail ({details.length}{' '}
                            opération{details.length > 1 ? 's' : ''})
                          </span>
                        </button>

                        {isExpanded && (
                          <div className="mt-2 max-h-56 divide-y divide-slate-800/60 overflow-y-auto rounded-lg border border-slate-800 bg-slate-950/70">
                            {details.map((d, idx) => {
                              const b = actionBadge(d.action);
                              return (
                                <div key={`${d.path}-${idx}`} className="px-2.5 py-1.5">
                                  <div className="flex items-center justify-between gap-2">
                                    <div className="flex min-w-0 items-center gap-2">
                                      <span
                                        className={`shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-medium ${b.cls}`}
                                      >
                                        {b.label}
                                      </span>
                                      <span className="truncate font-mono text-[11px] text-slate-200">
                                        {d.path}
                                      </span>
                                    </div>
                                    {d.size ? (
                                      <span className="shrink-0 font-mono text-[10px] text-slate-400">
                                        {formatBytes(d.size)}
                                      </span>
                                    ) : null}
                                  </div>
                                  {d.error && (
                                    <div className="mt-0.5 pl-1 font-mono text-[10px] text-rose-300">
                                      {d.error}
                                    </div>
                                  )}
                                </div>
                              );
                            })}
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
