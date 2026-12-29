import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertCircle,
  AlertTriangle,
  ArrowDown,
  ArrowLeftRight,
  ArrowUp,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  Cloud,
  Database,
  Edit3,
  Eye,
  File as FileIcon,
  Folder,
  FolderOpen,
  Gauge,
  History,
  KeyRound,
  Layers,
  Loader2,
  Lock,
  Pause,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Server,
  Shield,
  ShieldAlert,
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
  SyncActionDetail,
  SyncDryRunResult,
  SyncJob,
  SyncJobInput,
  SyncRun,
  WebDAVMountSummary,
} from '../api/client';
import { formatBytes } from '../utils/format';
import { SyncVaultBrowserModal } from './SyncVaultBrowserModal';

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
  failed?: number;
  bytesTransferred?: number;
}

const SCHEDULES = [
  { value: 0, label: 'Manuel uniquement' },
  { value: 15, label: 'Toutes les 15 min' },
  { value: 60, label: 'Toutes les heures' },
  { value: 360, label: 'Toutes les 6 heures' },
  { value: 1440, label: 'Tous les jours' },
];

const BANDWIDTH_OPTIONS = [
  { value: 0, label: 'Illimitée' },
  { value: 1024, label: '1 Mo/s' },
  { value: 2048, label: '2 Mo/s' },
  { value: 5120, label: '5 Mo/s' },
  { value: 10240, label: '10 Mo/s' },
  { value: 25600, label: '25 Mo/s' },
];

