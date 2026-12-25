import { useCallback, useEffect, useRef, useState } from 'react';
import {
  Activity,
  AlertCircle,
  ArrowRight,
  CheckCircle2,
  Clock,
  Cloud,
  Database,
  Download,
  Eye,
  FilePenLine,
  Folder as FolderIcon,
  FolderOpen,
  HardDrive,
  KeyRound,
  LayoutDashboard,
  Lock,
  Play,
  RefreshCw,
  Server,
  Settings,
  Share2,
  Shield,
  ShieldCheck,
  ShieldOff,
  SlidersHorizontal,
  Square,
  Star,
  Trash2,
  Users,
} from 'lucide-react';
import {
  api,
  Branding,
  DashboardModuleStatus,
  DashboardResponse,
  FileRecord,
  getPreviewKind,
  hasThumbnail,
  isEditableText,
  User,
  UserPreferences,
} from '../api/client';
import { formatBytes, formatDate } from '../utils/format';
import { DEFAULT_DASHBOARD_PREFS } from '../utils/theme';
import { fileIconVisual } from './FileIconBadge';

interface DashboardViewProps {
  user: User;
  prefs: UserPreferences;
  branding: Branding;
  onNavigateTab: (tab: 'files' | 'favorites' | 'shares' | 'sync' | 'trash' | 'settings') => void;
  onOpenSettingsSection: (
    section: 'appearance' | 'dashboard' | 'security' | 'activity' | 'accounts' | 'services',
  ) => void;
  onOpenFolder: (folderId: string | null) => void;
  onPreviewFile: (file: FileRecord) => void;
  onEditFile: (file: FileRecord) => void;
  onStatsSync?: (sync: {
    usedBytes: number;
    quotaBytes: number | null;
    diskTotalBytes?: number;
    diskFreeBytes?: number;
    trashCount: number;
    starredCount: number;
  }) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const CATEGORY_STYLE: Record<string, { bar: string; dot: string; text: string }> = {
  images: { bar: 'bg-emerald-500', dot: 'bg-emerald-400', text: 'text-emerald-400' },
  videos: { bar: 'bg-violet-500', dot: 'bg-violet-400', text: 'text-violet-400' },
  audio: { bar: 'bg-amber-500', dot: 'bg-amber-400', text: 'text-amber-400' },
  documents: { bar: 'bg-sky-500', dot: 'bg-sky-400', text: 'text-sky-400' },
  code: { bar: 'bg-cyan-500', dot: 'bg-cyan-400', text: 'text-cyan-400' },
  archives: { bar: 'bg-orange-500', dot: 'bg-orange-400', text: 'text-orange-400' },
  other: { bar: 'bg-slate-500', dot: 'bg-slate-400', text: 'text-slate-400' },
};

const AUDIT_LABELS: Record<string, string> = {
  'auth.setup': 'Installation initiale',
  'auth.login': 'Connexion',
  'auth.logout': 'Déconnexion',
  'account.password': 'Mot de passe modifié',
  'account.totp.enable': '2FA activée',
  'account.totp.disable': '2FA désactivée',
  'account.sessions.revoke': 'Session révoquée',
  'account.app_password.create': "Mot de passe d'app créé",
  'account.app_password.revoke': "Mot de passe d'app révoqué",
  'admin.branding': 'Apparence instance modifiée',
  'admin.backup.db': 'Sauvegarde base SQLite',
  'admin.webdav.toggle': 'Service WebDAV modifié',
  'webdav.auth': 'Authentification WebDAV',
  'file.create_text': 'Note texte créée',
  'file.edit_text': 'Fichier texte modifié',
  'share.create': 'Partage créé',
  'share.revoke': 'Partage révoqué',
  'share.unlock': 'Déverrouillage partage',
  'share.access': 'Téléchargement partage',
  'trash.purge': 'Purge corbeille',
  'trash.empty': 'Corbeille vidée',
  'trash.auto_purge': 'Purge auto corbeille',
  'admin.user.create': 'Compte créé',
  'admin.user.update': 'Compte modifié',
  'admin.user.delete': 'Compte supprimé',
  'admin.s3.create': 'Montage S3 ajouté',
  'admin.s3.update': 'Montage S3 modifié',
  'admin.s3.delete': 'Montage S3 supprimé',
  'admin.s3.toggle': 'Module S3 modifié',
  'admin.sftp.create': 'Montage SFTP ajouté',
  'admin.sftp.update': 'Montage SFTP modifié',
  'admin.sftp.delete': 'Montage SFTP supprimé',
  'admin.sftp.toggle': 'Module SFTP modifié',
  'admin.webdav_mount.create': 'Montage WebDAV ajouté',
  'admin.webdav_mount.update': 'Montage WebDAV modifié',
  'admin.webdav_mount.delete': 'Montage WebDAV supprimé',
  'admin.webdav_mount.toggle': 'Module WebDAV externe modifié',
  'admin.antivirus.update': 'Configuration ClamAV modifiée',
  'antivirus.threat': 'Menace bloquée (ClamAV)',
  'antivirus.scan': 'Scan antivirus effectué',
  'admin.config.export': 'Sauvegarde chiffrée exportée',
  'admin.config.import': 'Sauvegarde chiffrée restaurée',
  'admin.limits.update': 'Limites globales modifiées',
  'auth.oidc.login': 'Connexion SSO / OIDC',
  'admin.oidc.update': 'Configuration SSO / OIDC modifiée',
};

function formatUptime(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const minutes = Math.floor((s % 3600) / 60);
  if (days > 0) return `${days}j ${hours}h`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  if (minutes > 0) return `${minutes} min`;
  return `${s} s`;
}

function moduleBadgeText(st: DashboardModuleStatus, isAdmin: boolean): string {
  if (!st.enabled) return 'Désactivé';
  if (isAdmin) {
    if (st.total === 0) return 'Actif';
    return `${st.active}/${st.total} actif${st.active > 1 ? 's' : ''}`;
  }
  if (st.accessible === 0) return 'Actif';
  return `${st.accessible} dispo`;
}

export function DashboardView({
  user,
  prefs,
  branding,
  onNavigateTab,
  onOpenSettingsSection,
  onOpenFolder,
  onPreviewFile,
  onEditFile,
  onStatsSync,
  onApiError,
}: DashboardViewProps) {
  const dash = { ...DEFAULT_DASHBOARD_PREFS, ...(prefs.dashboard ?? {}) };
  const [data, setData] = useState<DashboardResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const onStatsSyncRef = useRef(onStatsSync);
  onStatsSyncRef.current = onStatsSync;

  const load = useCallback(
    async (silent = false) => {
      if (silent) setRefreshing(true);
      else setLoading(true);
      try {
        const res = await api.getDashboard();
        setData(res);
        onStatsSyncRef.current?.({
          usedBytes: res.storage.usedBytes,
          quotaBytes: res.storage.quotaBytes,
          diskTotalBytes: res.storage.diskTotalBytes,
          diskFreeBytes: res.storage.diskFreeBytes,
          trashCount: res.counts.trash,
          starredCount: res.counts.favorites,
        });
      } catch (err) {
        onApiError(err, 'Chargement du tableau de bord impossible.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [onApiError],
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  // Rafraîchit automatiquement toutes les 2 s si une synchronisation est en cours
  useEffect(() => {
    if (!data?.sync?.running) return;
    const id = setInterval(() => {
      if (!document.hidden) void load(true);
    }, 2000);
    return () => clearInterval(id);
  }, [data?.sync?.running, load]);

  const handleQuickRunSync = async (jobId: string) => {
    try {
      await api.runSyncJob(jobId);
      void load(true);
    } catch (err) {
      onApiError(err, 'Lancement de la synchronisation impossible.');
    }
  };

  const handleQuickCancelSync = async (jobId: string) => {
    try {
      await api.cancelSyncJob(jobId);
      void load(true);
    } catch (err) {
      onApiError(err, 'Arrêt de la synchronisation impossible.');
    }
  };

  const isAdmin = user.role === 'admin';

  if (loading && !data) {
    return (
      <div className="space-y-4">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="flex items-center gap-2 text-base font-semibold text-white">
              <LayoutDashboard className="h-4.5 w-4.5 text-sky-400" />
              <span>Tableau de bord</span>
            </h1>
            <p className="text-xs text-slate-400">Chargement de votre vue d&apos;ensemble…</p>
          </div>
        </div>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div
              key={i}
              className="cloud-panel h-24 animate-pulse rounded-2xl border border-slate-800/80"
            />
          ))}
        </div>
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="cloud-panel h-64 animate-pulse rounded-2xl border border-slate-800/80 lg:col-span-2" />
          <div className="cloud-panel h-64 animate-pulse rounded-2xl border border-slate-800/80" />
        </div>
      </div>
    );
  }

  if (!data) {
    return (
      <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
        <LayoutDashboard className="h-8 w-8 text-slate-500" />
        <div className="text-sm font-medium text-slate-200">
          Impossible de charger le tableau de bord
        </div>
        <button
          type="button"
          onClick={() => void load(false)}
          className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          <span>Réessayer</span>
        </button>
      </div>
    );
  }

  const { storage, counts, categories, services, sync, admin, recentFiles, folderPaths, recentAudit } =
    data;
  const quotaPct =
    storage.quotaBytes && storage.quotaBytes > 0
      ? Math.min(100, Math.round((storage.usedBytes / storage.quotaBytes) * 100))
      : null;
  const barBaseBytes =
    storage.quotaBytes && storage.quotaBytes > 0
      ? Math.max(storage.quotaBytes, storage.usedBytes)
      : Math.max(1, storage.usedBytes);

  const kpiCount = [
    dash.kpiFiles,
    dash.kpiFavorites,
    dash.kpiShares,
    dash.kpiTrash,
  ].filter(Boolean).length;
  const kpiGridClass =
    kpiCount === 1
      ? 'grid-cols-1'
      : kpiCount === 2
        ? 'grid-cols-1 sm:grid-cols-2'
        : kpiCount === 3
          ? 'grid-cols-1 sm:grid-cols-3'
          : 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4';

  const showAdmin = Boolean(admin && dash.adminOverview);
  const showSync = dash.syncJobs && Boolean(sync && sync.total > 0);
  const hasAnyWidget =
    kpiCount > 0 ||
    dash.storage ||
    dash.recentFiles ||
    showSync ||
    dash.services ||
    dash.recentActivity ||
    showAdmin;

  const showStorage = dash.storage;
  const showRecentFiles = dash.recentFiles;
  const showServices = dash.services;
  const showRecentActivity = dash.recentActivity;

  // Empêche tout vide vertical entre colonnes :
  // - Stockage, Sécurité & services (bandeau compact 6 tuiles) et Vue admin sont toujours en pleine largeur.
  // - Fichiers récents et Activité récente sont côte à côte si leurs hauteurs restent équilibrées, sinon en pleine largeur.
  const canPairFilesAndActivity =
    showRecentFiles &&
    showRecentActivity &&
    Math.abs(recentFiles.length - recentAudit.length) <= 4;

  const storageItemCount = categories.length + (storage.trashBytes > 0 ? 1 : 0);
  const storageCatGridClass =
    storageItemCount === 7
      ? 'grid-cols-2 sm:grid-cols-4 lg:grid-cols-7'
      : 'grid-cols-2 sm:grid-cols-4';

  const renderServicesCard = () => {
    const serviceClickableClass = isAdmin
      ? 'cursor-pointer transition hover:border-slate-700'
      : '';
    const openServices = () => {
      if (isAdmin) onOpenSettingsSection('services');
    };
    return (
      <section className="cloud-panel rounded-2xl border px-4 py-3">
        <div className="mb-2.5 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Settings className="h-3.5 w-3.5 text-sky-400" />
            <h2 className="text-xs font-semibold text-white">Sécurité &amp; services</h2>
          </div>
          <button
            type="button"
            onClick={() => onOpenSettingsSection(isAdmin ? 'services' : 'security')}
            className="flex items-center gap-1 text-[11px] font-medium text-sky-400 transition hover:text-sky-300"
          >
            <span>Gérer</span>
            <ArrowRight className="h-3 w-3" />
          </button>
        </div>

        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <button
            type="button"
            onClick={() => onOpenSettingsSection('security')}
            className="flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 text-left transition hover:border-slate-700"
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              {services.totpEnabled ? (
                <ShieldCheck className="h-3.5 w-3.5 shrink-0 text-emerald-400" />
              ) : (
                <ShieldOff className="h-3.5 w-3.5 shrink-0 text-amber-400" />
              )}
              <span className="truncate">2FA</span>
            </span>
            <span
              className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                services.totpEnabled
                  ? 'bg-emerald-500/15 text-emerald-300'
                  : 'bg-amber-500/15 text-amber-300'
              }`}
            >
              {services.totpEnabled ? 'Active' : 'Off'}
            </span>
          </button>

          <button
            type="button"
            onClick={() => onOpenSettingsSection('security')}
            className="flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 text-left transition hover:border-slate-700"
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              <KeyRound className="h-3.5 w-3.5 shrink-0 text-sky-400" />
              <span className="truncate">Sessions</span>
            </span>
            <span className="shrink-0 text-[10px] font-medium text-slate-300">
              {counts.activeSessions} · {counts.appPasswords} clé{counts.appPasswords > 1 ? 's' : ''}
            </span>
          </button>

          <div
            role={isAdmin ? 'button' : undefined}
            tabIndex={isAdmin ? 0 : undefined}
            onClick={openServices}
            onKeyDown={(e) => {
              if (isAdmin && (e.key === 'Enter' || e.key === ' ')) openServices();
            }}
            className={`flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 ${serviceClickableClass}`}
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              <Cloud className="h-3.5 w-3.5 shrink-0 text-sky-400" />
              <span className="truncate">WebDAV</span>
            </span>
            <span
              className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                services.webdavServer.enabled
                  ? 'bg-emerald-500/15 text-emerald-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {services.webdavServer.enabled ? 'Actif' : 'Off'}
            </span>
          </div>

          <div
            role={isAdmin ? 'button' : undefined}
            tabIndex={isAdmin ? 0 : undefined}
            onClick={openServices}
            onKeyDown={(e) => {
              if (isAdmin && (e.key === 'Enter' || e.key === ' ')) openServices();
            }}
            className={`flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 ${serviceClickableClass}`}
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              <Database className="h-3.5 w-3.5 shrink-0 text-cyan-400" />
              <span className="truncate">S3</span>
            </span>
            <span
              className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                services.s3.enabled
                  ? 'bg-cyan-500/15 text-cyan-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {services.s3.enabled ? moduleBadgeText(services.s3, isAdmin) : 'Off'}
            </span>
          </div>

          <div
            role={isAdmin ? 'button' : undefined}
            tabIndex={isAdmin ? 0 : undefined}
            onClick={openServices}
            onKeyDown={(e) => {
              if (isAdmin && (e.key === 'Enter' || e.key === ' ')) openServices();
            }}
            className={`flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 ${serviceClickableClass}`}
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              <Server className="h-3.5 w-3.5 shrink-0 text-indigo-400" />
              <span className="truncate">SFTP</span>
            </span>
            <span
              className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                services.sftp.enabled
                  ? 'bg-indigo-500/15 text-indigo-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {services.sftp.enabled ? moduleBadgeText(services.sftp, isAdmin) : 'Off'}
            </span>
          </div>

          <div
            role={isAdmin ? 'button' : undefined}
            tabIndex={isAdmin ? 0 : undefined}
            onClick={openServices}
            onKeyDown={(e) => {
              if (isAdmin && (e.key === 'Enter' || e.key === ' ')) openServices();
            }}
            className={`flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 ${serviceClickableClass}`}
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              <Cloud className="h-3.5 w-3.5 shrink-0 text-teal-400" />
              <span className="truncate">WebDAV ext.</span>
            </span>
            <span
              className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                services.webdavMounts.enabled
                  ? 'bg-teal-500/15 text-teal-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {services.webdavMounts.enabled
                ? moduleBadgeText(services.webdavMounts, isAdmin)
                : 'Off'}
            </span>
          </div>

          <div
            role={isAdmin ? 'button' : undefined}
            tabIndex={isAdmin ? 0 : undefined}
            onClick={openServices}
            onKeyDown={(e) => {
              if (isAdmin && (e.key === 'Enter' || e.key === ' ')) openServices();
            }}
            className={`flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 ${serviceClickableClass}`}
          >
            <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
              <Shield className="h-3.5 w-3.5 shrink-0 text-emerald-400" />
              <span className="truncate">Antivirus</span>
            </span>
            <span
              className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                services.antivirus?.enabled
                  ? 'bg-emerald-500/15 text-emerald-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {services.antivirus?.enabled
                ? services.antivirus.mode === 'clamd'
                  ? 'Réseau'
                  : 'Local'
                : 'Off'}
            </span>
          </div>

          {isAdmin && services.autoBackup && (
            <button
              type="button"
              onClick={openServices}
              title={
                services.autoBackup.lastAt > 0
                  ? `Dernière sauvegarde auto : ${formatDate(services.autoBackup.lastAt)}`
                  : 'Sauvegarde quotidienne SQLite (rotation 7 jours)'
              }
              className="flex items-center justify-between gap-2 rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 text-left transition hover:border-slate-700"
            >
              <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium text-slate-300">
                <HardDrive className="h-3.5 w-3.5 shrink-0 text-violet-400" />
                <span className="truncate">Backup auto</span>
              </span>
              <span
                className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                  services.autoBackup.count > 0
                    ? 'bg-violet-500/15 text-violet-300'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                {services.autoBackup.count}/{services.autoBackup.max}
              </span>
            </button>
          )}
        </div>
      </section>
    );
  };

  const renderSyncCard = () => {
    if (!sync || sync.total === 0) return null;
    return (
      <section className="cloud-panel rounded-2xl border px-4 py-3.5 sm:px-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <RefreshCw
              className={`h-4 w-4 text-sky-400 ${sync.running > 0 ? 'animate-spin' : ''}`}
            />
            <h2 className="text-sm font-semibold text-white">Synchronisations</h2>
            <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-300">
              {sync.enabled}/{sync.total} active{sync.enabled > 1 ? 's' : ''}
            </span>
            {sync.running > 0 && (
              <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-medium text-sky-300">
                {sync.running} en cours
              </span>
            )}
            {sync.errors > 0 && (
              <span className="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-medium text-rose-300">
                <AlertCircle className="h-3 w-3" />
                {sync.errors} en erreur
              </span>
            )}
            {sync.running === 0 && sync.errors === 0 && (
              <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300">
                <CheckCircle2 className="h-3 w-3" />
                Opérationnel
              </span>
            )}
          </div>
          <button
            type="button"
            onClick={() => onNavigateTab('sync')}
            className="flex items-center gap-1 text-xs font-medium text-sky-400 transition hover:text-sky-300"
          >
            <span>Gérer</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>

        <div className="grid gap-2.5 sm:grid-cols-2">
          {sync.jobs.map((job) => {
            const busy = job.running || job.lastStatus === 'running';
            const p = job.progress;
            const pct =
              p && p.bytesTotal > 0
                ? Math.min(100, Math.round((p.bytesDone / p.bytesTotal) * 100))
                : p && p.filesTotal > 0
                  ? Math.min(100, Math.round((p.filesDone / p.filesTotal) * 100))
                  : null;
            return (
              <div
                key={job.id}
                className={`rounded-xl border px-3 py-2.5 transition ${
                  busy
                    ? 'border-sky-500/40 bg-sky-500/5'
                    : job.lastStatus === 'error'
                      ? 'border-rose-500/30 bg-rose-500/5'
                      : 'border-slate-800/70 bg-slate-950/35'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <button
                    type="button"
                    onClick={() => onNavigateTab('sync')}
                    className="flex min-w-0 items-center gap-1.5 text-left"
                  >
                    <span className="truncate text-xs font-semibold text-white">{job.name}</span>
                    {job.encryptMode !== 'none' && (
                      <Lock className="h-3 w-3 shrink-0 text-violet-400" />
                    )}
                  </button>
                  {busy ? (
                    <button
                      type="button"
                      onClick={() => void handleQuickCancelSync(job.id)}
                      title="Arrêter la synchronisation"
                      className="rounded-lg p-1 text-rose-400 transition hover:bg-rose-500/15 hover:text-rose-300"
                    >
                      <Square className="h-3 w-3 fill-current" />
                    </button>
                  ) : (
                    <button
                      type="button"
                      onClick={() => void handleQuickRunSync(job.id)}
                      title="Lancer maintenant"
                      className="rounded-lg p-1 text-slate-400 transition hover:bg-slate-800 hover:text-sky-300"
                    >
                      <Play className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>

                <div className="mt-1 flex items-center gap-1.5 truncate font-mono text-[10px] text-slate-400">
                  <span className="truncate">{job.localFolderName}</span>
                  <span className="text-slate-600">
                    {job.direction === 'bi' ? '↔' : job.direction === 'pull' ? '←' : '→'}
                  </span>
                  <span className="truncate text-slate-300">
                    {job.targetMountName}
                    {job.targetPath ? `/${job.targetPath}` : ''}
                  </span>
                </div>

                {busy ? (
                  <div className="mt-2 space-y-1">
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                      {pct === null ? (
                        <div className="h-full w-2/5 animate-pulse rounded-full bg-gradient-to-r from-sky-500 to-cyan-400" />
                      ) : (
                        <div
                          className="h-full rounded-full bg-gradient-to-r from-sky-500 to-cyan-400 transition-all duration-500"
                          style={{ width: `${Math.max(4, pct)}%` }}
                        />
                      )}
                    </div>
                    <div className="flex items-center justify-between gap-2 font-mono text-[10px] text-sky-300">
                      <span className="truncate">
                        {p?.currentFile || 'Analyse en cours…'}
                      </span>
                      <span className="shrink-0">
                        {p && p.bytesPerSec > 0 ? `${formatBytes(p.bytesPerSec)}/s` : ''}
                        {pct !== null ? ` · ${pct}%` : ''}
                      </span>
                    </div>
                  </div>
                ) : job.lastStatus === 'error' && job.lastError ? (
                  <div className="mt-1.5 truncate text-[10px] text-rose-300" title={job.lastError}>
                    {job.lastError}
                  </div>
                ) : (
                  <div className="mt-1.5 flex items-center justify-between text-[10px] text-slate-500">
                    <span>
                      {job.lastRunAt ? `Dernière : ${formatDate(job.lastRunAt)}` : 'Jamais exécutée'}
                    </span>
                    {job.lastStatus === 'ok' && (
                      <span className="text-emerald-400">OK</span>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </section>
    );
  };

  const renderRecentFilesCard = () => (
    <section className="cloud-panel flex h-full flex-col overflow-hidden rounded-2xl border">
      <div className="flex items-center justify-between border-b border-slate-800/70 px-4 py-3.5 sm:px-5">
        <div className="flex items-center gap-2">
          <Clock className="h-4 w-4 text-sky-400" />
          <h2 className="text-sm font-semibold text-white">Fichiers récents</h2>
        </div>
        <button
          type="button"
          onClick={() => onOpenFolder(null)}
          className="flex items-center gap-1 text-xs font-medium text-sky-400 transition hover:text-sky-300"
        >
          <span>Mes fichiers</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </button>
      </div>

      {recentFiles.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2.5 px-6 py-12 text-center">
          <div className="flex h-11 w-11 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
            <FolderOpen className="h-5 w-5" />
          </div>
          <div className="text-sm font-medium text-slate-200">Aucun fichier pour le moment</div>
          <p className="max-w-xs text-xs text-slate-400">
            Importez vos premiers fichiers ou créez une note Markdown pour démarrer.
          </p>
        </div>
      ) : (
        <div className="divide-y divide-slate-800/60">
          {recentFiles.map((file) => {
            const { Icon, color, bg } = fileIconVisual(file.mimeType);
            const previewable = getPreviewKind(file) !== null;
            const editable = isEditableText(file);
            const folderLabel = file.folderId ? folderPaths[file.folderId] ?? 'Dossier' : 'Racine';

            return (
              <div
                key={file.id}
                className="flex items-center justify-between gap-3 px-4 py-2.5 transition hover:bg-slate-800/40 sm:px-5"
              >
                <button
                  type="button"
                  onClick={() => {
                    if (previewable) onPreviewFile(file);
                    else if (editable) onEditFile(file);
                    else onOpenFolder(file.folderId);
                  }}
                  className="flex min-w-0 flex-1 items-center gap-3 text-left"
                >
                  {hasThumbnail(file) ? (
                    <img
                      src={api.thumbUrl(file.id)}
                      alt=""
                      loading="lazy"
                      className="h-9 w-9 shrink-0 rounded-xl border border-slate-700/60 object-cover"
                    />
                  ) : (
                    <div
                      className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${bg}`}
                    >
                      <Icon className={`h-4 w-4 ${color}`} />
                    </div>
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-xs font-medium text-slate-100">
                        {file.name}
                      </span>
                      {file.starred && (
                        <Star className="h-3 w-3 shrink-0 fill-amber-400 text-amber-400" />
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-slate-500">
                      <span className="truncate">{folderLabel}</span>
                      <span>·</span>
                      <span>{formatBytes(file.size)}</span>
                      <span className="hidden sm:inline">·</span>
                      <span className="hidden sm:inline">{formatDate(file.createdAt)}</span>
                    </div>
                  </div>
                </button>

                <div className="flex shrink-0 items-center gap-1">
                  {previewable && (
                    <button
                      type="button"
                      title="Aperçu"
                      onClick={() => onPreviewFile(file)}
                      className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-sky-300"
                    >
                      <Eye className="h-3.5 w-3.5" />
                    </button>
                  )}
                  {editable && (
                    <button
                      type="button"
                      title="Éditer"
                      onClick={() => onEditFile(file)}
                      className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-amber-300"
                    >
                      <FilePenLine className="h-3.5 w-3.5" />
                    </button>
                  )}
                  <button
                    type="button"
                    title={`Ouvrir dans « ${folderLabel} »`}
                    onClick={() => onOpenFolder(file.folderId)}
                    className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
                  >
                    <FolderIcon className="h-3.5 w-3.5" />
                  </button>
                  <a
                    href={api.downloadUrl(file.id)}
                    title="Télécharger"
                    className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
                  >
                    <Download className="h-3.5 w-3.5" />
                  </a>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );

  const renderRecentActivityCard = () => (
    <section className="cloud-panel flex h-full flex-col overflow-hidden rounded-2xl border">
      <div className="flex items-center justify-between border-b border-slate-800/70 px-4 py-3.5 sm:px-5">
        <div className="flex items-center gap-2">
          <Activity className="h-4 w-4 text-sky-400" />
          <h2 className="text-sm font-semibold text-white">Activité récente</h2>
        </div>
        <button
          type="button"
          onClick={() => onOpenSettingsSection('activity')}
          className="text-[11px] font-medium text-sky-400 transition hover:text-sky-300"
        >
          Journal
        </button>
      </div>

      {recentAudit.length === 0 ? (
        <div className="flex flex-1 items-center justify-center px-4 py-8 text-center text-xs text-slate-500">
          Aucun événement enregistré.
        </div>
      ) : (
        <div className="divide-y divide-slate-800/60">
          {recentAudit.map((entry) => (
            <div key={entry.id} className="flex items-start gap-2.5 px-4 py-2.5 sm:px-5">
              <span
                className={`mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full ${
                  entry.ok ? 'bg-emerald-400' : 'bg-rose-400'
                }`}
              />
              <div className="min-w-0 flex-1">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-xs font-medium text-slate-200">
                    {AUDIT_LABELS[entry.action] ?? entry.action}
                  </span>
                  {isAdmin && entry.username && (
                    <span className="shrink-0 text-[10px] text-slate-500">{entry.username}</span>
                  )}
                </div>
                <div className="flex items-center justify-between gap-2 text-[10px] text-slate-500">
                  <span className="truncate">{entry.target || entry.ip || '—'}</span>
                  <span className="shrink-0">{formatDate(entry.createdAt)}</span>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );

  return (
    <div className="space-y-5">
      {/* En-tête & actions rapides */}
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div>
          <h1 className="flex items-center gap-2 text-base font-semibold text-white">
            <LayoutDashboard className="h-4.5 w-4.5 text-sky-400" />
            <span>Bonjour, {user.username}</span>
          </h1>
          <p className="text-xs text-slate-400">
            Vue d&apos;ensemble de votre espace {branding.appName}
            {counts.recentUploads7d > 0
              ? ` · ${counts.recentUploads7d} ajout${counts.recentUploads7d > 1 ? 's' : ''} ces 7 derniers jours`
              : ''}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => onOpenSettingsSection('dashboard')}
            title="Personnaliser le tableau de bord"
            className="cloud-panel flex items-center gap-1.5 rounded-xl border px-2.5 py-2 text-xs font-medium text-slate-300 transition hover:bg-slate-800/70 hover:text-white"
          >
            <SlidersHorizontal className="h-3.5 w-3.5 text-sky-400" />
            <span className="hidden sm:inline">Personnaliser</span>
          </button>
          <button
            type="button"
            onClick={() => void load(true)}
            disabled={refreshing}
            title="Actualiser"
            className="cloud-panel flex items-center justify-center rounded-xl border p-2 text-slate-300 transition hover:bg-slate-800/70 hover:text-white disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {!hasAnyWidget && (
        <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-400">
            <SlidersHorizontal className="h-5 w-5" />
          </div>
          <div className="text-sm font-medium text-slate-200">
            Tous les widgets du tableau de bord sont masqués
          </div>
          <p className="max-w-sm text-xs text-slate-400">
            Activez les compteurs et blocs que vous souhaitez voir dans les paramètres du tableau de
            bord.
          </p>
          <button
            type="button"
            onClick={() => onOpenSettingsSection('dashboard')}
            className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            <span>Configurer le tableau de bord</span>
          </button>
        </div>
      )}

      {/* Cartes KPI */}
      {kpiCount > 0 && (
        <div className={`grid gap-3 ${kpiGridClass}`}>
          {dash.kpiFiles && (
            <button
              type="button"
              onClick={() => onNavigateTab('files')}
              className="cloud-panel group flex flex-col justify-between gap-2 rounded-2xl border p-4 text-left transition hover:border-sky-500/40"
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-slate-400">Fichiers</span>
                <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
                  <FolderOpen className="h-4 w-4" />
                </div>
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-bold text-white">{counts.files}</span>
                <span className="text-xs text-slate-400">
                  · {counts.folders} dossier{counts.folders > 1 ? 's' : ''}
                </span>
              </div>
              <div className="flex items-center justify-between text-[11px] text-slate-500">
                <span>
                  {counts.recentUploads7d > 0
                    ? `+${counts.recentUploads7d} cette semaine`
                    : formatBytes(storage.activeBytes)}
                </span>
                <ArrowRight className="h-3 w-3 opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100" />
              </div>
            </button>
          )}

          {dash.kpiFavorites && (
            <button
              type="button"
              onClick={() => onNavigateTab('favorites')}
              className="cloud-panel group flex flex-col justify-between gap-2 rounded-2xl border p-4 text-left transition hover:border-amber-500/40"
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-slate-400">Favoris</span>
                <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400">
                  <Star className="h-4 w-4" />
                </div>
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-bold text-white">{counts.favorites}</span>
                <span className="text-xs text-slate-400">
                  élément{counts.favorites > 1 ? 's' : ''} épinglé{counts.favorites > 1 ? 's' : ''}
                </span>
              </div>
              <div className="flex items-center justify-between text-[11px] text-slate-500">
                <span>Accès rapide</span>
                <ArrowRight className="h-3 w-3 opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100" />
              </div>
            </button>
          )}

          {dash.kpiShares && (
            <button
              type="button"
              onClick={() => onNavigateTab('shares')}
              className="cloud-panel group flex flex-col justify-between gap-2 rounded-2xl border p-4 text-left transition hover:border-emerald-500/40"
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-slate-400">Partages actifs</span>
                <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
                  <Share2 className="h-4 w-4" />
                </div>
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-bold text-white">{counts.shares}</span>
                <span className="text-xs text-slate-400">lien{counts.shares > 1 ? 's' : ''}</span>
              </div>
              <div className="flex items-center justify-between text-[11px] text-slate-500">
                <span>
                  {counts.shareDownloads} téléchargement{counts.shareDownloads > 1 ? 's' : ''}
                </span>
                <ArrowRight className="h-3 w-3 opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100" />
              </div>
            </button>
          )}

          {dash.kpiTrash && (
            <button
              type="button"
              onClick={() => onNavigateTab('trash')}
              className="cloud-panel group flex flex-col justify-between gap-2 rounded-2xl border p-4 text-left transition hover:border-rose-500/40"
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-slate-400">Corbeille</span>
                <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-rose-500/15 text-rose-400">
                  <Trash2 className="h-4 w-4" />
                </div>
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-bold text-white">{counts.trash}</span>
                <span className="text-xs text-slate-400">{formatBytes(storage.trashBytes)}</span>
              </div>
              <div className="flex items-center justify-between text-[11px] text-slate-500">
                <span>Purge auto après {services.trashRetentionDays} j</span>
                <ArrowRight className="h-3 w-3 opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100" />
              </div>
            </button>
          )}
        </div>
      )}

      {/* Stockage & répartition (bandeau pleine largeur) */}
      {showStorage && (
        <section className="cloud-panel rounded-2xl border p-4 sm:p-5">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <HardDrive className="h-4 w-4 text-sky-400" />
              <h2 className="text-sm font-semibold text-white">Stockage &amp; répartition</h2>
            </div>
            <div className="flex items-center gap-2 text-xs">
              <span className="font-semibold text-white">{formatBytes(storage.usedBytes)}</span>
              <span className="text-slate-400">
                {storage.quotaBytes
                  ? `/ ${formatBytes(storage.quotaBytes)}`
                  : storage.diskTotalBytes && storage.diskTotalBytes > 0
                    ? `/ ${formatBytes(storage.diskTotalBytes)}`
                    : 'utilisés'}
              </span>
              {quotaPct !== null ? (
                <span
                  className={`rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold ${
                    quotaPct > 90
                      ? 'bg-rose-500/15 text-rose-300'
                      : 'bg-sky-500/15 text-sky-300'
                  }`}
                >
                  {quotaPct}%
                </span>
              ) : storage.diskFreeBytes !== undefined && storage.diskFreeBytes > 0 ? (
                <span className="rounded-md bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-slate-300">
                  {formatBytes(storage.diskFreeBytes)} libres
                </span>
              ) : null}
            </div>
          </div>

          {/* Barre segmentée par catégorie */}
          <div
            className={`flex h-2.5 w-full overflow-hidden rounded-full bg-slate-800/80 ${
              dash.storageCategories ? 'mb-4' : ''
            }`}
          >
            {storage.usedBytes === 0 ? (
              <div className="h-full w-full bg-slate-800/60" />
            ) : (
              <>
                {categories
                  .filter((c) => c.bytes > 0)
                  .map((c) => {
                    const pct = Math.max(1.5, (c.bytes / barBaseBytes) * 100);
                    const style = CATEGORY_STYLE[c.id] ?? CATEGORY_STYLE.other;
                    return (
                      <div
                        key={c.id}
                        title={`${c.label} : ${formatBytes(c.bytes)} (${c.count})`}
                        className={`h-full ${style.bar} transition-all`}
                        style={{ width: `${pct}%` }}
                      />
                    );
                  })}
                {storage.trashBytes > 0 && (
                  <div
                    title={`Corbeille : ${formatBytes(storage.trashBytes)}`}
                    className="h-full bg-rose-500/75 transition-all"
                    style={{
                      width: `${Math.max(1.5, (storage.trashBytes / barBaseBytes) * 100)}%`,
                    }}
                  />
                )}
              </>
            )}
          </div>

          {/* Légende détaillée */}
          {dash.storageCategories && (
            <div className={`grid gap-2 ${storageCatGridClass}`}>
              {categories.map((c) => {
                const style = CATEGORY_STYLE[c.id] ?? CATEGORY_STYLE.other;
                const muted = c.count === 0;
                return (
                  <div
                    key={c.id}
                    className={`rounded-xl border border-slate-800/70 bg-slate-950/35 px-2.5 py-2 ${
                      muted ? 'opacity-50' : ''
                    }`}
                  >
                    <div className="flex items-center gap-1.5 text-[11px] font-medium text-slate-300">
                      <span className={`h-2 w-2 shrink-0 rounded-full ${style.dot}`} />
                      <span className="truncate">{c.label}</span>
                    </div>
                    <div className="mt-1 flex items-baseline justify-between gap-1 text-[11px]">
                      <span className="font-semibold text-white">{formatBytes(c.bytes)}</span>
                      <span className="text-[10px] text-slate-500">{c.count}</span>
                    </div>
                  </div>
                );
              })}
              {storage.trashBytes > 0 && (
                <div className="rounded-xl border border-rose-500/20 bg-rose-500/5 px-2.5 py-2">
                  <div className="flex items-center gap-1.5 text-[11px] font-medium text-rose-300">
                    <span className="h-2 w-2 shrink-0 rounded-full bg-rose-500" />
                    <span className="truncate">Corbeille</span>
                  </div>
                  <div className="mt-1 flex items-baseline justify-between gap-1 text-[11px]">
                    <span className="font-semibold text-white">
                      {formatBytes(storage.trashBytes)}
                    </span>
                    <span className="text-[10px] text-rose-400/80">{counts.trash}</span>
                  </div>
                </div>
              )}
            </div>
          )}
        </section>
      )}

      {/* Fichiers récents & Activité récente (côte à côte si équilibrés, sinon pleine largeur) */}
      {canPairFilesAndActivity ? (
        <div className="grid gap-4 lg:grid-cols-2">
          {renderRecentFilesCard()}
          {renderRecentActivityCard()}
        </div>
      ) : (
        <>
          {showRecentFiles && renderRecentFilesCard()}
          {showRecentActivity && renderRecentActivityCard()}
        </>
      )}

      {/* Synchronisations */}
      {showSync && renderSyncCard()}

      {/* Sécurité & services (bandeau horizontal compact) */}
      {showServices && renderServicesCard()}

      {/* Bloc administration globale (visible uniquement pour les admins) */}
      {showAdmin && admin && (
        <section className="cloud-panel rounded-2xl border p-4 sm:p-5">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Users className="h-4 w-4 text-sky-400" />
              <h2 className="text-sm font-semibold text-white">
                Vue administrateur — Instance globale
              </h2>
            </div>
            <button
              type="button"
              onClick={() => onOpenSettingsSection('accounts')}
              className="flex items-center gap-1 text-xs font-medium text-sky-400 transition hover:text-sky-300"
            >
              <span>Gérer les comptes</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </button>
          </div>

          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6">
            <div className="rounded-xl border border-slate-800/70 bg-slate-950/35 px-3 py-2.5">
              <div className="text-[11px] text-slate-400">Utilisateurs</div>
              <div className="mt-0.5 text-lg font-bold text-white">{admin.totalUsers}</div>
            </div>
            <div className="rounded-xl border border-slate-800/70 bg-slate-950/35 px-3 py-2.5">
              <div className="text-[11px] text-slate-400">Fichiers actifs</div>
              <div className="mt-0.5 text-lg font-bold text-white">{admin.totalFiles}</div>
            </div>
            <div className="rounded-xl border border-slate-800/70 bg-slate-950/35 px-3 py-2.5">
              <div className="text-[11px] text-slate-400">Dossiers</div>
              <div className="mt-0.5 text-lg font-bold text-white">{admin.totalFolders}</div>
            </div>
            <div className="rounded-xl border border-slate-800/70 bg-slate-950/35 px-3 py-2.5">
              <div className="text-[11px] text-slate-400">Stockage total</div>
              <div className="mt-0.5 text-lg font-bold text-white">
                {formatBytes(admin.totalStorageBytes)}
              </div>
            </div>
            <div className="rounded-xl border border-slate-800/70 bg-slate-950/35 px-3 py-2.5">
              <div className="text-[11px] text-slate-400">Partages actifs</div>
              <div className="mt-0.5 text-lg font-bold text-white">{admin.totalShares}</div>
            </div>
            <div className="rounded-xl border border-slate-800/70 bg-slate-950/35 px-3 py-2.5">
              <div className="text-[11px] text-slate-400">Disponibilité</div>
              <div className="mt-0.5 text-lg font-bold text-emerald-400">
                {formatUptime(admin.uptimeSeconds)}
              </div>
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
