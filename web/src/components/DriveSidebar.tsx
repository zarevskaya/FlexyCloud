import {
  Cloud,
  Database,
  FilePlus2,
  FolderOpen,
  FolderPlus,
  FolderUp,
  HardDrive,
  LayoutDashboard,
  Lock,
  LogOut,
  Server,
  Settings,
  Share2,
  Star,
  Trash2,
  Upload,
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
  | 'favorites'
  | 'shares'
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
  onTriggerUploadFiles: () => void;
  onTriggerUploadFolder: () => void;
  onTriggerNewFolder: () => void;
  onTriggerNewNote: () => void;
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
  onTriggerUploadFiles,
  onTriggerUploadFolder,
  onTriggerNewFolder,
  onTriggerNewNote,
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
              <div className="flex items-center gap-1.5">
                <span className="truncate text-sm font-semibold text-white">{branding.appName}</span>
                <span className="shrink-0 rounded-md bg-slate-800/80 px-1.5 py-0.5 font-mono text-[9px] font-medium text-slate-400">
                  v{appVersion}
                </span>
              </div>
              <div className="truncate text-[11px] text-slate-400">{branding.subtitle}</div>
            </div>
          </button>

          {/* Boutons rapides d'action */}
          <div className="space-y-2">
            <button
              type="button"
              onClick={onTriggerUploadFiles}
              className="flex w-full items-center justify-center gap-2 rounded-xl bg-sky-500 px-3.5 py-2.5 text-xs font-semibold text-slate-950 shadow-sm transition hover:bg-sky-400"
            >
              <Upload className="h-4 w-4" />
              <span>Importer des fichiers</span>
            </button>
            <div className="grid grid-cols-3 gap-1.5">
              <button
                type="button"
                title="Nouveau dossier"
                onClick={onTriggerNewFolder}
                className="flex flex-col items-center justify-center gap-1 rounded-xl border border-slate-700/70 bg-slate-950/40 px-1.5 py-2 text-[10px] font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FolderPlus className="h-3.5 w-3.5 text-sky-400" />
                <span>Dossier</span>
              </button>
              <button
                type="button"
                title="Nouvelle note / fichier texte ou Markdown"
                onClick={onTriggerNewNote}
                className="flex flex-col items-center justify-center gap-1 rounded-xl border border-slate-700/70 bg-slate-950/40 px-1.5 py-2 text-[10px] font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FilePlus2 className="h-3.5 w-3.5 text-amber-400" />
                <span>Note</span>
              </button>
              <button
                type="button"
                onClick={onTriggerUploadFolder}
                title="Importer un dossier complet"
                className="flex flex-col items-center justify-center gap-1 rounded-xl border border-slate-700/70 bg-slate-950/40 px-1.5 py-2 text-[10px] font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FolderUp className="h-3.5 w-3.5 text-emerald-400" />
                <span>Importer</span>
              </button>
            </div>
          </div>

          {/* Navigation verticale */}
          <nav className="space-y-1">
            {(
              [
                { id: 'dashboard', label: 'Tableau de bord', Icon: LayoutDashboard },
                { id: 'files', label: 'Mes fichiers', Icon: FolderOpen },
                { id: 'favorites', label: 'Favoris', Icon: Star, badge: starredCount },
                { id: 'shares', label: 'Partages', Icon: Share2 },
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
      </aside>

      {/* ---------- EN-TÊTE MOBILE / TABLETTE (< lg) ---------- */}
      <header className="cloud-panel sticky top-0 z-30 border-b lg:hidden">
        <div className="mx-auto flex items-center justify-between gap-3 px-4 py-3">
          <button type="button" onClick={onGoHome} className="flex items-center gap-2 text-left">
            <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
              <Cloud className="h-4 w-4" />
            </div>
            <span className="hidden text-sm font-semibold text-white sm:inline">
              {branding.appName}
            </span>
          </button>

          <div className="flex items-center gap-1 rounded-xl border border-slate-800 bg-slate-950/50 p-1">
            <button
              type="button"
              onClick={() => onSelectTab('dashboard')}
              className={`rounded-lg p-1.5 text-xs ${
                tab === 'dashboard' ? 'bg-slate-800 text-sky-300' : 'text-slate-400'
              }`}
              title="Tableau de bord"
            >
              <LayoutDashboard className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={() => onSelectTab('files')}
              className={`rounded-lg px-2.5 py-1.5 text-xs font-medium ${
                tab === 'files' ? 'bg-slate-800 text-white' : 'text-slate-400'
              }`}
            >
              Fichiers
            </button>
            <button
              type="button"
              onClick={() => onSelectTab('favorites')}
              className={`flex items-center gap-1 rounded-lg p-1.5 text-xs ${
                tab === 'favorites' ? 'bg-slate-800 text-amber-300' : 'text-slate-400'
              }`}
              title="Favoris"
            >
              <Star className={`h-4 w-4 ${tab === 'favorites' ? 'fill-amber-400 text-amber-400' : ''}`} />
              {starredCount > 0 && (
                <span className="rounded-full bg-slate-700 px-1.5 text-[10px] text-slate-200">
                  {starredCount}
                </span>
              )}
            </button>
            <button
              type="button"
              onClick={() => onSelectTab('shares')}
              className={`rounded-lg p-1.5 text-xs ${
                tab === 'shares' ? 'bg-slate-800 text-white' : 'text-slate-400'
              }`}
              title="Partages"
            >
              <Share2 className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={() => onSelectTab('trash')}
              className={`flex items-center gap-1 rounded-lg p-1.5 text-xs ${
                tab === 'trash' ? 'bg-slate-800 text-white' : 'text-slate-400'
              }`}
              title="Corbeille"
            >
              <Trash2 className="h-4 w-4" />
              {trashCount > 0 && (
                <span className="rounded-full bg-slate-700 px-1.5 text-[10px] text-slate-200">
                  {trashCount}
                </span>
              )}
            </button>
            <button
              type="button"
              onClick={() => onSelectTab('settings')}
              className={`rounded-lg p-1.5 text-xs ${
                tab === 'settings' ? 'bg-slate-800 text-white' : 'text-slate-400'
              }`}
              title="Paramètres"
            >
              <Settings className="h-4 w-4" />
            </button>
          </div>

          <button
            type="button"
            onClick={onLogout}
            title="Se déconnecter"
            className="rounded-xl border border-slate-800 bg-slate-950/40 p-2 text-slate-300"
          >
            <LogOut className="h-4 w-4" />
          </button>
        </div>

        {(s3Mounts.length > 0 || sftpMounts.length > 0 || webdavMounts.length > 0) && (
          <div className="flex items-center gap-1.5 overflow-x-auto border-t border-slate-800/60 px-4 py-2">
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