const GUARD_OPTIONS = [
  { value: 30, label: '30 % (recommandé)' },
  { value: 15, label: '15 % (strict)' },
  { value: 50, label: '50 % (souple)' },
  { value: 0, label: 'Désactivé' },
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

function fmtNextRun(ts: number | null | undefined): string {
  if (!ts) return '';
  const diffSec = ts - Math.floor(Date.now() / 1000);
  if (diffSec <= 60) return 'imminente';
  const min = Math.round(diffSec / 60);
  if (min < 60) return `dans ${min} min`;
  const hrs = Math.floor(min / 60);
  const remMin = min % 60;
  if (hrs < 24) return remMin > 0 ? `dans ${hrs} h ${remMin} min` : `dans ${hrs} h`;
  return new Date(ts * 1000).toLocaleString('fr-FR', {
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function fmtDuration(start: number, end: number | null): string {
  if (!end || end < start) return '';
  const s = end - start;
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  const rs = s % 60;
  return rs > 0 ? `${m} min ${rs} s` : `${m} min`;
}

function parseSummary(raw: string): ParsedSummary | null {
  if (!raw) return null;
  try {
    return JSON.parse(raw) as ParsedSummary;
  } catch {
    return null;
  }
}

function parseDetails(raw?: string): SyncActionDetail[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? (parsed as SyncActionDetail[]) : [];
  } catch {
    return [];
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

function formatBandwidth(kbps?: number): string {
  if (!kbps || kbps <= 0) return '';
  if (kbps >= 1024) return `${Math.round((kbps / 1024) * 10) / 10} Mo/s`;
  return `${kbps} Ko/s`;
}

function randomPassword(len = 24): string {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%&*';
  const arr = new Uint8Array(len);
  crypto.getRandomValues(arr);
  return Array.from(arr, (b) => chars[b % chars.length]).join('');
}

function actionBadge(action: SyncActionDetail['action']) {
  switch (action) {
    case 'upload':
      return { label: 'Envoi', cls: 'bg-sky-500/15 text-sky-300 border-sky-500/25' };
    case 'download':
      return { label: 'Téléch.', cls: 'bg-indigo-500/15 text-indigo-300 border-indigo-500/25' };
    case 'delete_local':
      return { label: 'Corbeille', cls: 'bg-amber-500/15 text-amber-300 border-amber-500/25' };
    case 'delete_remote':
      return { label: 'Suppr. dist.', cls: 'bg-rose-500/15 text-rose-300 border-rose-500/25' };
    case 'conflict_keep_both':
      return { label: 'Conflit', cls: 'bg-violet-500/15 text-violet-300 border-violet-500/25' };
    case 'error':
      return { label: 'Erreur', cls: 'bg-rose-500/20 text-rose-200 border-rose-500/40' };
  }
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
  const [runningAll, setRunningAll] = useState(false);

  // Modale création / édition
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<SyncJob | null>(null);

  // Modale historique
  const [historyJob, setHistoryJob] = useState<SyncJob | null>(null);
  const [runs, setRuns] = useState<SyncRun[]>([]);
  const [runsLoading, setRunsLoading] = useState(false);
  const [expandedRunId, setExpandedRunId] = useState<string | null>(null);

  // Modale simulation (Dry-run)
  const [dryRunJob, setDryRunJob] = useState<SyncJob | null>(null);
  const [dryRunLoading, setDryRunLoading] = useState(false);
  const [dryRunResult, setDryRunResult] = useState<SyncDryRunResult | null>(null);
  const [dryRunFilter, setDryRunFilter] = useState<'all' | 'upload' | 'download' | 'delete' | 'conflict'>('all');

  // Modale explorateur distant déchiffré
  const [browseJob, setBrowseJob] = useState<SyncJob | null>(null);

  // Explorateur de dossier distant dans la modale d'édition
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pickerPath, setPickerPath] = useState('');
  const [pickerDirs, setPickerDirs] = useState<string[]>([]);
  const [pickerLoading, setPickerLoading] = useState(false);
  const [pickerError, setPickerError] = useState('');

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
  const [scheduleTime, setScheduleTime] = useState('03:00');
  const [autoOnChange, setAutoOnChange] = useState(true);
  const [excludePatterns, setExcludePatterns] = useState('');
  const [bandwidthLimitKbps, setBandwidthLimitKbps] = useState(0);
  const [concurrency, setConcurrency] = useState(3);
  const [maxDeletePct, setMaxDeletePct] = useState(30);
  const [continueOnError, setContinueOnError] = useState(true);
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

  const stats = useMemo(() => {
    const active = jobs.filter((j) => j.enabled).length;
    const running = jobs.filter((j) => j.running || j.lastStatus === 'running').length;
    const alerts = jobs.filter(
      (j) => j.lastStatus === 'error' || j.lastStatus === 'partial' || j.lastStatus === 'guard_blocked',
    ).length;
    const encrypted = jobs.filter((j) => j.encryptMode !== 'none').length;
    return { active, running, alerts, encrypted };
  }, [jobs]);

  const loadRemoteDirs = useCallback(async (composite: string, relPath: string) => {
    const [tType, tId] = composite.split(':');
    if (!tType || !tId) return;
    setPickerLoading(true);
    setPickerError('');
    try {
      const clean = relPath.replace(/^\/+|\/+$/g, '');
      let dirs: string[] = [];
      if (tType === 's3') {
        const res = await api.s3List(tId, clean ? `${clean}/` : '');
        dirs = (res.folders || []).map((f) => f.name);
      } else if (tType === 'sftp') {
        const res = await api.sftpList(tId, clean);
        dirs = (res.entries || []).filter((e) => e.isDir).map((e) => e.name);
      } else if (tType === 'webdav') {
        const res = await api.webdavList(tId, clean);
        dirs = (res.entries || []).filter((e) => e.isDir).map((e) => e.name);
      }
      setPickerDirs(dirs.sort((a, b) => a.localeCompare(b, 'fr')));
      setPickerPath(clean);
    } catch (err) {
      setPickerError(err instanceof Error ? err.message : 'Lecture du montage distant impossible');
      setPickerDirs([]);
    } finally {
      setPickerLoading(false);
    }
  }, []);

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
    setScheduleTime('03:00');
    setAutoOnChange(true);
    setExcludePatterns('');
    setBandwidthLimitKbps(0);
    setConcurrency(3);
    setMaxDeletePct(30);
    setContinueOnError(true);
    setPickerOpen(false);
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
    setScheduleTime(j.scheduleTime || '03:00');
    setAutoOnChange(j.autoOnChange);
    setExcludePatterns(j.excludePatterns || '');
    setBandwidthLimitKbps(j.bandwidthLimitKbps || 0);
    setConcurrency(j.concurrency || 3);
    setMaxDeletePct(j.maxDeletePct ?? 30);
    setContinueOnError(j.continueOnError !== false);
    setPickerOpen(false);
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
        scheduleTime: scheduleMinutes === 1440 ? scheduleTime.trim() : '',
        autoOnChange,
        excludePatterns: excludePatterns.trim(),
        bandwidthLimitKbps,
        concurrency,
        maxDeletePct,
        continueOnError,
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

  const handleRun = async (j: SyncJob, forceDeleteGuard = false) => {
    try {
      await api.runSyncJob(j.id, forceDeleteGuard);
      onNotify(
        'ok',
        forceDeleteGuard
          ? `Synchronisation « ${j.name} » lancée (garde-fou ignoré pour cette exécution).`
          : `Synchronisation « ${j.name} » lancée.`,
      );
      setDryRunJob(null);
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Lancement impossible');
    }
  };

  const handleRunAll = async () => {
    setRunningAll(true);
    try {
      const res = await api.runAllSyncJobs();
      if (res.started > 0) {
        onNotify('ok', `${res.started} synchronisation${res.started > 1 ? 's' : ''} lancée${res.started > 1 ? 's' : ''}.`);
      } else {
        onNotify('ok', 'Aucune tâche disponible à lancer.');
      }
      await loadJobs(true);
    } catch (err) {
      onApiError(err, 'Lancement global impossible');
    } finally {
      setRunningAll(false);
    }
  };

  const handleDryRun = async (j: SyncJob) => {
    setDryRunJob(j);
    setDryRunResult(null);
    setDryRunFilter('all');
    setDryRunLoading(true);
    try {
      const res = await api.dryRunSyncJob(j.id);
      setDryRunResult(res);
    } catch (err) {
      onApiError(err, 'Simulation impossible');
      setDryRunJob(null);
    } finally {
      setDryRunLoading(false);
    }
  };

  const handleResetState = async (j: SyncJob) => {
    if (
      !window.confirm(
        `Réinitialiser l’index de synchronisation de « ${j.name} » ? La prochaine exécution comparera tous les fichiers depuis zéro (aucun fichier n’est supprimé maintenant).`,
      )
    ) {
      return;
    }
    try {
      await api.resetSyncJobState(j.id);
      onNotify('ok', `Index de « ${j.name} » réinitialisé.`);
    } catch (err) {
      onApiError(err, 'Réinitialisation impossible');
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
    setExpandedRunId(null);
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

  const filteredDryRunItems = useMemo(() => {
    if (!dryRunResult) return [];
    if (dryRunFilter === 'all') return dryRunResult.items;
    if (dryRunFilter === 'delete') {
      return dryRunResult.items.filter(
        (i) => i.action === 'delete_local' || i.action === 'delete_remote',
      );
    }
    if (dryRunFilter === 'conflict') {
      return dryRunResult.items.filter((i) => i.action === 'conflict_keep_both');
    }
    return dryRunResult.items.filter((i) => i.action === dryRunFilter);
  }, [dryRunResult, dryRunFilter]);

  const targetIcon = (t: string) =>
    t === 's3' ? (
      <Database className="h-3.5 w-3.5 shrink-0 text-cyan-400" />
    ) : t === 'sftp' ? (
      <Server className="h-3.5 w-3.5 shrink-0 text-indigo-400" />
    ) : (
      <Cloud className="h-3.5 w-3.5 shrink-0 text-teal-400" />
    );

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

  const deleteMirrorLabel =
    direction === 'push'
      ? 'Supprimer les fichiers distants absents du local (mode miroir)'
      : direction === 'pull'
        ? 'Mettre en corbeille les fichiers locaux absents du distant'
        : 'Propager les suppressions d’un côté vers l’autre';

  return (
    <div className="space-y-5">
      {/* En-tête moderne */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="flex items-center gap-2 text-lg font-semibold text-white">
            <RefreshCw className="h-5 w-5 text-sky-400" />
            Synchronisations
          </h1>
          <p className="text-xs text-slate-400">
            Synchronisez vos dossiers vers S3, SFTP ou WebDAV avec aperçu avant action, chiffrement AES-256-GCM et transferts parallèles.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {jobs.some((j) => j.enabled && !j.running) && (
            <button
              type="button"
              onClick={handleRunAll}
              disabled={runningAll}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-900/70 px-3 py-2 text-xs font-medium text-slate-200 transition hover:border-sky-500/40 hover:bg-slate-800 hover:text-white disabled:opacity-50"
            >
              {runningAll ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin text-sky-400" />
              ) : (
                <Play className="h-3.5 w-3.5 text-sky-400" />
              )}
              <span>Tout synchroniser</span>
            </button>
          )}
          <button
            type="button"
            onClick={openCreate}
            disabled={allTargets.length === 0}
            className="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 shadow-xs transition hover:bg-sky-400 disabled:cursor-not-allowed disabled:opacity-50"
          >
            <Plus className="h-4 w-4" />
            Nouvelle synchronisation
          </button>
        </div>
      </div>

      {/* Synthèse rapide */}
      {jobs.length > 0 && (
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
          <div className="cloud-panel rounded-xl border border-slate-800/80 px-3.5 py-2.5">
            <div className="text-[10px] font-medium tracking-wider text-slate-500 uppercase">
              Tâches actives
            </div>
            <div className="mt-0.5 flex items-baseline gap-1.5">
              <span className="text-lg font-semibold text-white">{stats.active}</span>
              <span className="text-[11px] text-slate-500">/ {jobs.length}</span>
            </div>
          </div>
          <div className="cloud-panel rounded-xl border border-slate-800/80 px-3.5 py-2.5">
            <div className="text-[10px] font-medium tracking-wider text-slate-500 uppercase">
              En cours
            </div>
            <div className="mt-0.5 flex items-center gap-1.5">
              <span className={`text-lg font-semibold ${stats.running > 0 ? 'text-sky-400' : 'text-white'}`}>
                {stats.running}
              </span>
              {stats.running > 0 && <RefreshCw className="h-3.5 w-3.5 animate-spin text-sky-400" />}
            </div>
          </div>
          <div className="cloud-panel rounded-xl border border-slate-800/80 px-3.5 py-2.5">
            <div className="text-[10px] font-medium tracking-wider text-slate-500 uppercase">
              Alertes
            </div>
            <div className="mt-0.5 flex items-center gap-1.5">
              <span className={`text-lg font-semibold ${stats.alerts > 0 ? 'text-amber-300' : 'text-emerald-300'}`}>
                {stats.alerts}
              </span>
              <span className="text-[11px] text-slate-500">
                {stats.alerts > 0 ? 'à vérifier' : 'tout est sain'}
              </span>
            </div>
          </div>
          <div className="cloud-panel rounded-xl border border-slate-800/80 px-3.5 py-2.5">
            <div className="text-[10px] font-medium tracking-wider text-slate-500 uppercase">
              Chiffrement E2E
            </div>
            <div className="mt-0.5 flex items-center gap-1.5">
              <span className="text-lg font-semibold text-violet-300">{stats.encrypted}</span>
              <span className="text-[11px] text-slate-500">AES-256</span>
            </div>
          </div>
        </div>
      )}

      {allTargets.length === 0 && (
        <div className="cloud-panel rounded-2xl border border-amber-500/30 bg-amber-500/10 p-4 text-xs text-amber-200">
          Aucun stockage externe (S3, SFTP ou WebDAV) n&apos;est encore configuré. Ajoutez-en un dans{' '}
          <strong>Paramètres → Stockages externes</strong> pour créer une synchronisation.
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
            Sauvegardez ou synchronisez automatiquement n&apos;importe quel dossier vers vos stockages S3, SFTP ou WebDAV avec chiffrement de bout en bout, aperçu avant exécution et garde-fou anti-suppression.
          </p>
        </div>
      ) : (
        <div className="grid gap-4">
          {jobs.map((j) => {
            const sum = parseSummary(j.lastSummary);
            const isBusy = j.running || j.lastStatus === 'running';
            const nextStr = fmtNextRun(j.nextRunAt);
            const bwStr = formatBandwidth(j.bandwidthLimitKbps);
            const statusBorder =
              j.lastStatus === 'guard_blocked'
                ? 'border-amber-500/40'
                : j.lastStatus === 'error'
                  ? 'border-rose-500/35'
                  : j.lastStatus === 'partial'
                    ? 'border-amber-500/30'
                    : isBusy
                      ? 'border-sky-500/45'
                      : 'border-slate-800/80';

            return (
              <div
                key={j.id}
                className={`cloud-panel rounded-2xl border p-4 transition ${statusBorder} ${
                  j.enabled ? '' : 'opacity-65'
                }`}
              >
                <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-start">
                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-sm font-semibold text-white">{j.name}</span>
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

                    {/* Trajet source <-> cible */}
                    <div className="flex flex-wrap items-center gap-1.5 text-xs text-slate-300">
                      <span className="inline-flex max-w-full items-center gap-1.5 rounded-lg bg-slate-900/75 px-2.5 py-1 font-mono text-[11px]">
                        <Folder className="h-3.5 w-3.5 shrink-0 text-sky-400" />
                        <span className="truncate">{j.localFolderName}</span>
                      </span>
                      <span className="px-0.5 text-slate-500">
                        {j.direction === 'bi' ? '↔' : j.direction === 'pull' ? '←' : '→'}
                      </span>
                      <span className="inline-flex max-w-full items-center gap-1.5 rounded-lg bg-slate-900/75 px-2.5 py-1 font-mono text-[11px]">
                        {targetIcon(j.targetType)}
                        <span className="truncate">
                          {j.targetMountName}
                          {j.targetPath ? `/${j.targetPath}` : ''}
                        </span>
                      </span>
                    </div>

                    {/* Métadonnées planification, perf et statut */}
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 pt-0.5 text-[11px] text-slate-400">
                      <span className="inline-flex items-center gap-1">
                        <Clock className="h-3 w-3 text-slate-500" />
                        {j.scheduleMinutes === 1440 && j.scheduleTime
                          ? `Tous les jours à ${j.scheduleTime}`
                          : SCHEDULES.find((s) => s.value === j.scheduleMinutes)?.label ||
                            `Toutes les ${j.scheduleMinutes} min`}
                      </span>
                      {nextStr && !isBusy && (
                        <span className="text-sky-400/90">Prochaine : {nextStr}</span>
                      )}
                      {(j.concurrency ?? 3) > 1 && (
                        <span className="inline-flex items-center gap-1 text-slate-400">
                          <Layers className="h-3 w-3 text-slate-500" />
                          {j.concurrency}× parallèle
                        </span>
                      )}
                      {bwStr && (
                        <span className="inline-flex items-center gap-1 text-slate-400">
                          <Gauge className="h-3 w-3 text-slate-500" />
                          Max {bwStr}
                        </span>
                      )}
                      {j.deleteMirror && (j.maxDeletePct ?? 30) > 0 && (
                        <span className="inline-flex items-center gap-1 text-slate-400">
                          <Shield className="h-3 w-3 text-emerald-400/80" />
                          Garde-fou {j.maxDeletePct ?? 30} %
                        </span>
                      )}
                    </div>

                    {/* Dernier résultat */}
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-slate-400">
                      <span>Dernière : {fmtDate(j.lastRunAt)}</span>
                      {isBusy ? (
                        <span className="inline-flex items-center gap-1 text-sky-300">
                          <RefreshCw className="h-3 w-3 animate-spin" /> Synchronisation en cours…
                        </span>
                      ) : j.lastStatus === 'ok' ? (
                        <span className="inline-flex items-center gap-1 text-emerald-300">
                          <CheckCircle2 className="h-3.5 w-3.5" />
                          OK
                          {sum && (
                            <span className="text-slate-400">
                              {' '}
                              (↑{sum.uploaded || 0} ↓{sum.downloaded || 0}
                              {sum.deleted ? ` 🗑${sum.deleted}` : ''}
                              {sum.conflicts ? ` ⚠${sum.conflicts}` : ''}
                              {sum.bytesTransferred ? ` · ${formatBytes(sum.bytesTransferred)}` : ''})
                            </span>
                          )}
                        </span>
                      ) : j.lastStatus === 'partial' ? (
                        <span className="inline-flex items-center gap-1 text-amber-300">
                          <AlertTriangle className="h-3.5 w-3.5" />
                          Partiel ({sum?.failed || 0} erreur{(sum?.failed || 0) > 1 ? 's' : ''})
                        </span>
                      ) : j.lastStatus === 'guard_blocked' ? (
                        <span className="inline-flex items-center gap-1 text-amber-300">
                          <ShieldAlert className="h-3.5 w-3.5" />
                          Bloquée par le garde-fou anti-suppression
                        </span>
                      ) : j.lastStatus === 'error' ? (
                        <span className="inline-flex items-center gap-1 text-rose-300">
                          <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                          <span className="truncate">{j.lastError || 'Erreur'}</span>
                        </span>
                      ) : null}
                    </div>
                  </div>

                  {/* Actions de la carte */}
                  <div className="flex flex-wrap items-center gap-1.5 sm:shrink-0">
                    {isBusy ? (
                      <button
                        type="button"
                        onClick={() => handleCancel(j)}
                        title="Arrêter la synchronisation en cours"
                        className="inline-flex items-center gap-1.5 rounded-xl border border-rose-500/40 bg-rose-500/15 px-3 py-1.5 text-xs font-medium text-rose-300 transition hover:bg-rose-500/25"
                      >
                        <Square className="h-3 w-3 fill-current" />
                        Arrêter
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={() => handleRun(j)}
                        title="Lancer maintenant"
                        className="inline-flex items-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 py-1.5 text-xs font-medium text-sky-300 transition hover:bg-sky-500/25"
                      >
                        <Play className="h-3.5 w-3.5" />
                        Lancer
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => setBrowseJob(j)}
                      title={
                        j.encryptMode !== 'none'
                          ? 'Explorer les fichiers déchiffrés à la volée'
                          : 'Explorer les fichiers distants de cette synchro'
                      }
                      className="inline-flex items-center gap-1.5 rounded-xl border border-violet-500/35 bg-violet-500/12 px-2.5 py-1.5 text-xs font-medium text-violet-200 transition hover:bg-violet-500/22"
                    >
                      <FolderOpen className="h-3.5 w-3.5 text-violet-300" />
                      <span className="hidden sm:inline">Explorer</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => handleDryRun(j)}
                      disabled={isBusy}
                      title="Simuler (aperçu avant action)"
                      className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-900/60 px-2.5 py-1.5 text-xs font-medium text-slate-300 transition hover:border-sky-500/40 hover:bg-slate-800 hover:text-white disabled:opacity-40"
                    >
                      <Eye className="h-3.5 w-3.5 text-sky-400" />
                      <span className="hidden sm:inline">Aperçu</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => openHistory(j)}
                      title="Historique détaillé"
                      className="rounded-xl border border-slate-700/80 bg-slate-900/60 p-1.5 text-slate-300 transition hover:bg-slate-800 hover:text-white"
                    >
                      <History className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      onClick={() => handleToggle(j)}
                      title={j.enabled ? 'Mettre en pause' : 'Activer'}
                      className="rounded-xl border border-slate-700/80 bg-slate-900/60 p-1.5 text-slate-300 transition hover:bg-slate-800 hover:text-white"
                    >
                      {j.enabled ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
                    </button>
                    <button
                      type="button"
                      onClick={() => openEdit(j)}
                      title="Modifier"
                      className="rounded-xl border border-slate-700/80 bg-slate-900/60 p-1.5 text-slate-300 transition hover:bg-slate-800 hover:text-white"
                    >
                      <Edit3 className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      onClick={() => handleResetState(j)}
                      disabled={isBusy}
                      title="Réinitialiser l’index (forcer une resynchronisation complète)"
                      className="rounded-xl border border-slate-700/80 bg-slate-900/60 p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-amber-300 disabled:opacity-40"
                    >
                      <RotateCcw className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => handleDelete(j)}
                      title="Supprimer"
                      className="rounded-xl border border-rose-500/20 bg-rose-500/10 p-1.5 text-rose-300 transition hover:bg-rose-500/20"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>

                {/* Bandeau alerte Garde-fou anti-suppression */}
                {!isBusy && j.lastStatus === 'guard_blocked' && (
                  <div className="mt-3 flex flex-col justify-between gap-3 rounded-xl border border-amber-500/35 bg-amber-500/10 p-3 text-xs text-amber-100 sm:flex-row sm:items-center">
                    <div className="flex items-start gap-2.5">
                      <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-amber-400" />
                      <div>
                        <div className="font-semibold text-amber-200">
                          Aucune suppression effectuée — Garde-fou activé
                        </div>
                        <p className="mt-0.5 text-[11px] text-amber-100/85">{j.lastError}</p>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <button
                        type="button"
                        onClick={() => handleDryRun(j)}
                        className="rounded-lg border border-amber-400/40 bg-slate-950/60 px-2.5 py-1.5 text-[11px] font-medium text-amber-200 transition hover:bg-slate-900"
                      >
                        Voir l’aperçu
                      </button>
                      <button
                        type="button"
                        onClick={() => handleRun(j, true)}
                        className="rounded-lg bg-amber-500 px-2.5 py-1.5 text-[11px] font-semibold text-slate-950 transition hover:bg-amber-400"
                      >
                        Forcer ce lancement
                      </button>
                    </div>
                  </div>
                )}

                {/* Barre de progression temps réel */}
                {isBusy && (() => {
                  const p = j.progress;
                  const scanning = !p || p.phase === 'scanning';
                  const pct =
                    !scanning && p.bytesTotal > 0
                      ? Math.min(100, Math.round((p.bytesDone / p.bytesTotal) * 100))
                      : !scanning && p.filesTotal > 0
                        ? Math.min(100, Math.round((p.filesDone / p.filesTotal) * 100))
                        : 0;
                  const eta =
                    !scanning && p.bytesTotal > p.bytesDone && p.bytesPerSec > 0
                      ? formatEta(p.bytesTotal - p.bytesDone, p.bytesPerSec)
                      : '';
                  const actLabel =
                    p?.action === 'upload'
                      ? 'Envoi'
                      : p?.action === 'download'
                        ? 'Téléchargement'
                        : p?.action === 'delete'
                          ? 'Suppression'
                          : 'Synchronisation';
                  return (
                    <div className="mt-3 space-y-2 rounded-xl border border-sky-500/25 bg-slate-950/65 p-3">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                        <span className="inline-flex items-center gap-1.5 font-medium text-sky-300">
                          <RefreshCw className="h-3 w-3 animate-spin" />
                          {scanning ? 'Analyse des fichiers locaux et distants…' : `${actLabel} en cours`}
                        </span>
                        {!scanning && (
                          <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-slate-300">
                            {p.bytesPerSec > 0 && (
                              <span className="inline-flex items-center gap-1 text-emerald-300">
                                <Gauge className="h-3 w-3" />
                                {formatBytes(p.bytesPerSec)}/s
                              </span>
                            )}
                            {eta && <span className="text-slate-400">Reste {eta}</span>}
                            <span className="font-semibold text-white">{pct}%</span>
                          </div>
                        )}
                      </div>

                      <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800/90">
                        {scanning ? (
                          <div className="h-full w-1/3 animate-pulse rounded-full bg-gradient-to-r from-sky-500/40 via-sky-400 to-sky-500/40" />
                        ) : (
                          <div
                            className="h-full rounded-full bg-gradient-to-r from-sky-500 via-cyan-400 to-indigo-400 shadow-[0_0_12px_rgba(56,189,248,0.45)] transition-all duration-300 ease-out"
                            style={{ width: `${Math.max(pct, p.filesTotal > 0 ? 3 : 100)}%` }}
                          />
                        )}
                      </div>

                      {!scanning && (
                        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-400">
                          <div className="flex min-w-0 items-center gap-1.5">
                            <FileIcon className="h-3 w-3 shrink-0 text-slate-500" />
                            <span className="truncate font-mono text-slate-300">
                              {p.currentFile || 'Finalisation…'}
                            </span>
                          </div>
                          <div className="flex shrink-0 items-center gap-3 font-mono">
                            <span>
                              {p.filesDone} / {p.filesTotal} fichier{p.filesTotal > 1 ? 's' : ''}
                            </span>
                            {p.bytesTotal > 0 && (
                              <span>
                                {formatBytes(Math.min(p.bytesDone, p.bytesTotal))} /{' '}
                                {formatBytes(p.bytesTotal)}
                              </span>
                            )}
                            {(p.failed || 0) > 0 && (
                              <span className="text-rose-300">✕ {p.failed}</span>
                            )}
                          </div>
                        </div>
                      )}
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
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-3 backdrop-blur-sm sm:p-4">
          <div className="cloud-panel flex max-h-[92vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-700/80 shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-800/80 px-5 py-4">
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

            <form onSubmit={handleSave} className="space-y-5 overflow-y-auto p-5 text-xs">
              {/* Bloc 1 : Source & Destination */}
              <div className="space-y-3">
                <div className="text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
                  1. Source &amp; Destination
                </div>
                <div>
                  <label className="mb-1 block font-medium text-slate-300">Nom de la tâche</label>
                  <input
                    type="text"
                    required
                    maxLength={80}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Ex. Sauvegarde Photos vers S3"
                    className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  <div>
                    <label className="mb-1 block font-medium text-slate-300">Dossier local FlexyCloud</label>
                    <select
                      value={localFolderId}
                      onChange={(e) => setLocalFolderId(e.target.value)}
                      className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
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
                    <label className="mb-1 block font-medium text-slate-300">Montage cible</label>
                    <select
                      value={targetComposite}
                      onChange={(e) => {
                        setTargetComposite(e.target.value);
                        setPickerOpen(false);
                      }}
                      className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                    >
                      {allTargets.map((t) => (
                        <option key={t.key} value={t.key}>
                          {t.label} {t.readOnly ? '(lecture seule)' : ''}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                {/* Sous-dossier distant + explorateur visuel */}
                <div>
                  <label className="mb-1 block font-medium text-slate-300">
                    Sous-dossier distant <span className="text-slate-500">(optionnel)</span>
                  </label>
                  <div className="flex gap-2">
                    <input
                      type="text"
                      value={targetPath}
                      onChange={(e) => setTargetPath(e.target.value)}
                      placeholder="Ex. sauvegardes/photos (vide = racine du montage)"
                      className="min-w-0 flex-1 rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 font-mono text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                    />
                    <button
                      type="button"
                      disabled={!targetComposite}
                      onClick={() => {
                        if (pickerOpen) {
                          setPickerOpen(false);
                        } else {
                          setPickerOpen(true);
                          void loadRemoteDirs(targetComposite, targetPath);
                        }
                      }}
                      className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-900 px-3 py-2 font-medium text-slate-200 transition hover:border-sky-500/40 hover:bg-slate-800 disabled:opacity-40"
                    >
                      <FolderOpen className="h-3.5 w-3.5 text-sky-400" />
                      <span>Parcourir</span>
                    </button>
                  </div>

                  {pickerOpen && (
                    <div className="mt-2 space-y-2 rounded-xl border border-sky-500/30 bg-slate-950/80 p-3">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex min-w-0 flex-wrap items-center gap-1 font-mono text-[11px] text-slate-300">
                          <button
                            type="button"
                            onClick={() => void loadRemoteDirs(targetComposite, '')}
                            className="rounded px-1.5 py-0.5 text-sky-400 hover:bg-slate-800"
                          >
                            /
                          </button>
                          {pickerPath
                            .split('/')
                            .filter(Boolean)
                            .map((seg, idx, arr) => {
                              const sub = arr.slice(0, idx + 1).join('/');
                              return (
                                <span key={sub} className="flex items-center gap-1">
                                  <ChevronRight className="h-3 w-3 text-slate-600" />
                                  <button
                                    type="button"
                                    onClick={() => void loadRemoteDirs(targetComposite, sub)}
                                    className="rounded px-1.5 py-0.5 hover:bg-slate-800 hover:text-white"
                                  >
                                    {seg}
                                  </button>
                                </span>
                              );
                            })}
                        </div>
                        <button
                          type="button"
                          onClick={() => {
                            setTargetPath(pickerPath);
                            setPickerOpen(false);
                          }}
                          className="rounded-lg bg-sky-500 px-2.5 py-1 text-[11px] font-semibold text-slate-950 hover:bg-sky-400"
                        >
                          Choisir ce dossier
                        </button>
                      </div>

                      {pickerLoading ? (
                        <div className="flex items-center gap-2 py-3 text-[11px] text-slate-400">
                          <Loader2 className="h-3.5 w-3.5 animate-spin text-sky-400" />
                          Lecture du montage…
                        </div>
                      ) : pickerError ? (
                        <div className="text-[11px] text-rose-300">{pickerError}</div>
                      ) : pickerDirs.length === 0 ? (
                        <div className="py-2 text-[11px] text-slate-500">
                          Aucun sous-dossier ici. Vous pouvez sélectionner ce dossier ou saisir un nouveau chemin ci-dessus.
                        </div>
                      ) : (
                        <div className="grid max-h-36 grid-cols-2 gap-1.5 overflow-y-auto sm:grid-cols-3">
                          {pickerDirs.map((dir) => (
                            <button
                              key={dir}
                              type="button"
                              onClick={() =>
                                void loadRemoteDirs(
                                  targetComposite,
                                  pickerPath ? `${pickerPath}/${dir}` : dir,
                                )
                              }
                              className="flex items-center gap-1.5 rounded-lg border border-slate-800 bg-slate-900/70 px-2 py-1.5 text-left text-[11px] text-slate-200 transition hover:border-sky-500/40 hover:bg-slate-800"
                            >
                              <Folder className="h-3.5 w-3.5 shrink-0 text-sky-400" />
                              <span className="truncate">{dir}</span>
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              </div>

              {/* Bloc 2 : Direction, suppressions & conflits */}
              <div className="space-y-3 border-t border-slate-800/80 pt-4">
                <div className="text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
                  2. Sens &amp; Règles de suppression
                </div>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                  {(
                    [
                      ['push', 'Local → Distant', 'Sauvegarde vers le montage', ArrowUp],
                      ['pull', 'Distant → Local', 'Import depuis le montage', ArrowDown],
                      ['bi', 'Bidirectionnelle', 'Garde les deux côtés à jour', ArrowLeftRight],
                    ] as const
                  ).map(([val, label, desc, Icon]) => (
                    <button
                      key={val}
                      type="button"
                      onClick={() => setDirection(val)}
                      className={`flex flex-col items-start gap-1 rounded-xl border p-3 text-left transition ${
                        direction === val
                          ? 'border-sky-500 bg-sky-500/15 text-sky-200'
                          : 'border-slate-800 bg-slate-950/40 text-slate-400 hover:border-slate-700'
                      }`}
                    >
                      <div className="flex items-center gap-1.5 font-semibold text-white">
                        <Icon className="h-3.5 w-3.5 text-sky-400" />
                        <span>{label}</span>
                      </div>
                      <span className="text-[10px] text-slate-400">{desc}</span>
                    </button>
                  ))}
                </div>

                <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/40 p-3">
                  <input
                    type="checkbox"
                    checked={deleteMirror}
                    onChange={(e) => setDeleteMirror(e.target.checked)}
                    className="mt-0.5 rounded border-slate-600 bg-slate-900 text-sky-500"
                  />
                  <div>
                    <div className="font-medium text-slate-200">{deleteMirrorLabel}</div>
                    <div className="mt-0.5 text-[11px] text-slate-400">
                      {deleteMirror
                        ? 'Les fichiers supprimés en local vont toujours en corbeille (récupérables).'
                        : 'Mode sûr : aucun fichier existant n’est supprimé automatiquement.'}
                    </div>
                  </div>
                </label>

                <div className="grid gap-3 sm:grid-cols-2">
                  {direction === 'bi' && (
                    <div>
                      <label className="mb-1 block font-medium text-slate-300">
                        En cas de conflit (modifié des deux côtés)
                      </label>
                      <select
                        value={conflictPolicy}
                        onChange={(e) =>
                          setConflictPolicy(
                            e.target.value as 'keep_both' | 'newest' | 'local' | 'remote',
                          )
                        }
                        className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                      >
                        <option value="keep_both">Garder les deux versions (copie conflit)</option>
                        <option value="newest">Garder le plus récent</option>
                        <option value="local">Priorité au fichier local</option>
                        <option value="remote">Priorité au fichier distant</option>
                      </select>
                    </div>
                  )}

                  {deleteMirror && (
                    <div>
                      <label className="mb-1 flex items-center gap-1.5 font-medium text-slate-300">
                        <Shield className="h-3.5 w-3.5 text-emerald-400" />
                        Garde-fou anti-suppression massive
                      </label>
                      <select
                        value={maxDeletePct}
                        onChange={(e) => setMaxDeletePct(Number(e.target.value))}
                        className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                      >
                        {GUARD_OPTIONS.map((g) => (
                          <option key={g.value} value={g.value}>
                            {g.label}
                          </option>
                        ))}
                      </select>
                      <p className="mt-1 text-[10px] text-slate-500">
                        Bloque avant toute suppression si le seuil est dépassé (min. 10 fichiers).
                      </p>
                    </div>
                  )}
                </div>
              </div>

              {/* Bloc 3 : Chiffrement AES-256-GCM */}
              <div className="space-y-3 rounded-xl border border-violet-500/25 bg-violet-500/5 p-3.5">
                <div className="flex items-center gap-2 font-semibold text-violet-200">
                  <Shield className="h-4 w-4 text-violet-400" />
                  3. Chiffrement zéro-connaissance (AES-256-GCM)
                </div>
                <div className="grid grid-cols-3 gap-2">
                  {(
                    [
                      ['none', 'Aucun', 'En clair'],
                      ['content', 'Contenu', 'Fichiers .fxc'],
                      ['full', 'Intégral', 'Noms + contenu'],
                    ] as const
                  ).map(([val, label, sub]) => (
                    <button
                      key={val}
                      type="button"
                      onClick={() => setEncryptMode(val)}
                      className={`rounded-xl border p-2 text-left transition ${
                        encryptMode === val
                          ? 'border-violet-400 bg-violet-500/20 text-white'
                          : 'border-slate-800 bg-slate-950/50 text-slate-400 hover:border-slate-700'
                      }`}
                    >
                      <div className="font-medium">{label}</div>
                      <div className="text-[10px] text-slate-400">{sub}</div>
                    </button>
                  ))}
                </div>
                {encryptMode !== 'none' && (
                  <div>
                    <label className="mb-1 block font-medium text-slate-300">
                      Mot de passe de chiffrement{' '}
                      {editing?.hasEncryptKey && (
                        <span className="text-slate-500">(laisser vide pour conserver l’actuel)</span>
                      )}
                    </label>
                    <div className="flex gap-2">
                      <input
                        type="text"
                        value={encryptPassword}
                        onChange={(e) => setEncryptPassword(e.target.value)}
                        placeholder={
                          editing?.hasEncryptKey ? '••••••••••••' : 'Minimum 6 caractères'
                        }
                        className="min-w-0 flex-1 rounded-xl border border-slate-700/80 bg-slate-950/70 px-3 py-2 font-mono text-white placeholder-slate-500 focus:border-violet-400 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => setEncryptPassword(randomPassword())}
                        className="inline-flex shrink-0 items-center gap-1 rounded-xl border border-violet-500/30 bg-violet-500/15 px-3 py-2 font-medium text-violet-200 hover:bg-violet-500/25"
                      >
                        <KeyRound className="h-3.5 w-3.5" />
                        Générer
                      </button>
                    </div>
                  </div>
                )}
              </div>

              {/* Bloc 4 : Planification, Performance & Exclusions */}
              <div className="space-y-3 border-t border-slate-800/80 pt-4">
                <div className="text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
                  4. Planification, Performance &amp; Filtres
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  <div>
                    <label className="mb-1 block font-medium text-slate-300">Planification</label>
                    <select
                      value={scheduleMinutes}
                      onChange={(e) => setScheduleMinutes(Number(e.target.value))}
                      className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                    >
                      {SCHEDULES.map((s) => (
                        <option key={s.value} value={s.value}>
                          {s.label}
                        </option>
                      ))}
                    </select>
                  </div>

                  {scheduleMinutes === 1440 ? (
                    <div>
                      <label className="mb-1 block font-medium text-slate-300">
                        Heure quotidienne <span className="text-slate-500">(optionnel)</span>
                      </label>
                      <input
                        type="time"
                        value={scheduleTime}
                        onChange={(e) => setScheduleTime(e.target.value)}
                        className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                      />
                    </div>
                  ) : (
                    <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-slate-800 bg-slate-950/40 px-3 py-2 text-slate-300 sm:mt-5">
                      <input
                        type="checkbox"
                        checked={autoOnChange}
                        onChange={(e) => setAutoOnChange(e.target.checked)}
                        className="rounded border-slate-600 bg-slate-900 text-sky-500"
                      />
                      <span>Synchroniser auto après modification</span>
                    </label>
                  )}
                </div>

                {scheduleMinutes === 1440 && (
                  <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-slate-800 bg-slate-950/40 px-3 py-2 text-slate-300">
                    <input
                      type="checkbox"
                      checked={autoOnChange}
                      onChange={(e) => setAutoOnChange(e.target.checked)}
                      className="rounded border-slate-600 bg-slate-900 text-sky-500"
                    />
                    <span>Synchroniser aussi automatiquement après modification locale</span>
                  </label>
                )}

                <div className="grid gap-3 sm:grid-cols-2">
                  <div>
                    <label className="mb-1 block font-medium text-slate-300">
                      Transferts parallèles
                    </label>
                    <div className="grid grid-cols-4 gap-1.5">
                      {[1, 2, 3, 4].map((w) => (
                        <button
                          key={w}
                          type="button"
                          onClick={() => setConcurrency(w)}
                          className={`rounded-xl border py-2 text-center font-mono font-semibold transition ${
                            concurrency === w
                              ? 'border-sky-500 bg-sky-500/15 text-sky-300'
                              : 'border-slate-800 bg-slate-950/40 text-slate-400 hover:border-slate-700'
                          }`}
                        >
                          {w}×
                        </button>
                      ))}
                    </div>
                  </div>
                  <div>
                    <label className="mb-1 block font-medium text-slate-300">
                      Limite de bande passante
                    </label>
                    <select
                      value={bandwidthLimitKbps}
                      onChange={(e) => setBandwidthLimitKbps(Number(e.target.value))}
                      className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 text-white focus:border-sky-500 focus:outline-none"
                    >
                      {BANDWIDTH_OPTIONS.map((b) => (
                        <option key={b.value} value={b.value}>
                          {b.label}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-slate-800 bg-slate-950/40 px-3 py-2 text-slate-300">
                  <input
                    type="checkbox"
                    checked={continueOnError}
                    onChange={(e) => setContinueOnError(e.target.checked)}
                    className="rounded border-slate-600 bg-slate-900 text-sky-500"
                  />
                  <span>
                    Retry automatique (3×) et continuer les autres fichiers si un fichier échoue
                  </span>
                </label>

                <div>
                  <label className="mb-1 block font-medium text-slate-300">
                    Motifs d&apos;exclusion <span className="text-slate-500">(un par ligne ou virgule)</span>
                  </label>
                  <textarea
                    rows={2}
                    value={excludePatterns}
                    onChange={(e) => setExcludePatterns(e.target.value)}
                    placeholder={'*.tmp\n.DS_Store\nnode_modules\nThumbs.db'}
                    className="w-full rounded-xl border border-slate-700/80 bg-slate-950/60 px-3 py-2 font-mono text-[11px] text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                </div>
              </div>

              <div className="flex justify-end gap-2 border-t border-slate-800/80 pt-3">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="rounded-xl border border-slate-700/80 px-4 py-2 font-medium text-slate-300 hover:bg-slate-800"
                >
                  Annuler
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="rounded-xl bg-sky-500 px-4 py-2 font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
                >
                  {saving ? 'Enregistrement…' : editing ? 'Enregistrer' : 'Créer la synchronisation'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Modale Simulation (Aperçu / Dry-run) */}
      {dryRunJob && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-3 backdrop-blur-sm sm:p-4">
          <div className="cloud-panel flex max-h-[88vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-700/80 shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-800/80 px-5 py-4">
              <div className="min-w-0">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
                  <Eye className="h-4 w-4 text-sky-400" />
                  <span className="truncate">Aperçu — {dryRunJob.name}</span>
                </h2>
                <p className="text-[11px] text-slate-400">
                  Simulation en lecture seule : aucun fichier n&apos;a été modifié.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setDryRunJob(null)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex-1 space-y-4 overflow-y-auto p-5 text-xs">
              {dryRunLoading ? (
                <div className="flex flex-col items-center justify-center gap-2.5 py-12 text-slate-400">
                  <Loader2 className="h-6 w-6 animate-spin text-sky-400" />
                  <span>Analyse des arborescences locale et distante…</span>
                </div>
              ) : dryRunResult ? (
                <>
                  {dryRunResult.deleteGuardAlert && (
                    <div className="flex items-start gap-2.5 rounded-xl border border-amber-500/40 bg-amber-500/12 p-3.5 text-amber-100">
                      <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-amber-400" />
                      <div>
                        <div className="font-semibold text-amber-200">
                          Garde-fou anti-suppression déclenché
                        </div>
                        <p className="mt-0.5 text-[11px] text-amber-100/85">
                          {dryRunResult.deleteGuardReason}
                        </p>
                      </div>
                    </div>
                  )}

                  {/* Compteurs du plan */}
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
                    <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-2.5 text-center">
                      <div className="text-base font-semibold text-sky-300">
                        ↑ {dryRunResult.uploaded}
                      </div>
                      <div className="text-[10px] text-slate-400">À envoyer</div>
                    </div>
                    <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-2.5 text-center">
                      <div className="text-base font-semibold text-indigo-300">
                        ↓ {dryRunResult.downloaded}
                      </div>
                      <div className="text-[10px] text-slate-400">À télécharger</div>
                    </div>
                    <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-2.5 text-center">
                      <div className="text-base font-semibold text-rose-300">
                        {dryRunResult.deletedLocal + dryRunResult.deletedRemote}
                      </div>
                      <div className="text-[10px] text-slate-400">Suppressions</div>
                    </div>
                    <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-2.5 text-center">
                      <div className="text-base font-semibold text-violet-300">
                        {dryRunResult.conflicts}
                      </div>
                      <div className="text-[10px] text-slate-400">Conflits</div>
                    </div>
                    <div className="col-span-2 rounded-xl border border-slate-800 bg-slate-950/50 p-2.5 text-center sm:col-span-1">
                      <div className="text-base font-semibold text-slate-200">
                        {formatBytes(dryRunResult.bytesToTransfer)}
                      </div>
                      <div className="text-[10px] text-slate-400">
                        Volume ({dryRunResult.skipped} inchangé{dryRunResult.skipped > 1 ? 's' : ''})
                      </div>
                    </div>
                  </div>

                  {dryRunResult.totalItems === 0 ? (
                    <div className="flex flex-col items-center gap-2 rounded-xl border border-emerald-500/25 bg-emerald-500/10 py-8 text-center text-emerald-200">
                      <CheckCircle2 className="h-6 w-6 text-emerald-400" />
                      <div className="font-medium">Tout est déjà parfaitement synchronisé !</div>
                      <div className="text-[11px] text-emerald-200/75">
                        {dryRunResult.skipped} fichier{dryRunResult.skipped > 1 ? 's' : ''} vérifié{dryRunResult.skipped > 1 ? 's' : ''}, aucune action nécessaire.
                      </div>
                    </div>
                  ) : (
                    <>
                      {/* Filtres */}
                      <div className="flex flex-wrap items-center gap-1.5">
                        {(
                          [
                            ['all', `Tout (${dryRunResult.items.length})`],
                            ['upload', `Envois (${dryRunResult.uploaded})`],
                            ['download', `Téléch. (${dryRunResult.downloaded})`],
                            ['delete', `Suppr. (${dryRunResult.deletedLocal + dryRunResult.deletedRemote})`],
                            ['conflict', `Conflits (${dryRunResult.conflicts})`],
                          ] as const
                        ).map(([k, lbl]) => (
                          <button
                            key={k}
                            type="button"
                            onClick={() => setDryRunFilter(k)}
                            className={`rounded-lg border px-2.5 py-1 text-[11px] font-medium transition ${
                              dryRunFilter === k
                                ? 'border-sky-500/50 bg-sky-500/15 text-sky-300'
                                : 'border-slate-800 bg-slate-950/50 text-slate-400 hover:text-slate-200'
                            }`}
                          >
                            {lbl}
                          </button>
                        ))}
                      </div>

                      <div className="max-h-72 divide-y divide-slate-800/60 overflow-y-auto rounded-xl border border-slate-800/80 bg-slate-950/50">
                        {filteredDryRunItems.map((item, idx) => {
                          const b = actionBadge(item.action);
                          return (
                            <div
                              key={`${item.action}-${item.path}-${idx}`}
                              className="flex items-center justify-between gap-2 px-3 py-2"
                            >
                              <div className="flex min-w-0 items-center gap-2">
                                <span
                                  className={`shrink-0 rounded-md border px-1.5 py-0.5 text-[10px] font-medium ${b.cls}`}
                                >
                                  {b.label}
                                </span>
                                <span className="truncate font-mono text-[11px] text-slate-200">
                                  {item.path}
                                </span>
                              </div>
                              {item.size ? (
                                <span className="shrink-0 font-mono text-[10px] text-slate-400">
                                  {formatBytes(item.size)}
                                </span>
                              ) : null}
                            </div>
                          );
                        })}
                      </div>
                      {dryRunResult.truncated && (
                        <div className="text-center text-[11px] text-slate-500">
                          Affichage limité aux {dryRunResult.items.length} premières opérations sur{' '}
                          {dryRunResult.totalItems}.
                        </div>
                      )}
                    </>
                  )}
                </>
              ) : null}
            </div>

            <div className="flex flex-wrap justify-end gap-2 border-t border-slate-800/80 px-5 py-3.5 text-xs">
              <button
                type="button"
                onClick={() => setDryRunJob(null)}
                className="rounded-xl border border-slate-700/80 px-3.5 py-2 font-medium text-slate-300 hover:bg-slate-800"
              >
                Fermer
              </button>
              {dryRunResult && dryRunResult.totalItems > 0 && (
                dryRunResult.deleteGuardAlert ? (
                  <button
                    type="button"
                    onClick={() => handleRun(dryRunJob, true)}
                    className="inline-flex items-center gap-1.5 rounded-xl bg-amber-500 px-4 py-2 font-semibold text-slate-950 hover:bg-amber-400"
                  >
                    <ShieldAlert className="h-3.5 w-3.5" />
                    Forcer ce lancement
                  </button>
                ) : (
                  <button
                    type="button"
                    onClick={() => handleRun(dryRunJob, false)}
                    className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-2 font-semibold text-slate-950 hover:bg-sky-400"
                  >
                    <Play className="h-3.5 w-3.5" />
                    Lancer maintenant
                  </button>
                )
              )}
            </div>
          </div>
        </div>
      )}

      {/* Modale Explorateur distant déchiffré */}
      {browseJob && (
        <SyncVaultBrowserModal
          job={browseJob}
          folderOptions={folderPaths}
          onClose={() => setBrowseJob(null)}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}

      {/* Modale Historique avec journal détaillé par fichier */}
      {historyJob && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-3 backdrop-blur-sm sm:p-4">
          <div className="cloud-panel flex max-h-[85vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-700/80 shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-800/80 px-5 py-4">
              <h2 className="truncate text-sm font-semibold text-white">
                Historique — {historyJob.name}
              </h2>
              <button
                type="button"
                onClick={() => setHistoryJob(null)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto p-4 text-xs">
              {runsLoading ? (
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
                              onClick={() => setExpandedRunId(isExpanded ? null : r.id)}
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
      )}
    </div>
  );
}
