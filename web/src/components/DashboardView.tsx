import { useCallback, useEffect, useRef, useState } from 'react';
import {
  Activity,
  ArrowRight,
  Clock,
  Cloud,
  Database,
  Download,
  Eye,
  FilePenLine,
  FilePlus2,
  Folder as FolderIcon,
  FolderOpen,
  FolderPlus,
  HardDrive,
  KeyRound,
  LayoutDashboard,
  RefreshCw,
  Server,
  Settings,
  Share2,
  ShieldCheck,
  ShieldOff,
  SlidersHorizontal,
  Star,
  Trash2,
  Upload,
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
  onNavigateTab: (tab: 'files' | 'favorites' | 'shares' | 'trash' | 'settings') => void;
  onOpenSettingsSection: (
    section: 'appearance' | 'dashboard' | 'security' | 'activity' | 'accounts' | 'services',
  ) => void;
  onOpenFolder: (folderId: string | null) => void;
  onPreviewFile: (file: FileRecord) => void;
  onEditFile: (file: FileRecord) => void;
  onTriggerUpload: () => void;
  onTriggerNewFolder: () => void;
  onTriggerNewNote: () => void;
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
  onTriggerUpload,
  onTriggerNewFolder,
  onTriggerNewNote,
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

  const { storage, counts, categories, services, admin, recentFiles, folderPaths, recentAudit } =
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
  const hasAnyWidget =
    kpiCount > 0 ||
    dash.storage ||
    dash.recentFiles ||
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

        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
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
          {dash.quickActions && (
            <>
              <button
                type="button"
                onClick={onTriggerUpload}
                className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-2 text-xs font-semibold text-slate-950 shadow-xs transition hover:bg-sky-400"
              >
                <Upload className="h-3.5 w-3.5" />
                <span>Importer</span>
              </button>
              <button
                type="button"
                onClick={onTriggerNewFolder}
                className="cloud-panel flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FolderPlus className="h-3.5 w-3.5 text-sky-400" />
                <span>Dossier</span>
              </button>
              <button
                type="button"
                onClick={onTriggerNewNote}
                className="cloud-panel flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FilePlus2 className="h-3.5 w-3.5 text-amber-400" />
                <span>Note</span>
              </button>
            </>
          )}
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
