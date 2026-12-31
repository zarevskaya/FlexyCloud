import { useCallback, useEffect, useState } from 'react';
import {
  Copy,
  Eye,
  FolderOpen,
  HardDrive,
  PieChart,
  RefreshCw,
  Trash2,
} from 'lucide-react';
import {
  api,
  DuplicateGroup,
  FileRecord,
  StorageAnalysisResponse,
  StorageFileEntry,
} from '../api/client';
import { formatBytes, formatDate } from '../utils/format';

interface StorageAnalyzerViewProps {
  onOpenFolder: (folderId: string | null) => void;
  onPreview: (file: FileRecord) => void;
  onTrashChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
}

function toFileRecord(f: StorageFileEntry): FileRecord {
  return {
    id: f.id,
    folderId: f.folderId,
    name: f.name,
    size: f.size,
    mimeType: f.mimeType,
    sha256: f.sha256,
    starred: false,
    createdAt: f.createdAt,
  };
}

export function StorageAnalyzerView({
  onOpenFolder,
  onPreview,
  onTrashChanged,
  onNotify,
}: StorageAnalyzerViewProps) {
  const [data, setData] = useState<StorageAnalysisResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [subTab, setSubTab] = useState<'duplicates' | 'largest'>('duplicates');
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.analyzeStorage();
      setData(res);
    } catch {
      onNotify('err', 'Impossible d’analyser le stockage.');
    } finally {
      setLoading(false);
    }
  }, [onNotify]);

  useEffect(() => {
    void load();
  }, [load]);

  async function trashOne(f: StorageFileEntry) {
    setBusyId(f.id);
    try {
      await api.trashFile(f.id);
      onNotify('ok', `« ${f.name} » envoyé dans la corbeille.`);
      onTrashChanged();
      await load();
    } catch {
      onNotify('err', 'Impossible de déplacer le fichier vers la corbeille.');
    } finally {
      setBusyId(null);
    }
  }

  async function trashDuplicateKeep(group: DuplicateGroup, keep: 'oldest' | 'newest') {
    if (group.files.length < 2) return;
    const keepIdx = keep === 'oldest' ? 0 : group.files.length - 1;
    const targets = group.files.filter((_, idx) => idx !== keepIdx);
    setBusyId(group.sha256);
    try {
      let moved = 0;
      for (const f of targets) {
        await api.trashFile(f.id);
        moved++;
      }
      onNotify(
        'ok',
        `${moved} doublon${moved > 1 ? 's' : ''} déplacé${moved > 1 ? 's' : ''} vers la corbeille.`,
      );
      onTrashChanged();
      await load();
    } catch {
      onNotify('err', 'Erreur lors du nettoyage des doublons.');
    } finally {
      setBusyId(null);
    }
  }

  const maxSize = data?.largestFiles?.[0]?.size || 1;

  return (
    <div className="mx-auto max-w-5xl space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-semibold text-white">
            <PieChart className="h-5 w-5 text-sky-400" />
            <span>Analyseur de stockage</span>
          </h1>
          <p className="text-xs text-slate-400">
            Repérez les plus gros fichiers et les doublons exacts (SHA-256). Les fichiers nettoyés
            sont envoyés dans la corbeille (récupérables).
          </p>
        </div>
        <button
          type="button"
          disabled={loading}
          onClick={() => void load()}
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700/90 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          <span>Actualiser</span>
        </button>
      </div>

      {/* KPIs */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div className="cloud-panel rounded-2xl border p-4">
          <div className="text-[11px] text-slate-400">Fichiers actifs</div>
          <div className="mt-1 text-xl font-bold text-white">{data ? data.totalFiles : '—'}</div>
        </div>
        <div className="cloud-panel rounded-2xl border p-4">
          <div className="text-[11px] text-slate-400">Espace utilisé</div>
          <div className="mt-1 text-xl font-bold text-white">
            {data ? formatBytes(data.totalBytes) : '—'}
          </div>
        </div>
        <div className="cloud-panel rounded-2xl border p-4">
          <div className="text-[11px] text-slate-400">Doublons détectés</div>
          <div className="mt-1 text-xl font-bold text-amber-300">
            {data ? `${data.duplicateFilesCount} (${data.duplicateGroupsCount} gr.)` : '—'}
          </div>
        </div>
        <div className="cloud-panel rounded-2xl border p-4">
          <div className="text-[11px] text-slate-400">Espace récupérable</div>
          <div className="mt-1 text-xl font-bold text-emerald-300">
            {data ? formatBytes(data.totalReclaimableBytes) : '—'}
          </div>
        </div>
      </div>

      {/* Onglets */}
      <div className="inline-flex rounded-xl border border-slate-800 bg-slate-950/70 p-1 text-xs">
        <button
          type="button"
          onClick={() => setSubTab('duplicates')}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-medium transition ${
            subTab === 'duplicates'
              ? 'bg-sky-500/20 text-sky-300'
              : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          <Copy className="h-3.5 w-3.5" />
          <span>Doublons ({data?.duplicateGroupsCount ?? 0})</span>
        </button>
        <button
          type="button"
          onClick={() => setSubTab('largest')}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-medium transition ${
            subTab === 'largest'
              ? 'bg-sky-500/20 text-sky-300'
              : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          <HardDrive className="h-3.5 w-3.5" />
          <span>Gros fichiers (Top {data?.largestFiles.length ?? 0})</span>
        </button>
      </div>

      {loading && !data ? (
        <div className="cloud-panel rounded-2xl border p-10 text-center text-sm text-slate-400">
          Analyse en cours…
        </div>
      ) : subTab === 'duplicates' ? (
        <div className="space-y-3">
          {data && data.duplicateGroups.length === 0 ? (
            <div className="cloud-panel rounded-2xl border p-10 text-center text-sm text-slate-400">
              Aucun doublon détecté sur votre espace.
            </div>
          ) : (
            data?.duplicateGroups.map((grp) => (
              <div key={grp.sha256} className="cloud-panel overflow-hidden rounded-2xl border">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800/80 bg-slate-950/50 px-4 py-2.5">
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="rounded-md bg-amber-500/15 px-2 py-0.5 font-semibold text-amber-300">
                      {grp.count} exemplaires
                    </span>
                    <span className="font-medium text-white">{formatBytes(grp.size)} chacun</span>
                    <span className="text-slate-400">·</span>
                    <span className="text-emerald-300">
                      {formatBytes(grp.reclaimableBytes)} récupérables
                    </span>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <button
                      type="button"
                      disabled={busyId === grp.sha256}
                      onClick={() => void trashDuplicateKeep(grp, 'oldest')}
                      className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
                    >
                      Garder le plus ancien
                    </button>
                    <button
                      type="button"
                      disabled={busyId === grp.sha256}
                      onClick={() => void trashDuplicateKeep(grp, 'newest')}
                      className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
                    >
                      Garder le plus récent
                    </button>
                  </div>
                </div>
                <div className="divide-y divide-slate-800/60">
                  {grp.files.map((f) => (
                    <div
                      key={f.id}
                      className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-xs hover:bg-slate-800/25"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="truncate font-medium text-white">{f.name}</div>
                        <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[11px] text-slate-400">
                          <button
                            type="button"
                            onClick={() => onOpenFolder(f.folderId)}
                            className="inline-flex items-center gap-1 text-sky-400 hover:underline"
                          >
                            <FolderOpen className="h-3 w-3" />
                            <span>{f.folderPath}</span>
                          </button>
                          <span>·</span>
                          <span>{formatDate(f.createdAt)}</span>
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() => onPreview(toFileRecord(f))}
                          title="Aperçu"
                          className="rounded-lg border border-slate-800 bg-slate-900 p-1.5 text-slate-300 transition hover:bg-slate-800 hover:text-white"
                        >
                          <Eye className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          disabled={busyId === f.id || busyId === grp.sha256}
                          onClick={() => void trashOne(f)}
                          title="Envoyer dans la corbeille"
                          className="rounded-lg border border-rose-500/30 bg-rose-500/10 p-1.5 text-rose-300 transition hover:bg-rose-500/20 disabled:opacity-50"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            ))
          )}
        </div>
      ) : (
        <div className="cloud-panel overflow-hidden rounded-2xl border">
          {data && data.largestFiles.length === 0 ? (
            <div className="p-10 text-center text-sm text-slate-400">Aucun fichier actif.</div>
          ) : (
            <div className="divide-y divide-slate-800/60">
              {data?.largestFiles.map((f) => {
                const pct = Math.max(3, Math.round((f.size / maxSize) * 100));
                return (
                  <div
                    key={f.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs hover:bg-slate-800/25"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate font-medium text-white">{f.name}</span>
                        <span className="shrink-0 font-mono font-semibold text-sky-300">
                          {formatBytes(f.size)}
                        </span>
                      </div>
                      <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-800/80">
                        <div
                          className="h-full rounded-full bg-sky-500/80"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px] text-slate-400">
                        <button
                          type="button"
                          onClick={() => onOpenFolder(f.folderId)}
                          className="inline-flex items-center gap-1 text-sky-400 hover:underline"
                        >
                          <FolderOpen className="h-3 w-3" />
                          <span>{f.folderPath}</span>
                        </button>
                        <span>·</span>
                        <span>{formatDate(f.createdAt)}</span>
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => onPreview(toFileRecord(f))}
                        title="Aperçu"
                        className="rounded-lg border border-slate-800 bg-slate-900 p-1.5 text-slate-300 transition hover:bg-slate-800 hover:text-white"
                      >
                        <Eye className="h-3.5 w-3.5" />
                      </button>
                      <button
                        type="button"
                        disabled={busyId === f.id}
                        onClick={() => void trashOne(f)}
                        title="Envoyer dans la corbeille"
                        className="rounded-lg border border-rose-500/30 bg-rose-500/10 p-1.5 text-rose-300 transition hover:bg-rose-500/20 disabled:opacity-50"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
