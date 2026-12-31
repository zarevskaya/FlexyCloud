import {
  Cloud,
  Database,
  FolderOpen,
  HardDrive,
  Images,
  LayoutDashboard,
  Lock,
  LogOut,
  Moon,
  PieChart,
  RefreshCw,
  Server,
  Settings,
  Share2,
  Star,
  Sun,
  Trash2,
  Users,
} from 'lucide-react';
import {
  Branding,
  S3MountSummary,
  SFTPMountSummary,
  User,
  WebDAVMountSummary,
} from '../api/client';
import { formatBytes } from '../utils/format';

export type DriveTabMode =
  | 'dashboard'
  | 'files'
  | 'photos'
  | 'favorites'
  | 'shared'
  | 'shares'
  | 'sync'
  | 'storage'
  | 'trash'
  | 'settings'
  | 's3'
  | 'sftp'
  | 'webdav';

interface DriveSidebarProps {
  user: User;
  branding: Branding;
  appVersion: string;
  tab: DriveTabMode;
  starredCount: number;
  trashCount: number;
  usedBytes: number;
  quotaBytes: number | null;
  diskTotalBytes: number;
  diskFreeBytes: number;
  s3Mounts: S3MountSummary[];
  activeMountId: string | null;
  sftpMounts: SFTPMountSummary[];
  activeSftpId: string | null;
  webdavMounts: WebDAVMountSummary[];
  activeWebdavId: string | null;
  onSelectTab: (tab: DriveTabMode) => void;
  onSelectS3: (id: string) => void;
  onSelectSftp: (id: string) => void;
  onSelectWebdav: (id: string) => void;
  onGoHome: () => void;
  isLightTheme: boolean;
  onToggleTheme: () => void;
  onLogout: () => void;
}

