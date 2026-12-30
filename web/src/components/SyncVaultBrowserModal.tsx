import { useCallback, useEffect, useState } from 'react';
import {
  CheckSquare,
  ChevronRight,
  Download,
  Eye,
  File as FileIcon,
  FileText,
  Film,
  Folder,
  FolderOpen,
  HardDriveDownload,
  Home,
  Image as ImageIcon,
  Loader2,
  LockOpen,
  Music,
  RefreshCw,
  Search,
  Square,
  X,
} from 'lucide-react';
import {
  api,
  SyncBrowseFile,
  SyncBrowseFolder,
  SyncJob,
} from '../api/client';
import { formatBytes } from '../utils/format';

interface SyncVaultBrowserModalProps {
  job: SyncJob;
  folderOptions: Array<{ id: string; path: string }>;
  onClose: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

function canInlinePreview(mt: string): 'image' | 'video' | 'audio' | 'pdf' | 'text' | null {
  if (mt.startsWith('image/') && !mt.includes('svg')) return 'image';
  if (mt.startsWith('video/')) return 'video';
  if (mt.startsWith('audio/')) return 'audio';
  if (mt === 'application/pdf') return 'pdf';
  if (mt.startsWith('text/') || mt === 'application/json') return 'text';
  return null;
}

function fileIcon(mt: string) {
  if (mt.startsWith('image/')) return <ImageIcon className="h-4 w-4 shrink-0 text-sky-400" />;
  if (mt.startsWith('video/')) return <Film className="h-4 w-4 shrink-0 text-violet-400" />;
  if (mt.startsWith('audio/')) return <Music className="h-4 w-4 shrink-0 text-emerald-400" />;
  if (mt.startsWith('text/') || mt === 'application/pdf' || mt === 'application/json') {
    return <FileText className="h-4 w-4 shrink-0 text-amber-400" />;
  }
  return <FileIcon className="h-4 w-4 shrink-0 text-slate-400" />;
}

function fmtDate(ts: number): string {
  if (!ts) return '';
  return new Date(ts * 1000).toLocaleString('fr-FR', {
    day: '2-digit',
    month: '2-digit',
    year: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function SyncVaultBrowserModal({
  job,
  folderOptions,
  onClose,
  onNotify,
  onApiError,
}: SyncVaultBrowserModalProps) {
  const [curPath, setCurPath] = useState('');
  const [query, setQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [folders, setFolders] = useState<SyncBrowseFolder[]>([]);
  const [files, setFiles] = useState<SyncBrowseFile[]>([]);
  const [totalFiles, setTotalFiles] = useState(0);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [restoreTarget, setRestoreTarget] = useState<string>('__job__');
  const [restoring, setRestoring] = useState(false);

  // Aperçu léger à la volée
  const [previewFile, setPreviewFile] = useState<SyncBrowseFile | null>(null);
  const [previewText, setPreviewText] = useState<string | null>(null);
  const [previewTextLoading, setPreviewTextLoading] = useState(false);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedQuery(query.trim()), 260);
    return () => window.clearTimeout(t);
  }, [query]);

  const load = useCallback(
    async (targetPath: string, q: string) => {
      setLoading(true);
      try {
        const res = await api.browseSyncJob(job.id, targetPath, q);
        setFolders(res.folders || []);
        setFiles(res.files || []);
        setTotalFiles(res.totalFiles || 0);
      } catch (err) {
        onApiError(err, 'Exploration de la synchronisation impossible');
      } finally {
        setLoading(false);
      }
    },
    [job.id, onApiError],
  );

  useEffect(() => {
    void load(curPath, debouncedQuery);
  }, [curPath, debouncedQuery, load]);

  useEffect(() => {
    if (!previewFile) {
      setPreviewText(null);
      return;
    }
    const kind = canInlinePreview(previewFile.mimeType);
    if (kind !== 'text') {
      setPreviewText(null);
      return;
    }
    if (previewFile.size > 2 * 1024 * 1024) {
      setPreviewText('Fichier trop volumineux pour un aperçu texte (> 2 Mo). Utilisez le bouton Télécharger.');
      return;
    }
    const ctrl = new AbortController();
    setPreviewTextLoading(true);
    fetch(api.syncJobDownloadUrl(job.id, previewFile.path, true), {
      credentials: 'include',
      signal: ctrl.signal,
    })
      .then((r) => {
        if (!r.ok) throw new Error(`HTTP ${r.status}`);
        return r.text();
      })
      .then((txt) => {
        if (!ctrl.signal.aborted) setPreviewText(txt.slice(0, 200_000));
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setPreviewText('Aperçu texte indisponible.');
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setPreviewTextLoading(false);
      });
    return () => {
      ctrl.abort();
    };
  }, [job.id, previewFile]);

  const toggleSelect = (p: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(p)) next.delete(p);
      else next.add(p);
      return next;
    });
  };

  const handleRestore = async (paths: string[]) => {
    if (paths.length === 0) return;
    setRestoring(true);
    try {
      const opts =
        restoreTarget === '__job__'
          ? { useJobFolder: true }
          : { targetFolderId: restoreTarget === '__root__' ? null : restoreTarget };
      const res = await api.restoreSyncJobFiles(job.id, paths, opts);
      if (res.restored > 0) {
        onNotify(
          'ok',
          `${res.restored} fichier${res.restored > 1 ? 's' : ''} restauré${res.restored > 1 ? 's' : ''} dans FlexyCloud.`,
        );
      }
      if (res.errors && res.errors.length > 0) {
        onNotify('err', `${res.errors.length} erreur(s) : ${res.errors[0]}`);
      }
      setSelected(new Set());
    } catch (err) {
      onApiError(err, 'Restauration impossible');
    } finally {
      setRestoring(false);
    }
  };

  const segments = curPath ? curPath.split('/').filter(Boolean) : [];
  const isEncrypted = job.encryptMode !== 'none';

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-2.5 backdrop-blur-sm sm:p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget && !previewFile) onClose();
      }}
    >
      <div className="cloud-panel flex max-h-[90vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-slate-700/80 shadow-2xl">
        {/* En-tête */}
        <div className="flex items-start justify-between gap-3 border-b border-slate-800/80 px-4 py-3.5 sm:px-5">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <FolderOpen className="h-4 w-4 shrink-0 text-sky-400" />
              <h2 className="truncate text-sm font-semibold text-white">
                Explorateur — {job.name}
              </h2>
              {isEncrypted && (
                <span className="inline-flex items-center gap-1 rounded-full border border-violet-500/30 bg-violet-500/15 px-2 py-0.5 text-[10px] font-medium text-violet-200">
                  <LockOpen className="h-3 w-3 text-violet-300" />
                  Déchiffré à la volée · AES-256
                </span>
              )}
            </div>
            <p className="mt-0.5 text-[11px] text-slate-400">
              {job.targetMountName}
              {job.targetPath ? `/${job.targetPath}` : ''} · {totalFiles} fichier
              {totalFiles > 1 ? 's' : ''} sur la cible
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Barre recherche + fil d'Ariane */}
        <div className="space-y-2.5 border-b border-slate-800/70 bg-slate-950/35 px-4 py-3 sm:px-5">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-1">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
              <input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Rechercher un fichier en clair dans toute la synchro…"
                className="w-full rounded-xl border border-slate-700/80 bg-slate-950/70 py-1.5 pr-8 pl-8 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
              {query && (
                <button
                  type="button"
                  onClick={() => setQuery('')}
                  className="absolute top-1/2 right-2.5 -translate-y-1/2 text-slate-500 hover:text-slate-200"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
            <button
              type="button"
              onClick={() => void load(curPath, debouncedQuery)}
              title="Actualiser"
              className="rounded-xl border border-slate-700/80 bg-slate-900/70 p-2 text-slate-300 transition hover:bg-slate-800 hover:text-white"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin text-sky-400' : ''}`} />
            </button>
          </div>

          {!debouncedQuery && (
            <div className="cloud-no-scrollbar flex items-center gap-1 overflow-x-auto text-xs">
              <button
                type="button"
                onClick={() => {
                  setCurPath('');
                  setSelected(new Set());
                }}
                className={`inline-flex shrink-0 items-center gap-1 rounded-lg px-2 py-1 transition ${
                  curPath === ''
                    ? 'bg-sky-500/15 font-medium text-sky-300'
                    : 'text-slate-400 hover:bg-slate-800/70 hover:text-white'
                }`}
              >
                <Home className="h-3.5 w-3.5" />
                <span>Racine</span>
              </button>
              {segments.map((seg, idx) => {
                const sub = segments.slice(0, idx + 1).join('/');
                const last = idx === segments.length - 1;
                return (
                  <span key={sub} className="flex shrink-0 items-center gap-1">
                    <ChevronRight className="h-3.5 w-3.5 text-slate-600" />
                    <button
                      type="button"
                      onClick={() => {
                        setCurPath(sub);
                        setSelected(new Set());
                      }}
                      className={`max-w-[180px] truncate rounded-lg px-2 py-1 transition ${
                        last
                          ? 'bg-sky-500/15 font-medium text-sky-300'
                          : 'text-slate-400 hover:bg-slate-800/70 hover:text-white'
                      }`}
                    >
                      {seg}
                    </button>
                  </span>
                );
              })}
            </div>
          )}
        </div>

        {/* Liste dossiers & fichiers */}
        <div className="min-h-[260px] flex-1 overflow-y-auto p-3 sm:p-4">
          {loading ? (
            <div className="flex flex-col items-center justify-center gap-2.5 py-16 text-xs text-slate-400">
              <Loader2 className="h-6 w-6 animate-spin text-sky-400" />
              <span>
                {isEncrypted
                  ? 'Lecture et déchiffrement de l’arborescence…'
                  : 'Lecture du montage distant…'}
              </span>
            </div>
          ) : folders.length === 0 && files.length === 0 ? (
            <div className="flex flex-col items-center justify-center gap-2 py-16 text-center text-xs text-slate-400">
              <Folder className="h-8 w-8 text-slate-600" />
              <div className="font-medium text-slate-300">
                {debouncedQuery ? 'Aucun fichier correspondant' : 'Dossier vide'}
              </div>
              <p className="max-w-sm text-[11px] text-slate-500">
                {debouncedQuery
                  ? `Aucun résultat pour « ${debouncedQuery} ».`
                  : 'Aucun fichier synchronisé dans cet emplacement pour le moment.'}
              </p>
            </div>
          ) : (
            <div className="divide-y divide-slate-800/60 overflow-hidden rounded-xl border border-slate-800/80 bg-slate-950/45">
              {/* Sous-dossiers */}
              {folders.map((d) => (
                <button
                  key={d.path}
                  type="button"
                  onClick={() => {
                    setCurPath(d.path);
                    setSelected(new Set());
                  }}
                  className="flex w-full items-center justify-between gap-3 px-3.5 py-2.5 text-left transition hover:bg-slate-800/45"
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-sky-500/12 text-sky-400">
                      <Folder className="h-4 w-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="truncate text-xs font-medium text-slate-100">{d.name}</div>
                      <div className="text-[10px] text-slate-500">
                        {d.fileCount} fichier{d.fileCount > 1 ? 's' : ''}
                      </div>
                    </div>
                  </div>
                  <ChevronRight className="h-4 w-4 shrink-0 text-slate-500" />
                </button>
              ))}

              {/* Fichiers */}
              {files.map((f) => {
                const isChecked = selected.has(f.path);
                const previewKind = canInlinePreview(f.mimeType);
                return (
                  <div
                    key={f.path}
                    className={`flex items-center justify-between gap-2 px-3 py-2.5 transition sm:px-3.5 ${
                      isChecked ? 'bg-sky-500/10' : 'hover:bg-slate-800/35'
                    }`}
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-2.5">
                      <button
                        type="button"
                        onClick={() => toggleSelect(f.path)}
                        aria-label={`Sélectionner ${f.name}`}
                        className={`shrink-0 transition ${
                          isChecked ? 'text-sky-400' : 'text-slate-500 hover:text-slate-200'
                        }`}
                      >
                        {isChecked ? (
                          <CheckSquare className="h-4 w-4" />
                        ) : (
                          <Square className="h-4 w-4" />
                        )}
                      </button>

                      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-900/90">
                        {fileIcon(f.mimeType)}
                      </div>

                      <div className="min-w-0 flex-1">
                        <div className="truncate text-xs font-medium text-slate-100">{f.name}</div>
                        <div className="flex flex-wrap items-center gap-x-2 text-[10px] text-slate-500">
                          <span>{formatBytes(f.size)}</span>
                          {f.modTime > 0 && (
                            <>
                              <span>·</span>
                              <span>{fmtDate(f.modTime)}</span>
                            </>
                          )}
                          {debouncedQuery && f.path !== f.name && (
                            <>
                              <span>·</span>
                              <span className="truncate font-mono text-sky-400/80">{f.path}</span>
                            </>
                          )}
                        </div>
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1">
                      {previewKind && (
                        <button
                          type="button"
                          onClick={() => setPreviewFile(f)}
                          title="Aperçu en clair"
                          className="rounded-lg p-1.5 text-slate-400 transition hover:bg-sky-500/15 hover:text-sky-300"
                        >
                          <Eye className="h-4 w-4" />
                        </button>
                      )}
                      <a
                        href={api.syncJobDownloadUrl(job.id, f.path, false)}
                        title="Télécharger en clair"
                        className="rounded-lg p-1.5 text-slate-400 transition hover:bg-emerald-500/15 hover:text-emerald-300"
                      >
                        <Download className="h-4 w-4" />
                      </a>
                      <button
                        type="button"
                        disabled={restoring}
                        onClick={() => void handleRestore([f.path])}
                        title="Restaurer ce fichier dans FlexyCloud"
                        className="rounded-lg p-1.5 text-slate-400 transition hover:bg-violet-500/15 hover:text-violet-300 disabled:opacity-40"
                      >
                        <HardDriveDownload className="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Barre inférieure : destination de restauration & action groupée */}
        <div className="flex flex-col justify-between gap-2.5 border-t border-slate-800/80 bg-slate-950/45 px-4 py-3 text-xs sm:flex-row sm:items-center sm:px-5">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span className="shrink-0 text-[11px] text-slate-400">Restaurer vers :</span>
            <select
              value={restoreTarget}
              onChange={(e) => setRestoreTarget(e.target.value)}
              className="max-w-full rounded-xl border border-slate-700/80 bg-slate-950 px-2.5 py-1.5 text-[11px] text-white focus:border-sky-500 focus:outline-none sm:max-w-xs"
            >
              <option value="__job__">Dossier d’origine ({job.localFolderName})</option>
              <option value="__root__">Mes fichiers (racine)</option>
              {folderOptions.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.path}
                </option>
              ))}
            </select>
          </div>

          <div className="flex shrink-0 items-center justify-end gap-2">
            {selected.size > 0 && (
              <button
                type="button"
                disabled={restoring}
                onClick={() => void handleRestore(Array.from(selected))}
                className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-1.5 font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-50"
              >
                {restoring ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <HardDriveDownload className="h-3.5 w-3.5" />
                )}
                <span>
                  Restaurer ({selected.size})
                </span>
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-slate-700/80 px-3.5 py-1.5 font-medium text-slate-300 hover:bg-slate-800"
            >
              Fermer
            </button>
          </div>
        </div>
      </div>

      {/* Lightbox d'aperçu en clair à la volée */}
      {previewFile && (
        <div
          className="fixed inset-0 z-[60] flex flex-col bg-black/90 backdrop-blur-md"
          onClick={(e) => {
            if (e.target === e.currentTarget) setPreviewFile(null);
          }}
        >
          <div className="flex items-center justify-between gap-3 border-b border-slate-800/80 bg-slate-950/80 px-4 py-3">
            <div className="flex min-w-0 items-center gap-2">
              {fileIcon(previewFile.mimeType)}
              <span className="truncate text-xs font-medium text-white">{previewFile.name}</span>
              <span className="shrink-0 font-mono text-[10px] text-slate-400">
                {formatBytes(previewFile.size)}
              </span>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              <a
                href={api.syncJobDownloadUrl(job.id, previewFile.path, false)}
                className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
              >
                <Download className="h-3.5 w-3.5 text-emerald-400" />
                <span className="hidden sm:inline">Télécharger</span>
              </a>
              <button
                type="button"
                disabled={restoring}
                onClick={() => void handleRestore([previewFile.path])}
                className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
              >
                <HardDriveDownload className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">Restaurer</span>
              </button>
              <button
                type="button"
                onClick={() => setPreviewFile(null)}
                className="rounded-xl p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          </div>

          <div className="flex flex-1 items-center justify-center overflow-auto p-4">
            {(() => {
              const kind = canInlinePreview(previewFile.mimeType);
              const url = api.syncJobDownloadUrl(job.id, previewFile.path, true);
              if (kind === 'image') {
                return (
                  <img
                    src={url}
                    alt={previewFile.name}
                    className="max-h-[82vh] max-w-[92vw] rounded-xl object-contain shadow-2xl"
                  />
                );
              }
              if (kind === 'video') {
                return (
                  <video
                    src={url}
                    controls
                    autoPlay
                    className="max-h-[82vh] max-w-[92vw] rounded-xl bg-black shadow-2xl"
                  />
                );
              }
              if (kind === 'audio') {
                return (
                  <div className="cloud-panel flex flex-col items-center gap-4 rounded-2xl border p-8">
                    <Music className="h-10 w-10 text-emerald-400" />
                    <div className="text-sm font-medium text-white">{previewFile.name}</div>
                    <audio src={url} controls autoPlay className="w-72 sm:w-96" />
                  </div>
                );
              }
              if (kind === 'pdf') {
                return (
                  <iframe
                    src={url}
                    title={previewFile.name}
                    className="h-[82vh] w-full max-w-5xl rounded-xl border border-slate-800 bg-white"
                  />
                );
              }
              return (
                <div className="cloud-panel max-h-[82vh] w-full max-w-4xl overflow-auto rounded-2xl border p-4">
                  {previewTextLoading ? (
                    <div className="flex items-center justify-center gap-2 py-12 text-xs text-slate-400">
                      <Loader2 className="h-4 w-4 animate-spin text-sky-400" />
                      Déchiffrement…
                    </div>
                  ) : (
                    <pre className="whitespace-pre-wrap break-words font-mono text-xs text-slate-200">
                      {previewText}
                    </pre>
                  )}
                </div>
              );
            })()}
          </div>
        </div>
      )}
    </div>
  );
}
