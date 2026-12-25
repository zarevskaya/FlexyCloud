import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertCircle,
  ArrowDown,
  ArrowLeftRight,
  ArrowUp,
  CheckCircle2,
  Clock,
  Cloud,
  Database,
  Edit3,
  File as FileIcon,
  Folder,
  Gauge,
  History,
  KeyRound,
  Lock,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Server,
  Shield,
  Square,
  Trash2,
  X,
  Zap,
} from 'lucide-react';
import {
  api,
  Folder as FolderRecord,
  S3MountSummary,
  SFTPMountSummary,
  SyncJob,
  SyncJobInput,
  SyncRun,
  WebDAVMountSummary,
} from '../api/client';
import { formatBytes } from '../utils/format';

interface SyncViewProps {
  s3Mounts: S3MountSummary[];
  sftpMounts: SFTPMountSummary[];
  webdavMounts: WebDAVMountSummary[];
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

interface ParsedSummary {
  uploaded?: number;
  downloaded?: number;
  deleted?: number;
  conflicts?: number;
  skipped?: number;
  bytesTransferred?: number;
}

const SCHEDULES = [
  { value: 0, label: 'Manuel uniquement' },
  { value: 15, label: 'Toutes les 15 min' },
  { value: 60, label: 'Toutes les heures' },
  { value: 360, label: 'Toutes les 6 heures' },
  { value: 1440, label: 'Tous les jours (24 h)' },
];

function fmtDate(ts: number | null | undefined): string {
  if (!ts) return 'Jamais';
  return new Date(ts * 1000).toLocaleString('fr-FR', {
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function parseSummary(raw: string): ParsedSummary | null {
  if (!raw) return null;
  try {
    return JSON.parse(raw) as ParsedSummary;
  } catch {
    return null;
  }
}

function formatEta(remainingBytes: number, bytesPerSec: number): string {
  if (remainingBytes <= 0 || bytesPerSec <= 0) return '';
  const sec = Math.ceil(remainingBytes / bytesPerSec);
  if (sec < 60) return `~${sec} s`;
  const min = Math.floor(sec / 60);
  const remSec = sec % 60;
  if (min < 60) return remSec > 0 ? `~${min} min ${remSec} s` : `~${min} min`;
  const hrs = Math.floor(min / 60);
  const remMin = min % 60;
  return remMin > 0 ? `~${hrs} h ${remMin} min` : `~${hrs} h`;
}

function randomPassword(len = 24): string {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%&*';
  const arr = new Uint8Array(len);
  crypto.getRandomValues(arr);
  return Array.from(arr, (b) => chars[b % chars.length]).join('');
}

export function SyncView({
  s3Mounts,
  sftpMounts,
  webdavMounts,
  onNotify,
  onApiError,
}: SyncViewProps) {
  const [jobs, setJobs] = useState<SyncJob[]>([]);
  const [folders, setFolders] = useState<FolderRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<SyncJob | null>(null);
  const [historyJob, setHistoryJob] = useState<SyncJob | null>(null);
  const [runs, setRuns] = useState<SyncRun[]>([]);
  const [runsLoading, setRunsLoading] = useState(false);

  // Formulaire
  const [name, setName] = useState('');
  const [localFolderId, setLocalFolderId] = useState<string>('');
  const [targetComposite, setTargetComposite] = useState<string>('');
  const [targetPath, setTargetPath] = useState('');
  const [direction, setDirection] = useState<'push' | 'pull' | 'bi'>('push');
  const [deleteMirror, setDeleteMirror] = useState(false);
  const [conflictPolicy, setConflictPolicy] = useState<'keep_both' | 'newest' | 'local' | 'remote'>('keep_both');
  const [encryptMode, setEncryptMode] = useState<'none' | 'content' | 'full'>('content');
  const [encryptPassword, setEncryptPassword] = useState('');
  const [scheduleMinutes, setScheduleMinutes] = useState(60);
  const [autoOnChange, setAutoOnChange] = useState(true);
  const [excludePatterns, setExcludePatterns] = useState('');
  const [saving, setSaving] = useState(false);

  const allTargets = useMemo(() => {
    const list: { key: string; type: 's3' | 'sftp' | 'webdav'; id: string; label: string; readOnly: boolean }[] = [];
    for (const m of s3Mounts) {
      list.push({ key: `s3:${m.id}`, type: 's3', id: m.id, label: `S3 · ${m.name}`, readOnly: m.readOnly });
    }
    for (const m of sftpMounts) {
      list.push({ key: `sftp:${m.id}`, type: 'sftp', id: m.id, label: `SFTP · ${m.name}`, readOnly: m.readOnly });
    }
    for (const m of webdavMounts) {
      list.push({ key: `webdav:${m.id}`, type: 'webdav', id: m.id, label: `WebDAV · ${m.name}`, readOnly: m.readOnly });
    }
    return list;
  }, [s3Mounts, sftpMounts, webdavMounts]);

  const folderPaths = useMemo(() => {
    const byId = new Map(folders.map((f) => [f.id, f]));
    const fullPath = (id: string): string => {
      const parts: string[] = [];
      let cur: FolderRecord | undefined = byId.get(id);
      let guard = 0;
      while (cur && guard++ < 20) {
        parts.unshift(cur.name);
        cur = cur.parentId ? byId.get(cur.parentId) : undefined;
      }
      return '/' + parts.join('/');
    };
    return folders
      .map((f) => ({ id: f.id, path: fullPath(f.id) }))
      .sort((a, b) => a.path.localeCompare(b.path, 'fr'));
  }, [folders]);

  const loadJobs = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const [jRes, fRes] = await Promise.all([api.listSyncJobs(), api.listAllFolders()]);
      setJobs(jRes.jobs || []);
      setFolders(fRes.folders || []);
    } catch (err) {
      if (!silent) onApiError(err, 'Chargement des synchronisations impossible');
    } finally {
      if (!silent) setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void loadJobs();
  }, [loadJobs]);

  // Rafraîchit automatiquement toutes les secondes tant qu'une synchro est en cours
  useEffect(() => {
    const hasRunning = jobs.some((j) => j.running || j.lastStatus === 'running');
    if (!hasRunning) return;
    const id = setInterval(() => {
      if (!document.hidden) void loadJobs(true);
    }, 1000);
    return () => clearInterval(id);
  }, [jobs, loadJobs]);

  const openCreate = () => {
    setEditing(null);
    setName('');
    setLocalFolderId('');
    setTargetComposite(allTargets[0]?.key || '');
    setTargetPath('');
    setDirection('push');
    setDeleteMirror(false);
    setConflictPolicy('keep_both');
    setEncryptMode('content');
    setEncryptPassword('');
    setScheduleMinutes(60);
    setAutoOnChange(true);
    setExcludePatterns('');
    setModalOpen(true);
  };

  const openEdit = (j: SyncJob) => {
    setEditing(j);
    setName(j.name);
    setLocalFolderId(j.localFolderId || '');
    setTargetComposite(`${j.targetType}:${j.targetMountId}`);
    setTargetPath(j.targetPath || '');
    setDirection(j.direction);
    setDeleteMirror(j.deleteMirror);
    setConflictPolicy(j.conflictPolicy);
    setEncryptMode(j.encryptMode);
    setEncryptPassword('');
    setScheduleMinutes(j.scheduleMinutes);
    setAutoOnChange(j.autoOnChange);
    setExcludePatterns(j.excludePatterns || '');
    setModalOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    const [tType, tId] = targetComposite.split(':');
    if (!tType || !tId) {
      onNotify('err', 'Sélectionnez un montage cible (S3, SFTP ou WebDAV).');
      return;
    }
    if (encryptMode !== 'none' && !editing?.hasEncryptKey && encryptPassword.length < 6) {
      onNotify('err', 'Mot de passe de chiffrement requis (6 caractères minimum).');
      return;
    }
    setSaving(true);
    try {
      const payload: SyncJobInput = {
        name: name.trim(),
        localFolderId: localFolderId || null,
        targetType: tType as 's3' | 'sftp' | 'webdav',
        targetMountId: tId,
        targetPath: targetPath.trim(),
        direction,
        deleteMirror,
        conflictPolicy,
        encryptMode,
        scheduleMinutes,
        autoOnChange,
        excludePatterns: excludePatterns.trim(),
      };
      if (encryptPassword) {
        payload.encryptPassword = encryptPassword;
      }
      if (editing) {
        await api.updateSyncJob(editing.id, payload);
        onNotify('ok', `Synchronisation « ${payload.name} » mise à jour.`);
      } else {
        await api.createSyncJob(payload);
        onNotify('ok', `Synchronisation « ${payload.name} » créée.`);
      }
      setModalOpen(false);
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Enregistrement impossible');
    } finally {
      setSaving(false);
    }
  };

  const handleRun = async (j: SyncJob) => {
    try {
      await api.runSyncJob(j.id);
      onNotify('ok', `Synchronisation « ${j.name} » lancée.`);
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Lancement impossible');
    }
  };

  const handleCancel = async (j: SyncJob) => {
    try {
      await api.cancelSyncJob(j.id);
      onNotify('ok', `Arrêt demandé pour « ${j.name} ».`);
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Annulation impossible');
    }
  };

  const handleToggle = async (j: SyncJob) => {
    try {
      await api.updateSyncJob(j.id, { enabled: !j.enabled });
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Modification impossible');
    }
  };

  const handleDelete = async (j: SyncJob) => {
    if (!window.confirm(`Supprimer la tâche de synchronisation « ${j.name} » ? Les fichiers existants ne seront pas supprimés.`)) {
      return;
    }
    try {
      await api.deleteSyncJob(j.id);
      onNotify('ok', `Synchronisation « ${j.name} » supprimée.`);
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Suppression impossible');
    }
  };

  const openHistory = async (j: SyncJob) => {
    setHistoryJob(j);
    setRunsLoading(true);
    try {
      const res = await api.listSyncJobRuns(j.id);
      setRuns(res.runs || []);
    } catch (err) {
      onApiError(err, 'Chargement de l’historique impossible');
    } finally {
      setRunsLoading(false);
    }
  };

  const targetIcon = (t: string) =>
    t === 's3' ? <Database className="h-3.5 w-3.5" /> : t === 'sftp' ? <Server className="h-3.5 w-3.5" /> : <Cloud className="h-3.5 w-3.5" />;

  const directionBadge = (d: SyncJob['direction']) => {
    if (d === 'push') {
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2 py-0.5 text-[11px] font-medium text-sky-300">
          <ArrowUp className="h-3 w-3" /> Local → Distant
        </span>
      );
    }
    if (d === 'pull') {
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-indigo-500/15 px-2 py-0.5 text-[11px] font-medium text-indigo-300">
          <ArrowDown className="h-3 w-3" /> Distant → Local
        </span>
      );
    }
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11px] font-medium text-emerald-300">
        <ArrowLeftRight className="h-3 w-3" /> Bidirectionnelle
      </span>
    );
  };

  return (
    <div className="space-y-5">
      {/* En-tête */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-semibold text-white">
            <RefreshCw className="h-5 w-5 text-sky-400" />
            Synchronisations
          </h1>
          <p className="text-xs text-slate-400">
            Synchronisez vos dossiers vers S3, SFTP ou WebDAV en sens unique ou bidirectionnel, avec chiffrement AES-256-GCM.
          </p>
        </div>
        <button
          type="button"
          onClick={openCreate}
          disabled={allTargets.length === 0}
          className="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <Plus className="h-4 w-4" />
          Nouvelle synchronisation
        </button>
      </div>

      {allTargets.length === 0 && (
        <div className="cloud-panel rounded-2xl border border-amber-500/30 bg-amber-500/10 p-4 text-xs text-amber-200">
          Aucun stockage externe (S3, SFTP ou WebDAV) n&apos;est encore configuré. Ajoutez-en un dans{' '}
          <strong>Paramètres → Stockages &amp; Services</strong> pour créer une synchronisation.
        </div>
      )}

      {/* Liste des tâches */}
      {loading ? (
        <div className="cloud-panel rounded-2xl border p-12 text-center text-xs text-slate-400">
          Chargement des synchronisations…
        </div>
      ) : jobs.length === 0 ? (
        <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-sky-500/10 text-sky-400">
            <RefreshCw className="h-6 w-6" />
          </div>
          <div className="text-sm font-medium text-white">Aucune tâche de synchronisation</div>
          <p className="max-w-md text-xs text-slate-400">
            Sauvegardez ou synchronisez automatiquement n&apos;importe quel dossier vers vos stockages S3, SFTP ou WebDAV avec chiffrement de bout en bout.
          </p>
        </div>
      ) : (
        <div className="grid gap-4">
          {jobs.map((j) => {
            const sum = parseSummary(j.lastSummary);
            const isBusy = j.running || j.lastStatus === 'running';
            return (
              <div
                key={j.id}
                className={`cloud-panel rounded-2xl border p-4 transition ${
                  j.enabled ? 'border-slate-800/80' : 'border-slate-800/40 opacity-65'
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-semibold text-white">{j.name}</span>
                      {directionBadge(j.direction)}
                      {j.encryptMode !== 'none' && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-violet-500/15 px-2 py-0.5 text-[11px] font-medium text-violet-300">
                          <Lock className="h-3 w-3" />
                          {j.encryptMode === 'full' ? 'Chiffré intégral' : 'Chiffré (.fxc)'}
                        </span>
                      )}
                      {j.autoOnChange && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-300">
                          <Zap className="h-3 w-3" /> Auto
                        </span>
                      )}
                      {!j.enabled && (
                        <span className="rounded-full bg-slate-700/70 px-2 py-0.5 text-[10px] font-medium text-slate-300">
                          En pause
                        </span>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-2 text-xs text-slate-300">
                      <span className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900/70 px-2 py-1 font-mono text-[11px]">
                        <Folder className="h-3.5 w-3.5 text-sky-400" />
                        {j.localFolderName}
                      </span>
                      <span className="text-slate-500">
                        {j.direction === 'bi' ? '↔' : j.direction === 'pull' ? '←' : '→'}
                      </span>
                      <span className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900/70 px-2 py-1 font-mono text-[11px]">
                        {targetIcon(j.targetType)}
                        {j.targetMountName}
                        {j.targetPath ? `/${j.targetPath}` : ''}
                      </span>
                    </div>

                    <div className="flex flex-wrap items-center gap-3 pt-1 text-[11px] text-slate-400">
                      <span className="inline-flex items-center gap-1">
                        <Clock className="h-3 w-3" />
                        {SCHEDULES.find((s) => s.value === j.scheduleMinutes)?.label || `Toutes les ${j.scheduleMinutes} min`}
                      </span>
                      <span>Dernière exécution : {fmtDate(j.lastRunAt)}</span>
                      {j.lastStatus === 'ok' && sum && (
                        <span className="inline-flex items-center gap-1 text-emerald-400">
                          <CheckCircle2 className="h-3.5 w-3.5" />
                          ↑{sum.uploaded || 0} · ↓{sum.downloaded || 0}
                          {(sum.deleted || 0) > 0 ? ` · −${sum.deleted}` : ''}
                          {(sum.conflicts || 0) > 0 ? ` · ${sum.conflicts} conflit(s)` : ''}
                        </span>
                      )}
                      {isBusy && (
                        <span className="inline-flex items-center gap-1 text-sky-400">
                          <RefreshCw className="h-3.5 w-3.5 animate-spin" /> En cours…
                        </span>
                      )}
                    </div>

                    {j.lastStatus === 'error' && j.lastError && (
                      <div className="mt-1 flex items-center gap-1.5 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-1.5 text-[11px] text-rose-300">
                        <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                        <span className="truncate">{j.lastError}</span>
                      </div>
                    )}
                  </div>

                  {/* Actions */}
                  <div className="flex items-center gap-1.5">
                    {isBusy ? (
                      <button
                        type="button"
                        onClick={() => void handleCancel(j)}
                        title="Arrêter la synchronisation en cours"
                        className="inline-flex items-center gap-1.5 rounded-xl bg-rose-500/15 px-3 py-1.5 text-xs font-medium text-rose-300 transition hover:bg-rose-500/25"
                      >
                        <Square className="h-3 w-3 fill-current" />
                        Arrêter
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={() => void handleRun(j)}
                        title="Synchroniser maintenant"
                        className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500/15 px-3 py-1.5 text-xs font-medium text-sky-300 transition hover:bg-sky-500/25"
                      >
                        <RefreshCw className="h-3.5 w-3.5" />
                        Synchroniser
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => void openHistory(j)}
                      title="Historique"
                      className="rounded-xl p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
                    >
                      <History className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      onClick={() => void handleToggle(j)}
                      title={j.enabled ? 'Mettre en pause' : 'Activer'}
                      className="rounded-xl p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
                    >
                      {j.enabled ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
                    </button>
                    <button
                      type="button"
                      onClick={() => openEdit(j)}
                      title="Modifier"
                      className="rounded-xl p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
                    >
                      <Edit3 className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      onClick={() => void handleDelete(j)}
                      title="Supprimer"
                      className="rounded-xl p-2 text-slate-400 transition hover:bg-rose-500/15 hover:text-rose-300"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>

                {/* Panneau de progression temps réel */}
                {isBusy && (() => {
                  const p = j.progress;
                  const isScanning = !p || p.phase === 'scanning';
                  const hasBytes = !!p && p.bytesTotal > 0;
                  const hasFiles = !!p && p.filesTotal > 0;
                  const rawPct = hasBytes
                    ? (p.bytesDone / p.bytesTotal) * 100
                    : hasFiles
                      ? (p.filesDone / p.filesTotal) * 100
                      : 0;
                  const pct = Math.min(100, Math.max(0, Math.round(rawPct)));
                  const remaining = p && hasBytes ? Math.max(0, p.bytesTotal - p.bytesDone) : 0;
                  const eta = p ? formatEta(remaining, p.bytesPerSec) : '';
                  const actionLabel = isScanning
                    ? 'Analyse des fichiers…'
                    : p.action === 'download'
                      ? 'Téléchargement'
                      : p.action === 'delete'
                        ? 'Nettoyage'
                        : 'Envoi';
                  return (
                    <div className="mt-3.5 rounded-xl border border-sky-500/25 bg-slate-950/65 p-3 shadow-inner">
                      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
                        <div className="flex items-center gap-2">
                          <span className="relative flex h-2.5 w-2.5">
                            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-sky-400 opacity-75" />
                            <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-sky-400" />
                          </span>
                          <span className="font-semibold text-sky-300">{actionLabel}</span>
                          {p && p.bytesPerSec > 0 && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2 py-0.5 font-mono text-[11px] font-medium text-cyan-300">
                              <Gauge className="h-3 w-3" />
                              {formatBytes(p.bytesPerSec)}/s
                            </span>
                          )}
                          {eta && (
                            <span className="rounded-full bg-slate-800/90 px-2 py-0.5 font-mono text-[11px] text-slate-300">
                              {eta}
                            </span>
                          )}
                        </div>
                        <div className="flex items-center gap-2.5 font-mono text-[11px]">
                          {p && hasBytes && (
                            <span className="text-slate-300">
                              {formatBytes(Math.min(p.bytesDone, p.bytesTotal))} / {formatBytes(p.bytesTotal)}
                            </span>
                          )}
                          {p && hasFiles && (
                            <span className="text-slate-400">
                              {Math.min(p.filesDone, p.filesTotal)}/{p.filesTotal} fichier{p.filesTotal > 1 ? 's' : ''}
                            </span>
                          )}
                          {!isScanning && (hasBytes || hasFiles) && (
                            <span className="font-bold text-white tabular-nums">{pct} %</span>
                          )}
                        </div>
                      </div>

                      {/* Barre de progression dégradée */}
                      <div className="relative h-2 w-full overflow-hidden rounded-full bg-slate-800/90">
                        {isScanning || (!hasBytes && !hasFiles) ? (
                          <div className="h-full w-2/5 animate-pulse rounded-full bg-gradient-to-r from-sky-500 via-cyan-400 to-indigo-400" />
                        ) : (
                          <div
                            className="h-full rounded-full bg-gradient-to-r from-sky-500 via-cyan-400 to-indigo-400 shadow-[0_0_12px_rgba(56,189,248,0.45)] transition-all duration-500 ease-out"
                            style={{ width: `${Math.max(2, pct)}%` }}
                          />
                        )}
                      </div>

                      {/* Fichier en cours & compteurs */}
                      <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-400">
                        <div className="flex min-w-0 items-center gap-1.5">
                          <FileIcon className="h-3 w-3 shrink-0 text-slate-500" />
                          <span className="truncate font-mono text-slate-300">
                            {p?.currentFile || (isScanning ? 'Comparaison local / distant…' : 'Finalisation…')}
                          </span>
                        </div>
                        {p && (
                          <div className="flex shrink-0 items-center gap-2 font-mono text-[11px]">
                            <span className="text-sky-300">↑{p.uploaded}</span>
                            <span className="text-indigo-300">↓{p.downloaded}</span>
                            {p.deleted > 0 && <span className="text-rose-300">−{p.deleted}</span>}
                            {p.skipped > 0 && <span className="text-slate-500">={p.skipped}</span>}
                          </div>
                        )}
                      </div>
                    </div>
                  );
                })()}
              </div>
            );
          })}
        </div>
      )}

      {/* Modale Création / Édition */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm">
          <form
            onSubmit={handleSave}
            className="cloud-panel max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-2xl border border-slate-800 p-5 shadow-2xl space-y-4"
          >
            <div className="flex items-center justify-between border-b border-slate-800 pb-3">
              <h2 className="text-sm font-semibold text-white">
                {editing ? 'Modifier la synchronisation' : 'Nouvelle synchronisation'}
              </h2>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="space-y-3 text-xs">
              <div>
                <label className="mb-1 block text-slate-300">Nom de la tâche</label>
                <input
                  type="text"
                  required
                  placeholder="Ex. Sauvegarde chiffrée S3"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                />
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-slate-300">Dossier local FlexyCloud</label>
                  <select
                    value={localFolderId}
                    onChange={(e) => setLocalFolderId(e.target.value)}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                  >
                    <option value="">Mes fichiers (racine)</option>
                    {folderPaths.map((f) => (
                      <option key={f.id} value={f.id}>
                        {f.path}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="mb-1 block text-slate-300">Stockage cible</label>
                  <select
                    required
                    value={targetComposite}
                    onChange={(e) => setTargetComposite(e.target.value)}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                  >
                    {allTargets.map((t) => (
                      <option key={t.key} value={t.key}>
                        {t.label}
                        {t.readOnly ? ' (lecture seule)' : ''}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div>
                <label className="mb-1 block text-slate-300">Sous-dossier sur la cible (optionnel)</label>
                <input
                  type="text"
                  placeholder="Ex. backups/documents"
                  value={targetPath}
                  onChange={(e) => setTargetPath(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-white focus:border-sky-500 focus:outline-none"
                />
              </div>

              {/* Sens */}
              <div>
                <label className="mb-1.5 block text-slate-300">Sens de synchronisation</label>
                <div className="grid grid-cols-3 gap-2">
                  {[
                    { id: 'push', label: 'Local → Distant', desc: 'Sauvegarde' },
                    { id: 'pull', label: 'Distant → Local', desc: 'Import' },
                    { id: 'bi', label: 'Bidirectionnelle', desc: 'Deux sens' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setDirection(opt.id as 'push' | 'pull' | 'bi')}
                      className={`rounded-xl border px-2.5 py-2 text-left transition ${
                        direction === opt.id
                          ? 'border-sky-500 bg-sky-500/15 text-white'
                          : 'border-slate-800 bg-slate-950/60 text-slate-400 hover:border-slate-700'
                      }`}
                    >
                      <div className="font-medium">{opt.label}</div>
                      <div className="text-[10px] opacity-75">{opt.desc}</div>
                    </button>
                  ))}
                </div>
              </div>

              {direction !== 'bi' ? (
                <label className="flex items-center gap-2 text-slate-300">
                  <input
                    type="checkbox"
                    checked={deleteMirror}
                    onChange={(e) => setDeleteMirror(e.target.checked)}
                    className="rounded border-slate-700"
                  />
                  Mode miroir strict (répercuter les suppressions sur la destination)
                </label>
              ) : (
                <div>
                  <label className="mb-1 block text-slate-300">En cas de conflit (modifié des deux côtés)</label>
                  <select
                    value={conflictPolicy}
                    onChange={(e) => setConflictPolicy(e.target.value as SyncJob['conflictPolicy'])}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                  >
                    <option value="keep_both">Conserver les deux fichiers (copie de conflit)</option>
                    <option value="newest">Garder le plus récent</option>
                    <option value="local">Priorité au fichier local</option>
                    <option value="remote">Priorité au fichier distant</option>
                  </select>
                </div>
              )}

              {/* Chiffrement */}
              <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
                <div className="flex items-center gap-1.5 font-medium text-violet-300">
                  <Shield className="h-4 w-4" />
                  Chiffrement bout en bout (AES-256-GCM + Argon2id)
                </div>
                <div className="grid grid-cols-3 gap-2">
                  {[
                    { id: 'none', label: 'Aucun', desc: 'En clair' },
                    { id: 'content', label: 'Contenu (.fxc)', desc: 'Noms lisibles' },
                    { id: 'full', label: 'Intégral', desc: 'Contenu + noms' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setEncryptMode(opt.id as 'none' | 'content' | 'full')}
                      className={`rounded-xl border px-2.5 py-2 text-left transition ${
                        encryptMode === opt.id
                          ? 'border-violet-500 bg-violet-500/15 text-white'
                          : 'border-slate-800 bg-slate-950/60 text-slate-400 hover:border-slate-700'
                      }`}
                    >
                      <div className="font-medium">{opt.label}</div>
                      <div className="text-[10px] opacity-75">{opt.desc}</div>
                    </button>
                  ))}
                </div>
                {encryptMode !== 'none' && (
                  <div className="pt-1">
                    <label className="mb-1 block text-slate-300">
                      Mot de passe de chiffrement {editing?.hasEncryptKey ? '(laisser vide pour conserver l’actuel)' : ''}
                    </label>
                    <div className="flex gap-2">
                      <input
                        type="password"
                        required={!editing?.hasEncryptKey}
                        minLength={6}
                        placeholder={editing?.hasEncryptKey ? '••••••••••••' : 'Mot de passe fort…'}
                        value={encryptPassword}
                        onChange={(e) => setEncryptPassword(e.target.value)}
                        className="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-white focus:border-violet-500 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setEncryptPassword(randomPassword())}
                        title="Générer un mot de passe fort"
                        className="inline-flex items-center gap-1 rounded-xl border border-slate-700 px-2.5 py-2 text-slate-300 hover:bg-slate-800"
                      >
                        <KeyRound className="h-3.5 w-3.5" />
                        Générer
                      </button>
                    </div>
                  </div>
                )}
              </div>

              {/* Planification */}
              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-slate-300">Planification</label>
                  <select
                    value={scheduleMinutes}
                    onChange={(e) => setScheduleMinutes(Number(e.target.value))}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                  >
                    {SCHEDULES.map((s) => (
                      <option key={s.value} value={s.value}>
                        {s.label}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="flex items-end pb-2">
                  <label className="flex items-center gap-2 text-slate-300">
                    <input
                      type="checkbox"
                      checked={autoOnChange}
                      onChange={(e) => setAutoOnChange(e.target.checked)}
                      className="rounded border-slate-700"
                    />
                    Auto après modification
                  </label>
                </div>
              </div>

              {/* Règles d'exclusion */}
              <div>
                <div className="mb-1 flex flex-wrap items-center justify-between gap-1">
                  <label className="text-slate-300">Exclusions (motifs séparés par virgule ou ligne)</label>
                  <div className="flex flex-wrap gap-1">
                    {['*.tmp', '.DS_Store', 'node_modules', '@eaDir', 'Thumbs.db'].map((preset) => (
                      <button
                        key={preset}
                        type="button"
                        onClick={() => {
                          const list = excludePatterns
                            .split(/[\n,;]+/)
                            .map((s) => s.trim())
                            .filter(Boolean);
                          if (!list.includes(preset)) {
                            setExcludePatterns([...list, preset].join(', '));
                          }
                        }}
                        className="rounded-md bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-slate-300 hover:bg-slate-700 hover:text-white"
                      >
                        +{preset}
                      </button>
                    ))}
                  </div>
                </div>
                <textarea
                  rows={2}
                  placeholder="Ex. *.tmp, .DS_Store, node_modules, @eaDir"
                  value={excludePatterns}
                  onChange={(e) => setExcludePatterns(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>

            <div className="flex justify-end gap-2 border-t border-slate-800 pt-3">
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={saving}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {saving ? 'Enregistrement…' : editing ? 'Enregistrer' : 'Créer'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modale Historique */}
      {historyJob && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm">
          <div className="cloud-panel max-h-[85vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-slate-800 p-5 shadow-2xl space-y-3">
            <div className="flex items-center justify-between border-b border-slate-800 pb-3">
              <div>
                <h2 className="text-sm font-semibold text-white">Historique · {historyJob.name}</h2>
                <p className="text-[11px] text-slate-400">30 dernières exécutions</p>
              </div>
              <button
                type="button"
                onClick={() => setHistoryJob(null)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            {runsLoading ? (
              <div className="py-8 text-center text-xs text-slate-400">Chargement…</div>
            ) : runs.length === 0 ? (
              <div className="py-8 text-center text-xs text-slate-400">Aucune exécution enregistrée.</div>
            ) : (
              <div className="divide-y divide-slate-800/80 text-xs">
                {runs.map((r) => (
                  <div key={r.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                    <div className="space-y-0.5">
                      <div className="flex items-center gap-2">
                        <span
                          className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                            r.status === 'ok'
                              ? 'bg-emerald-500/15 text-emerald-300'
                              : r.status === 'error'
                                ? 'bg-rose-500/15 text-rose-300'
                                : 'bg-sky-500/15 text-sky-300'
                          }`}
                        >
                          {r.status === 'ok' ? 'Succès' : r.status === 'error' ? 'Erreur' : 'En cours'}
                        </span>
                        <span className="text-slate-300">{fmtDate(r.startedAt)}</span>
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">
                          {r.trigger === 'manual' ? 'Manuel' : r.trigger === 'auto' ? 'Auto' : 'Planifié'}
                        </span>
                      </div>
                      {r.errorMsg && <div className="text-[11px] text-rose-300">{r.errorMsg}</div>}
                    </div>
                    <div className="flex items-center gap-3 font-mono text-[11px] text-slate-400">
                      <span>↑{r.uploaded}</span>
                      <span>↓{r.downloaded}</span>
                      {r.deleted > 0 && <span>−{r.deleted}</span>}
                      {r.conflicts > 0 && <span className="text-amber-300">!{r.conflicts}</span>}
                      <span>{formatBytes(r.bytesTransferred)}</span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