export function DriveSidebar({
  user,
  branding,
  appVersion,
  tab,
  starredCount,
  trashCount,
  usedBytes,
  quotaBytes,
  diskTotalBytes,
  diskFreeBytes,
  s3Mounts,
  activeMountId,
  sftpMounts,
  activeSftpId,
  webdavMounts,
  activeWebdavId,
  onSelectTab,
  onSelectS3,
  onSelectSftp,
  onSelectWebdav,
  onGoHome,
  isLightTheme,
  onToggleTheme,
  onLogout,
}: DriveSidebarProps) {
  const quotaPct =
    quotaBytes && quotaBytes > 0 ? Math.min(100, Math.round((usedBytes / quotaBytes) * 100)) : null;
  const hasDiskInfo = quotaPct === null && diskTotalBytes > 0;
  const cloudDiskPct = hasDiskInfo
    ? Math.min(100, usedBytes > 0 ? Math.max(2, (usedBytes / diskTotalBytes) * 100) : 0)
    : 0;
  const otherDiskBytes = hasDiskInfo
    ? Math.max(0, diskTotalBytes - diskFreeBytes - usedBytes)
    : 0;
  const otherDiskPct = hasDiskInfo
    ? Math.min(100 - cloudDiskPct, (otherDiskBytes / diskTotalBytes) * 100)
    : 0;
  const diskUsedPct = hasDiskInfo
    ? Math.min(100, Math.round(((diskTotalBytes - diskFreeBytes) / diskTotalBytes) * 100))
    : 0;
  const userInitial = (user.username?.[0] || 'U').toUpperCase();

  return (
    <>
      {/* ---------- SIDEBAR DESKTOP (lg+) ---------- */}
      <aside className="cloud-panel sticky top-0 hidden h-screen w-60 shrink-0 flex-col justify-between border-r p-4 lg:flex">
        <div className="space-y-5 overflow-y-auto">
          {/* Logo & nom du cloud */}
          <button
            type="button"
            onClick={onGoHome}
            className="flex w-full items-center gap-3 rounded-xl px-1.5 py-1 text-left transition hover:bg-slate-800/40"
          >
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400 shadow-xs">
              <Cloud className="h-5 w-5" />
            </div>
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-semibold text-white">{branding.appName}</div>
              <div className="truncate text-[11px] text-slate-400">{branding.subtitle}</div>
            </div>
          </button>

          {/* Navigation verticale */}
          <nav className="space-y-1">
            {(
              [
                { id: 'dashboard', label: 'Tableau de bord', Icon: LayoutDashboard },
                { id: 'files', label: 'Mes fichiers', Icon: FolderOpen },
                { id: 'photos', label: 'Photos', Icon: Images },
                { id: 'favorites', label: 'Favoris', Icon: Star, badge: starredCount },
                { id: 'shared', label: 'Partagés avec moi', Icon: Users },
                { id: 'shares', label: 'Partages', Icon: Share2 },
                { id: 'sync', label: 'Synchronisations', Icon: RefreshCw },
                { id: 'storage', label: 'Analyseur', Icon: PieChart },
                { id: 'trash', label: 'Corbeille', Icon: Trash2, badge: trashCount },
                { id: 'settings', label: 'Paramètres', Icon: Settings },
              ] as Array<{ id: DriveTabMode; label: string; Icon: typeof FolderOpen; badge?: number }>
            ).map(({ id, label, Icon, badge }) => {
              const active = tab === id;
              return (
                <button
                  key={id}
                  type="button"
                  onClick={() => onSelectTab(id)}
                  className={`flex w-full items-center justify-between rounded-xl px-3 py-2.5 text-xs font-medium transition ${
                    active
                      ? 'bg-sky-500/15 text-sky-300 ring-1 ring-inset ring-sky-500/25'
                      : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-100'
                  }`}
                >
                  <span className="flex items-center gap-2.5">
                    <Icon
                      strokeWidth={1.8}
                      className={`h-4 w-4 ${active ? 'text-sky-400' : 'text-slate-500'}`}
                    />
                    <span>{label}</span>
                  </span>
                  {badge !== undefined && badge > 0 && (
                    <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-semibold text-slate-300">
                      {badge}
                    </span>
                  )}
                </button>
              );
            })}
          </nav>

          {/* Montages externes S3, SFTP & WebDAV */}
          {(s3Mounts.length > 0 || sftpMounts.length > 0 || webdavMounts.length > 0) && (
            <div className="space-y-1 border-t border-slate-800/70 pt-3">
              <div className="px-2.5 pb-1 text-[10px] font-semibold tracking-wider text-slate-500 uppercase">
                Stockages externes
              </div>
              {s3Mounts.map((m) => {
                const active = tab === 's3' && activeMountId === m.id;
                return (
                  <button
                    key={`s3-${m.id}`}
                    type="button"
                    onClick={() => onSelectS3(m.id)}
                    className={`flex w-full items-center justify-between gap-2 rounded-xl px-3 py-2 text-xs font-medium transition ${
                      active
                        ? 'bg-cyan-500/15 text-cyan-300 ring-1 ring-inset ring-cyan-500/25'
                        : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-100'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <Database
                        className={`h-4 w-4 shrink-0 ${active ? 'text-cyan-400' : 'text-slate-500'}`}
                      />
                      <span className="truncate">{m.name}</span>
                    </span>
                    {m.readOnly && <Lock className="h-3 w-3 shrink-0 text-amber-400/80" />}
                  </button>
                );
              })}
              {sftpMounts.map((m) => {
                const active = tab === 'sftp' && activeSftpId === m.id;
                return (
                  <button
                    key={`sftp-${m.id}`}
                    type="button"
                    onClick={() => onSelectSftp(m.id)}
                    className={`flex w-full items-center justify-between gap-2 rounded-xl px-3 py-2 text-xs font-medium transition ${
                      active
                        ? 'bg-indigo-500/15 text-indigo-300 ring-1 ring-inset ring-indigo-500/25'
                        : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-100'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <Server
                        className={`h-4 w-4 shrink-0 ${active ? 'text-indigo-400' : 'text-slate-500'}`}
                      />
                      <span className="truncate">{m.name}</span>
                    </span>
                    {m.readOnly && <Lock className="h-3 w-3 shrink-0 text-amber-400/80" />}
                  </button>
                );
              })}
              {webdavMounts.map((m) => {
                const active = tab === 'webdav' && activeWebdavId === m.id;
                return (
                  <button
                    key={`webdav-${m.id}`}
                    type="button"
                    onClick={() => onSelectWebdav(m.id)}
                    className={`flex w-full items-center justify-between gap-2 rounded-xl px-3 py-2 text-xs font-medium transition ${
                      active
                        ? 'bg-teal-500/15 text-teal-300 ring-1 ring-inset ring-teal-500/25'
                        : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-100'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <Cloud
                        className={`h-4 w-4 shrink-0 ${active ? 'text-teal-400' : 'text-slate-500'}`}
                      />
                      <span className="truncate">{m.name}</span>
                    </span>
                    {m.readOnly && <Lock className="h-3 w-3 shrink-0 text-amber-400/80" />}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {/* Bas de sidebar : Stockage + Compte */}
        <div className="space-y-3 border-t border-slate-800/70 pt-4">
          <div
            className="rounded-xl border border-slate-800/70 bg-slate-950/40 p-3"
            title={
              hasDiskInfo
                ? `Cloud : ${formatBytes(usedBytes)} · Libre : ${formatBytes(diskFreeBytes)} · Disque : ${formatBytes(diskTotalBytes)} (${diskUsedPct}% occupé)`
                : undefined
            }
          >
            <div className="mb-1.5 flex items-center justify-between gap-2 text-[11px]">
              <span className="flex items-center gap-1.5 font-medium text-slate-300">
                <HardDrive className="h-3.5 w-3.5 text-sky-400" />
                Stockage
              </span>
              {quotaPct !== null ? (
                <span className="font-mono text-[10px] text-slate-400">{quotaPct}%</span>
              ) : hasDiskInfo ? (
                <span className="font-mono text-[10px] text-slate-400">
                  {formatBytes(diskFreeBytes)} libres
                </span>
              ) : null}
            </div>
            <div className="cloud-progress mb-1.5 flex h-1.5 w-full">
              {quotaPct !== null ? (
                <i
                  className={`cloud-progress-fill ${
                    quotaPct > 90 ? 'is-danger' : ''
                  }`}
                  style={{ width: `${usedBytes > 0 ? Math.max(4, quotaPct) : 0}%` }}
                />
              ) : hasDiskInfo ? (
                <>
                  {cloudDiskPct > 0 && (
                    <i
                      className="cloud-progress-fill"
                      style={{ width: `${cloudDiskPct}%`, borderRadius: 0 }}
                    />
                  )}
                  {otherDiskPct > 0 && (
                    <div
                      className={`h-full transition-all ${
                        diskUsedPct > 90 ? 'bg-rose-500/70' : 'bg-slate-600/75'
                      }`}
                      style={{ width: `${otherDiskPct}%` }}
                    />
                  )}
                </>
              ) : (
                <i
                  className="cloud-progress-fill"
                  style={{ width: usedBytes > 0 ? '12%' : '0%' }}
                />
              )}
            </div>
            <div className="text-[11px] text-slate-400">
              <span className="font-medium text-slate-200">{formatBytes(usedBytes)}</span>
              {quotaBytes
                ? ` / ${formatBytes(quotaBytes)}`
                : hasDiskInfo
                  ? ` / ${formatBytes(diskTotalBytes)}`
                  : ' utilisés'}
            </div>
          </div>

          <div className="flex items-center justify-between gap-2 px-1">
            <div className="flex min-w-0 items-center gap-2.5">
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-sky-500/20 text-xs font-semibold text-sky-300">
                {userInitial}
              </div>
              <div className="min-w-0">
                <div className="truncate text-xs font-medium text-white">{user.username}</div>
                <div className="text-[10px] text-slate-500">
                  {user.role === 'admin' ? 'Administrateur' : 'Utilisateur'}
                </div>
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1">
              <button
                type="button"
                onClick={onToggleTheme}
                title={isLightTheme ? 'Passer en mode sombre' : 'Passer en mode clair'}
                aria-label={isLightTheme ? 'Passer en mode sombre' : 'Passer en mode clair'}
                className="rounded-lg p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
              >
                {isLightTheme ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
              </button>
              <button
                type="button"
                onClick={onLogout}
                title="Se déconnecter"
                className="rounded-lg p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
              >
                <LogOut className="h-4 w-4" />
              </button>
            </div>
          </div>
          <div className="pt-1 text-center font-mono text-[10px] text-slate-500/80">
            v{appVersion}
          </div>
        </div>
      </aside>

      {/* ---------- EN-TÊTE MOBILE / TABLETTE (< lg) ---------- */}
      <header className="cloud-panel sticky top-0 z-30 w-full border-b lg:hidden">
        {/* Ligne 1 : Marque + actions rapides (thème, déconnexion) */}
        <div className="flex items-center justify-between gap-2 px-3 py-2.5 sm:px-4">
          <button
            type="button"
            onClick={onGoHome}
            className="flex min-w-0 items-center gap-2.5 text-left"
          >
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
              <Cloud className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <div className="truncate text-sm font-semibold text-white">{branding.appName}</div>
              <div className="truncate text-[10px] text-slate-400 sm:hidden">
                {formatBytes(usedBytes)}
                {quotaBytes ? ` / ${formatBytes(quotaBytes)}` : ' utilisés'}
              </div>
            </div>
          </button>

          <div className="flex shrink-0 items-center gap-1.5">
            <span className="hidden items-center gap-1.5 rounded-xl border border-slate-800/80 bg-slate-950/40 px-2.5 py-1.5 text-[11px] text-slate-300 sm:inline-flex">
              <span className="flex h-4 w-4 items-center justify-center rounded-full bg-sky-500/20 text-[10px] font-semibold text-sky-300">
                {userInitial}
              </span>
              <span className="max-w-28 truncate">{user.username}</span>
            </span>
            <button
              type="button"
              onClick={onToggleTheme}
              title={isLightTheme ? 'Passer en mode sombre' : 'Passer en mode clair'}
              aria-label={isLightTheme ? 'Passer en mode sombre' : 'Passer en mode clair'}
              className="rounded-xl border border-slate-800 bg-slate-950/40 p-2 text-slate-300 transition hover:bg-slate-800/70 hover:text-white"
            >
              {isLightTheme ? <Moon className="h-4 w-4" /> : <Sun className="h-4 w-4" />}
            </button>
            <button
              type="button"
              onClick={onLogout}
              title="Se déconnecter"
              aria-label="Se déconnecter"
              className="rounded-xl border border-slate-800 bg-slate-950/40 p-2 text-slate-300 transition hover:bg-slate-800/70 hover:text-white"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Ligne 2 : Navigation principale scrollable sans jamais élargir la page */}
        <nav
          aria-label="Navigation principale"
          className="cloud-no-scrollbar flex items-center gap-1.5 overflow-x-auto border-t border-slate-800/60 px-3 py-2 sm:px-4"
        >
          {(
            [
              { id: 'dashboard', label: 'Accueil', Icon: LayoutDashboard },
              { id: 'files', label: 'Fichiers', Icon: FolderOpen },
              { id: 'photos', label: 'Photos', Icon: Images },
              { id: 'favorites', label: 'Favoris', Icon: Star, badge: starredCount },
              { id: 'shared', label: 'Reçus', Icon: Users },
              { id: 'shares', label: 'Partages', Icon: Share2 },
              { id: 'sync', label: 'Sync', Icon: RefreshCw },
              { id: 'storage', label: 'Analyseur', Icon: PieChart },
              { id: 'trash', label: 'Corbeille', Icon: Trash2, badge: trashCount },
              { id: 'settings', label: 'Paramètres', Icon: Settings },
            ] as Array<{ id: DriveTabMode; label: string; Icon: typeof FolderOpen; badge?: number }>
          ).map(({ id, label, Icon, badge }) => {
            const active = tab === id;
            const isFav = id === 'favorites';
            return (
              <button
                key={id}
                type="button"
                onClick={() => onSelectTab(id)}
                aria-current={active ? 'page' : undefined}
                className={`flex shrink-0 items-center gap-1.5 rounded-xl border px-2.5 py-1.5 text-xs font-medium transition ${
                  active
                    ? isFav
                      ? 'border-amber-500/40 bg-amber-500/15 text-amber-300'
                      : 'border-sky-500/45 bg-sky-500/15 text-sky-300'
                    : 'border-slate-800/80 bg-slate-950/45 text-slate-400 hover:border-slate-700 hover:text-slate-200'
                }`}
              >
                <Icon
                  className={`h-3.5 w-3.5 shrink-0 ${
                    active
                      ? isFav
                        ? 'fill-amber-400 text-amber-400'
                        : 'text-sky-400'
                      : 'text-slate-500'
                  }`}
                />
                <span>{label}</span>
                {badge !== undefined && badge > 0 && (
                  <span className="rounded-full bg-slate-800 px-1.5 py-0.2 text-[10px] font-semibold text-slate-200">
                    {badge}
                  </span>
                )}
              </button>
            );
          })}
        </nav>

        {(s3Mounts.length > 0 || sftpMounts.length > 0 || webdavMounts.length > 0) && (
          <div className="cloud-no-scrollbar flex items-center gap-1.5 overflow-x-auto border-t border-slate-800/60 px-3 py-1.5 sm:px-4">
            <span className="shrink-0 text-[10px] font-semibold text-slate-500 uppercase">
              Externes :
            </span>
            {s3Mounts.map((m) => {
              const active = tab === 's3' && activeMountId === m.id;
              return (
                <button
                  key={`ms3-${m.id}`}
                  type="button"
                  onClick={() => onSelectS3(m.id)}
                  className={`flex shrink-0 items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11px] font-medium ${
                    active
                      ? 'border-cyan-500/40 bg-cyan-500/15 text-cyan-200'
                      : 'border-slate-800 bg-slate-950/50 text-slate-300'
                  }`}
                >
                  <Database className="h-3 w-3 text-cyan-400" />
                  <span>{m.name}</span>
                </button>
              );
            })}
            {sftpMounts.map((m) => {
              const active = tab === 'sftp' && activeSftpId === m.id;
              return (
                <button
                  key={`msftp-${m.id}`}
                  type="button"
                  onClick={() => onSelectSftp(m.id)}
                  className={`flex shrink-0 items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11px] font-medium ${
                    active
                      ? 'border-indigo-500/40 bg-indigo-500/15 text-indigo-200'
                      : 'border-slate-800 bg-slate-950/50 text-slate-300'
                  }`}
                >
                  <Server className="h-3 w-3 text-indigo-400" />
                  <span>{m.name}</span>
                </button>
              );
            })}
            {webdavMounts.map((m) => {
              const active = tab === 'webdav' && activeWebdavId === m.id;
              return (
                <button
                  key={`mwebdav-${m.id}`}
                  type="button"
                  onClick={() => onSelectWebdav(m.id)}
                  className={`flex shrink-0 items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11px] font-medium ${
                    active
                      ? 'border-teal-500/40 bg-teal-500/15 text-teal-200'
                      : 'border-slate-800 bg-slate-950/50 text-slate-300'
                  }`}
                >
                  <Cloud className="h-3 w-3 text-teal-400" />
                  <span>{m.name}</span>
                </button>
              );
            })}
          </div>
        )}
      </header>
    </>
  );
}
