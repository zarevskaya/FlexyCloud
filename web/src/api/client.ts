export interface User {
  id: string;
  username: string;
  authProvider: string;
  role: string;
  quotaBytes: number | null;
  createdAt: number;
  totpEnabled: boolean;
}

export interface Folder {
  id: string;
  parentId: string | null;
  name: string;
  color?: string | null;
  starred?: boolean;
  createdAt: number;
  deletedAt?: number | null;
}

export interface FileRecord {
  id: string;
  folderId: string | null;
  name: string;
  size: number;
  mimeType: string;
  sha256: string;
  starred?: boolean;
  createdAt: number;
  deletedAt?: number | null;
}

export type TagColor = 'sky' | 'emerald' | 'amber' | 'rose' | 'violet' | 'cyan' | 'indigo' | 'slate';

export interface FileTag {
  id: string;
  name: string;
  color: TagColor;
  createdAt: number;
}

export interface FileVersion {
  id: string;
  fileId: string;
  size: number;
  mimeType: string;
  sha256: string;
  createdAt: number;
}

export interface SearchFilters {
  type?: '' | 'image' | 'video' | 'audio' | 'pdf' | 'archive' | 'doc';
  tag?: string;
  days?: '' | '7' | '30' | '90';
  size?: '' | 'small' | 'medium' | 'large';
}

export interface InstanceLimits {
  maxUploadMB: number;
  envMaxUploadMB: number;
  defaultTrashRetentionDays: number;
  envTrashRetentionDays: number;
}

export interface ConfigRestoreSummary {
  settingsRestored: number;
  usersRestored: number;
  s3Restored: number;
  sftpRestored: number;
  webdavRestored: number;
}

export interface AntivirusConfig {
  enabled: boolean;
  mode: 'local' | 'clamd';
  host: string;
  scanOnUpload: boolean;
  schedule: 'off' | 'daily' | 'weekly';
  scheduleHour: number;
  notifyOnThreat: boolean;
  notifyOnScanSummary: boolean;
}

export interface AntivirusFinding {
  fileId: string;
  fileName: string;
  signature: string;
  foundAt: number;
}

export interface AntivirusStatusResponse {
  config: AntivirusConfig;
  report: {
    lastScanAt: number;
    scanned: number;
    infected: number;
    error?: string;
    findings: AntivirusFinding[];
  };
  running: boolean;
  updatingDb: boolean;
  localAvailable: boolean;
  localVersion: string;
  signaturesReady: boolean;
  signaturesUpdated: number;
}

export interface NotifyConfigView {
  enabled: boolean;
  channel: 'webhook' | 'gotify' | 'ntfy' | 'discord';
  url: string;
  hasToken: boolean;
  alertAntivirus: boolean;
}

export interface AuthStatus {
  version?: string;
  setup: boolean;
  loggedIn: boolean;
  user: User | null;
  preferences?: UserPreferences | null;
  branding?: Branding | null;
}

export type BackgroundPreset =
  | 'none'
  | 'aurora'
  | 'mesh'
  | 'grid'
  | 'sunset'
  | 'ocean'
  | 'forest'
  | 'cosmos'
  | 'dots'
  | 'custom';

export type AnimationPreset =
  | 'none'
  | 'aurora-flow'
  | 'starfield'
  | 'particles'
  | 'waves'
  | 'meteor'
  | 'pulse-rings'
  | 'bokeh'
  | 'matrix-rain'
  | 'prism'
  | 'snow';

export type SurfaceTint =
  | 'default'
  | 'accent'
  | 'navy'
  | 'indigo'
  | 'emerald'
  | 'amber'
  | 'rose'
  | 'carbon';

export interface DashboardPreferences {
  quickActions: boolean;
  kpiFiles: boolean;
  kpiFavorites: boolean;
  kpiShares: boolean;
  kpiTrash: boolean;
  storage: boolean;
  storageCategories: boolean;
  recentFiles: boolean;
  recentFilesLimit: number;
  services: boolean;
  recentActivity: boolean;
  recentActivityLimit: number;
  adminOverview: boolean;
}

export type DarkAmbiance = 'graphite' | 'nuit' | 'moka' | 'noir';

export type ProgressFx = 'aucun' | 'shimmer' | 'pulse' | 'rayures' | 'flux' | 'neon';

export type FilesLayout = 'centered' | 'full' | 'split';
export type FilesClickBehavior = 'resume' | 'root';

export interface UserPreferences {
  theme: 'dark' | 'midnight' | 'light' | 'system';
  ambiance: DarkAmbiance;
  accent: 'sky' | 'violet' | 'emerald' | 'cyan' | 'indigo' | 'amber' | 'rose' | 'slate';
  folderColor: 'accent' | 'amber' | 'sky' | 'violet' | 'emerald' | 'rose' | 'cyan' | 'slate';
  surfaceTint: SurfaceTint;
  density: 'comfortable' | 'compact';
  defaultView: 'list' | 'grid';
  filesLayout: FilesLayout;
  filesClickBehavior: FilesClickBehavior;
  showPreviews: boolean;
  trashAutoEmpty: boolean;
  trashRetentionDays: number;
  startTab: 'dashboard' | 'files' | 'favorites' | 'shares' | 'trash';
  background: BackgroundPreset;
  animation: AnimationPreset;
  cardOpacity: number;
  bgBlur: number;
  bgDim: number;
  progress: ProgressFx;
  uiGlow: boolean;
  hasWallpaper: boolean;
  dashboard: DashboardPreferences;
}

export type UserPreferencesPatch = Partial<Omit<UserPreferences, 'dashboard'>> & {
  dashboard?: Partial<DashboardPreferences>;
};

export interface Branding {
  appName: string;
  subtitle: string;
  loginOpacity: number;
  loginBlur: number;
  loginDim: number;
  loginGlow: boolean;
  loginBackground: BackgroundPreset;
  loginAnimation: AnimationPreset;
  loginAccent: UserPreferences['accent'];
  hasLoginBg: boolean;
  loginBgVersion?: string;
}

export interface ListResponse {
  folder: Folder | null;
  breadcrumbs: Folder[];
  folders: Folder[];
  files: FileRecord[];
  usedBytes: number;
  quotaBytes: number | null;
  diskTotalBytes?: number;
  diskFreeBytes?: number;
  trashCount: number;
  starredCount?: number;
}

export interface FavoritesResponse {
  folders: Folder[];
  files: FileRecord[];
  folderPaths: Record<string, string>;
  count: number;
}

export interface AppPassword {
  id: string;
  name: string;
  prefix: string;
  scope: string;
  createdAt: number;
  lastUsedAt: number | null;
}

export interface AppPasswordsResponse {
  webdavEnabled: boolean;
  canToggleWebDAV: boolean;
  passwords: AppPassword[];
}

export type S3Visibility = 'private' | 'all' | 'user';

export interface S3MountSummary {
  id: string;
  name: string;
  readOnly: boolean;
  visibility: S3Visibility;
}

export interface S3MountAdmin {
  id: string;
  ownerId: string;
  name: string;
  endpoint: string;
  bucket: string;
  region: string;
  prefix: string;
  accessKey: string;
  pathStyle: boolean;
  skipTlsVerify: boolean;
  readOnly: boolean;
  enabled: boolean;
  visibility: S3Visibility;
  targetUserId?: string | null;
  targetUsername?: string;
  createdAt: number;
}

export interface S3MountPayload {
  mountId?: string;
  name: string;
  endpoint: string;
  bucket: string;
  region: string;
  prefix: string;
  accessKey: string;
  secretKey: string;
  pathStyle: boolean;
  skipTlsVerify: boolean;
  readOnly: boolean;
  enabled: boolean;
  visibility: S3Visibility;
  targetUserId: string | null;
}

export interface S3FolderItem {
  name: string;
  prefix: string;
}

export interface S3ObjectItem {
  name: string;
  key: string;
  size: number;
  lastModified: number;
  etag: string;
}

export interface S3ListResponse {
  mount: S3MountSummary;
  prefix: string;
  folders: S3FolderItem[];
  objects: S3ObjectItem[];
}

export interface SFTPMountSummary {
  id: string;
  name: string;
  readOnly: boolean;
  visibility: S3Visibility;
}

export interface SFTPMountAdmin {
  id: string;
  ownerId: string;
  name: string;
  host: string;
  port: number;
  username: string;
  basePath: string;
  authType: 'key' | 'password';
  hasPassphrase: boolean;
  hostFingerprint: string;
  readOnly: boolean;
  enabled: boolean;
  visibility: S3Visibility;
  targetUserId?: string | null;
  targetUsername?: string;
  createdAt: number;
}

export interface SFTPMountPayload {
  mountId?: string;
  name: string;
  host: string;
  port: number;
  username: string;
  basePath: string;
  authType: 'key' | 'password';
  secret: string;
  passphrase: string;
  clearPassphrase?: boolean;
  hostFingerprint: string;
  readOnly: boolean;
  enabled: boolean;
  visibility: S3Visibility;
  targetUserId: string | null;
}

export interface SFTPEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  modTime: number;
}

export interface SFTPListResponse {
  mount: SFTPMountSummary;
  path: string;
  entries: SFTPEntry[];
}

export interface WebDAVMountAdmin {
  id: string;
  ownerId: string;
  name: string;
  endpoint: string;
  basePath: string;
  username: string;
  hasPassword: boolean;
  skipTlsVerify: boolean;
  readOnly: boolean;
  enabled: boolean;
  visibility: S3Visibility;
  targetUserId?: string | null;
  targetUsername?: string;
  createdAt: number;
}

export interface WebDAVMountSummary {
  id: string;
  name: string;
  readOnly: boolean;
  visibility: S3Visibility;
}

export interface WebDAVMountPayload {
  mountId?: string;
  name: string;
  endpoint: string;
  basePath: string;
  username: string;
  password: string;
  clearPassword?: boolean;
  skipTlsVerify: boolean;
  readOnly: boolean;
  enabled: boolean;
  visibility: S3Visibility;
  targetUserId: string | null;
}

export interface WebDAVEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  modTime: number;
  contentType?: string;
}

export interface WebDAVListResponse {
  mount: WebDAVMountSummary;
  path: string;
  entries: WebDAVEntry[];
}

export interface TrashResponse {
  folders: Folder[];
  files: FileRecord[];
  totalBytes: number;
  count: number;
}

export interface SearchResponse {
  query: string;
  folders: Folder[];
  files: FileRecord[];
  folderPaths: Record<string, string>;
}

export interface ShareRecord {
  id: string;
  token: string;
  fileId?: string | null;
  folderId?: string | null;
  hasPassword: boolean;
  expiresAt: number | null;
  maxDownloads: number | null;
  downloads: number;
  createdAt: number;
  kind: 'file' | 'folder';
  itemName: string;
  itemSize: number;
}

export interface PublicShareFile {
  id: string;
  name: string;
  relPath: string;
  size: number;
  mimeType: string;
  canPreview: boolean;
}

export interface PublicShareInfo {
  kind: 'file' | 'folder';
  name: string;
  hasPassword: boolean;
  unlocked: boolean;
  expiresAt: number | null;
  downloads: number;
  maxDownloads: number | null;
  size?: number;
  mimeType?: string;
  canPreview?: boolean;
  files?: PublicShareFile[];
}

export interface SessionView {
  id: string;
  ip: string;
  userAgent: string;
  createdAt: number;
  lastSeenAt: number;
  expiresAt: number;
  current: boolean;
}

export interface AdminUserSummary {
  id: string;
  username: string;
  role: 'admin' | 'user';
  quotaBytes: number | null;
  usedBytes: number;
  totpEnabled: boolean;
  createdAt: number;
}

export interface AuditEntry {
  id: number;
  userId?: string | null;
  username: string;
  action: string;
  target: string;
  ip: string;
  ok: boolean;
  createdAt: number;
}

export interface AuditResponse {
  scope: 'self' | 'all';
  entries: AuditEntry[];
  trashRetentionDays: number;
}

export interface DashboardCategoryStat {
  id: string;
  label: string;
  count: number;
  bytes: number;
}

export interface DashboardModuleStatus {
  enabled: boolean;
  total: number;
  active: number;
  accessible: number;
}

export interface DashboardAdminSummary {
  totalUsers: number;
  totalFiles: number;
  totalFolders: number;
  totalStorageBytes: number;
  totalShares: number;
  uptimeSeconds: number;
}

export interface DashboardResponse {
  storage: {
    usedBytes: number;
    activeBytes: number;
    trashBytes: number;
    quotaBytes: number | null;
    diskTotalBytes?: number;
    diskFreeBytes?: number;
  };
  counts: {
    files: number;
    folders: number;
    favorites: number;
    shares: number;
    shareDownloads: number;
    trash: number;
    recentUploads7d: number;
    appPasswords: number;
    activeSessions: number;
  };
  categories: DashboardCategoryStat[];
  services: {
    webdavServer: { enabled: boolean };
    s3: DashboardModuleStatus;
    sftp: DashboardModuleStatus;
    webdavMounts: DashboardModuleStatus;
    totpEnabled: boolean;
    trashRetentionDays: number;
  };
  admin: DashboardAdminSummary | null;
  recentFiles: FileRecord[];
  folderPaths: Record<string, string>;
  recentAudit: AuditEntry[];
}

export type PreviewKind = 'image' | 'video' | 'audio' | 'pdf' | 'text' | null;

const SAFE_IMAGE_MIMES = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
  'image/avif',
]);
const SAFE_VIDEO_MIMES = new Set(['video/mp4', 'video/webm', 'video/ogg']);
const SAFE_AUDIO_MIMES = new Set([
  'audio/mpeg',
  'audio/mp4',
  'audio/ogg',
  'audio/wav',
  'audio/x-wav',
  'audio/webm',
  'audio/flac',
  'audio/aac',
]);
const TEXT_EXTS = new Set([
  '.txt', '.md', '.markdown', '.csv', '.tsv', '.json', '.yaml', '.yml', '.toml',
  '.ini', '.conf', '.env', '.log', '.go', '.ts', '.tsx', '.js', '.jsx', '.mjs',
  '.cjs', '.py', '.rs', '.sh', '.bash', '.zsh', '.sql', '.css', '.scss', '.c',
  '.h', '.cpp', '.java', '.php', '.rb', '.dockerfile', '.gitignore',
]);

const THUMB_MIMES = new Set(['image/jpeg', 'image/png', 'image/gif', 'image/webp']);

export function hasThumbnail(file: { mimeType: string }): boolean {
  return THUMB_MIMES.has((file.mimeType || '').toLowerCase());
}

const EDITABLE_EXTRA_EXTS = new Set(['.html', '.htm', '.xml', '.svg']);
export const MAX_EDITABLE_BYTES = 2 * 1024 * 1024;

export function isEditableText(file: { name: string; mimeType: string; size?: number }): boolean {
  if (file.size !== undefined && file.size > MAX_EDITABLE_BYTES) return false;
  const mime = (file.mimeType || '').toLowerCase();
  const dot = file.name.lastIndexOf('.');
  const ext = dot >= 0 ? file.name.slice(dot).toLowerCase() : '';
  return (
    mime.startsWith('text/') ||
    mime === 'application/json' ||
    mime === 'application/xml' ||
    TEXT_EXTS.has(ext) ||
    EDITABLE_EXTRA_EXTS.has(ext)
  );
}

export function getPreviewKind(file: { name: string; mimeType: string }): PreviewKind {
  const mime = (file.mimeType || '').toLowerCase();
  const dot = file.name.lastIndexOf('.');
  const ext = dot >= 0 ? file.name.slice(dot).toLowerCase() : '';

  if (mime === 'text/html' || mime === 'image/svg+xml' || ext === '.html' || ext === '.htm' || ext === '.svg') {
    return null;
  }
  if (SAFE_IMAGE_MIMES.has(mime)) return 'image';
  if (SAFE_VIDEO_MIMES.has(mime)) return 'video';
  if (SAFE_AUDIO_MIMES.has(mime)) return 'audio';
  if (mime === 'application/pdf' || ext === '.pdf') return 'pdf';
  if (
    mime === 'text/plain' ||
    mime === 'text/markdown' ||
    mime === 'text/csv' ||
    mime === 'application/json' ||
    TEXT_EXTS.has(ext)
  ) {
    return 'text';
  }
  return null;
}

export class ApiError extends Error {
  status: number;
  data: Record<string, unknown> | null;
  constructor(status: number, message: string, data: Record<string, unknown> | null = null) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'same-origin',
    ...init,
    headers: {
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
  });

  const data = (await res.json().catch(() => null)) as Record<string, unknown> | null;
  if (!res.ok) {
    const msg =
      data && typeof data.error === 'string'
        ? data.error
        : `Erreur HTTP ${res.status}`;
    throw new ApiError(res.status, msg, data);
  }
  return data as T;
}

export const api = {
  getAuthStatus(): Promise<AuthStatus> {
    return request<AuthStatus>('/api/v1/auth/status');
  },

  getDashboard(): Promise<DashboardResponse> {
    return request<DashboardResponse>('/api/v1/dashboard');
  },

  setup(code: string, username: string, password: string): Promise<{ user: User }> {
    return request<{ user: User }>('/api/v1/auth/setup', {
      method: 'POST',
      body: JSON.stringify({ code, username, password }),
    });
  },

  setupRestore(
    code: string,
    passphrase: string,
    backup: string,
  ): Promise<{ user: User; summary: ConfigRestoreSummary }> {
    return request<{ user: User; summary: ConfigRestoreSummary }>('/api/v1/auth/setup/restore', {
      method: 'POST',
      body: JSON.stringify({ code, passphrase, backup }),
    });
  },

  login(username: string, password: string, otp?: string): Promise<{ user: User }> {
    return request<{ user: User }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify(otp ? { username, password, otp } : { username, password }),
    });
  },

  logout(): Promise<{ status: string }> {
    return request<{ status: string }>('/api/v1/auth/logout', {
      method: 'POST',
    });
  },

  listFiles(folderId?: string | null): Promise<ListResponse> {
    const qs = folderId ? `?folder_id=${encodeURIComponent(folderId)}` : '';
    return request<ListResponse>(`/api/v1/files${qs}`);
  },

  listAllFolders(): Promise<{ folders: Folder[] }> {
    return request<{ folders: Folder[] }>('/api/v1/folders');
  },

  createFolder(name: string, parentId?: string | null, color?: string | null): Promise<Folder> {
    return request<Folder>('/api/v1/folders', {
      method: 'POST',
      body: JSON.stringify({ name, parentId: parentId ?? null, color: color || null }),
    });
  },

  ensureFolderPath(parentId: string | null, segments: string[]): Promise<{ folder: Folder }> {
    return request<{ folder: Folder }>('/api/v1/folders/ensure-path', {
      method: 'POST',
      body: JSON.stringify({ parentId, segments }),
    });
  },

  batchTrash(fileIds: string[], folderIds: string[]): Promise<{ trashedFiles: number; trashedFolders: number }> {
    return request<{ trashedFiles: number; trashedFolders: number }>('/api/v1/batch/trash', {
      method: 'POST',
      body: JSON.stringify({ fileIds, folderIds }),
    });
  },

  batchMove(
    fileIds: string[],
    folderIds: string[],
    targetFolderId: string | null,
  ): Promise<{ movedFiles: number; movedFolders: number; skipped: number }> {
    return request<{ movedFiles: number; movedFolders: number; skipped: number }>('/api/v1/batch/move', {
      method: 'POST',
      body: JSON.stringify({ fileIds, folderIds, targetFolderId }),
    });
  },

  async batchArchiveDownload(fileIds: string[], folderIds: string[]): Promise<void> {
    const res = await fetch('/api/v1/batch/archive', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ fileIds, folderIds }),
    });
    if (!res.ok) {
      const data = (await res.json().catch(() => null)) as { error?: string } | null;
      throw new ApiError(res.status, data?.error ?? `Erreur HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'selection.zip';
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10000);
  },

  updateFolder(
    id: string,
    patch: { name?: string; parentId?: string | null; color?: string | null },
  ): Promise<Folder> {
    return request<Folder>(`/api/v1/folders/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  trashFolder(id: string): Promise<{ trashed: boolean; filesTrashed: number }> {
    return request<{ trashed: boolean; filesTrashed: number }>(
      `/api/v1/folders/${encodeURIComponent(id)}`,
      { method: 'DELETE' },
    );
  },

  updateFile(id: string, patch: { name?: string; folderId?: string | null }): Promise<FileRecord> {
    return request<FileRecord>(`/api/v1/files/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  createTextFile(folderId: string | null, name: string, content: string): Promise<FileRecord> {
    return request<FileRecord>('/api/v1/files/text', {
      method: 'POST',
      body: JSON.stringify({ folderId, name, content }),
    });
  },

  updateFileContent(id: string, content: string): Promise<FileRecord> {
    return request<FileRecord>(`/api/v1/files/${encodeURIComponent(id)}/content`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  },

  async fetchTextContent(id: string): Promise<string> {
    const res = await fetch(`/api/v1/files/${encodeURIComponent(id)}/download`, {
      credentials: 'same-origin',
    });
    if (!res.ok) {
      throw new ApiError(res.status, `Lecture impossible (HTTP ${res.status})`);
    }
    return res.text();
  },

  trashFile(id: string): Promise<{ trashed: boolean }> {
    return request<{ trashed: boolean }>(
      `/api/v1/files/${encodeURIComponent(id)}`,
      { method: 'DELETE' },
    );
  },

  listTrash(): Promise<TrashResponse> {
    return request<TrashResponse>('/api/v1/trash');
  },

  restoreTrash(kind: 'file' | 'folder', id: string): Promise<{ restored: boolean }> {
    return request<{ restored: boolean }>('/api/v1/trash/restore', {
      method: 'POST',
      body: JSON.stringify({ kind, id }),
    });
  },

  purgeTrashItem(kind: 'file' | 'folder', id: string): Promise<{ purged: boolean }> {
    return request<{ purged: boolean }>(
      `/api/v1/trash/${encodeURIComponent(kind)}/${encodeURIComponent(id)}`,
      { method: 'DELETE' },
    );
  },

  emptyTrash(): Promise<{ emptied: boolean; blobsRemoved: number }> {
    return request<{ emptied: boolean; blobsRemoved: number }>('/api/v1/trash', {
      method: 'DELETE',
    });
  },

  search(q: string, filters?: SearchFilters): Promise<SearchResponse> {
    const params = new URLSearchParams();
    if (q.trim()) params.set('q', q.trim());
    if (filters?.type) params.set('type', filters.type);
    if (filters?.tag) params.set('tag', filters.tag);
    if (filters?.days) params.set('days', filters.days);
    if (filters?.size) params.set('size', filters.size);
    return request<SearchResponse>(`/api/v1/search?${params.toString()}`);
  },

  extractZip(fileId: string): Promise<{ folder: Folder; extractedFiles: number; skipped: number }> {
    return request<{ folder: Folder; extractedFiles: number; skipped: number }>(
      `/api/v1/files/${encodeURIComponent(fileId)}/extract`,
      { method: 'POST' },
    );
  },

  listTags(): Promise<{ tags: FileTag[]; fileTags: Record<string, string[]> }> {
    return request<{ tags: FileTag[]; fileTags: Record<string, string[]> }>('/api/v1/tags');
  },

  createTag(name: string, color: TagColor): Promise<FileTag> {
    return request<FileTag>('/api/v1/tags', {
      method: 'POST',
      body: JSON.stringify({ name, color }),
    });
  },

  deleteTag(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/tags/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  setFileTags(fileId: string, tagIds: string[]): Promise<{ tagIds: string[] }> {
    return request<{ tagIds: string[] }>(`/api/v1/files/${encodeURIComponent(fileId)}/tags`, {
      method: 'PUT',
      body: JSON.stringify({ tagIds }),
    });
  },

  listFileVersions(fileId: string): Promise<{ file: FileRecord; versions: FileVersion[] }> {
    return request<{ file: FileRecord; versions: FileVersion[] }>(
      `/api/v1/files/${encodeURIComponent(fileId)}/versions`,
    );
  },

  restoreFileVersion(fileId: string, versionId: string): Promise<FileRecord> {
    return request<FileRecord>(
      `/api/v1/files/${encodeURIComponent(fileId)}/versions/${encodeURIComponent(versionId)}/restore`,
      { method: 'POST' },
    );
  },

  deleteFileVersion(fileId: string, versionId: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(
      `/api/v1/files/${encodeURIComponent(fileId)}/versions/${encodeURIComponent(versionId)}`,
      { method: 'DELETE' },
    );
  },

  downloadFileVersionUrl(fileId: string, versionId: string): string {
    return `/api/v1/files/${encodeURIComponent(fileId)}/versions/${encodeURIComponent(versionId)}/download`;
  },

  /* ---------- Partages ---------- */

  listShares(): Promise<{ shares: ShareRecord[] }> {
    return request<{ shares: ShareRecord[] }>('/api/v1/shares');
  },

  createShare(payload: {
    kind: 'file' | 'folder';
    id: string;
    password?: string;
    expiresInHours?: number | null;
    maxDownloads?: number | null;
  }): Promise<ShareRecord> {
    return request<ShareRecord>('/api/v1/shares', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  deleteShare(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/shares/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  publicShareInfo(token: string): Promise<PublicShareInfo> {
    return request<PublicShareInfo>(`/api/v1/public/shares/${encodeURIComponent(token)}`);
  },

  publicShareUnlock(token: string, password: string): Promise<{ unlocked: boolean }> {
    return request<{ unlocked: boolean }>(`/api/v1/public/shares/${encodeURIComponent(token)}/unlock`, {
      method: 'POST',
      body: JSON.stringify({ password }),
    });
  },

  publicShareDownloadUrl(token: string, fileId?: string): string {
    const base = `/api/v1/public/shares/${encodeURIComponent(token)}/download`;
    return fileId ? `${base}?file_id=${encodeURIComponent(fileId)}` : base;
  },

  publicSharePreviewUrl(token: string, fileId?: string): string {
    const base = `/api/v1/public/shares/${encodeURIComponent(token)}/preview`;
    return fileId ? `${base}?file_id=${encodeURIComponent(fileId)}` : base;
  },

  /* ---------- Sécurité du compte ---------- */

  changePassword(currentPassword: string, newPassword: string): Promise<{ updated: boolean }> {
    return request<{ updated: boolean }>('/api/v1/account/password', {
      method: 'POST',
      body: JSON.stringify({ currentPassword, newPassword }),
    });
  },

  listSessions(): Promise<{ sessions: SessionView[] }> {
    return request<{ sessions: SessionView[] }>('/api/v1/account/sessions');
  },

  revokeSession(id: string): Promise<{ revoked: boolean }> {
    return request<{ revoked: boolean }>(`/api/v1/account/sessions/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  revokeOtherSessions(): Promise<{ revokedOthers: boolean }> {
    return request<{ revokedOthers: boolean }>('/api/v1/account/sessions', {
      method: 'DELETE',
    });
  },

  listAudit(scope: 'self' | 'all' = 'self', limit = 50): Promise<AuditResponse> {
    return request<AuditResponse>(
      `/api/v1/account/audit?scope=${encodeURIComponent(scope)}&limit=${limit}`,
    );
  },

  /* ---------- Préférences & Thème ---------- */

  getPreferences(): Promise<UserPreferences> {
    return request<UserPreferences>('/api/v1/account/preferences');
  },

  updatePreferences(patch: UserPreferencesPatch): Promise<UserPreferences> {
    return request<UserPreferences>('/api/v1/account/preferences', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  async uploadUserWallpaper(file: File): Promise<UserPreferences> {
    const form = new FormData();
    form.append('file', file, file.name);
    const res = await fetch('/api/v1/account/wallpaper', {
      method: 'POST',
      credentials: 'same-origin',
      body: form,
    });
    const data = (await res.json().catch(() => null)) as Record<string, unknown> | null;
    if (!res.ok) {
      throw new ApiError(res.status, (data?.error as string) ?? `Erreur HTTP ${res.status}`, data);
    }
    return data as unknown as UserPreferences;
  },

  deleteUserWallpaper(): Promise<UserPreferences> {
    return request<UserPreferences>('/api/v1/account/wallpaper', { method: 'DELETE' });
  },

  getBranding(): Promise<Branding> {
    return request<Branding>('/api/v1/branding');
  },

  updateBranding(patch: Partial<Branding>): Promise<Branding> {
    return request<Branding>('/api/v1/admin/branding', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  async uploadLoginWallpaper(file: File): Promise<Branding> {
    const form = new FormData();
    form.append('file', file, file.name);
    const res = await fetch('/api/v1/admin/branding/wallpaper', {
      method: 'POST',
      credentials: 'same-origin',
      body: form,
    });
    const data = (await res.json().catch(() => null)) as Record<string, unknown> | null;
    if (!res.ok) {
      throw new ApiError(res.status, (data?.error as string) ?? `Erreur HTTP ${res.status}`, data);
    }
    return data as unknown as Branding;
  },

  deleteLoginWallpaper(): Promise<Branding> {
    return request<Branding>('/api/v1/admin/branding/wallpaper', { method: 'DELETE' });
  },

  async adminDownloadDBBackup(): Promise<string> {
    const res = await fetch('/api/v1/admin/backup/db', {
      method: 'POST',
      credentials: 'same-origin',
    });
    if (!res.ok) {
      const data = (await res.json().catch(() => null)) as { error?: string } | null;
      throw new ApiError(res.status, data?.error ?? `Erreur HTTP ${res.status}`);
    }
    const cd = res.headers.get('Content-Disposition') || '';
    const m = cd.match(/filename="([^"]+)"/);
    const filename = m ? m[1] : 'cloud-backup.db';
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10000);
    return filename;
  },

  async adminExportConfigBackup(passphrase: string): Promise<string> {
    const res = await fetch('/api/v1/admin/backup/config', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ passphrase }),
    });
    if (!res.ok) {
      const data = (await res.json().catch(() => null)) as { error?: string } | null;
      throw new ApiError(res.status, data?.error ?? `Erreur HTTP ${res.status}`);
    }
    const cd = res.headers.get('Content-Disposition') || '';
    const m = cd.match(/filename="([^"]+)"/);
    const filename = m ? m[1] : 'flexycloud-config.fcbackup';
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10000);
    return filename;
  },

  adminRestoreConfigBackup(
    passphrase: string,
    backup: string,
  ): Promise<{ restored: boolean; summary: ConfigRestoreSummary }> {
    return request<{ restored: boolean; summary: ConfigRestoreSummary }>('/api/v1/admin/backup/restore', {
      method: 'POST',
      body: JSON.stringify({ passphrase, backup }),
    });
  },

  adminGetLimits(): Promise<InstanceLimits> {
    return request<InstanceLimits>('/api/v1/admin/limits');
  },

  adminUpdateLimits(patch: {
    maxUploadMB?: number;
    defaultTrashRetentionDays?: number;
  }): Promise<InstanceLimits> {
    return request<InstanceLimits>('/api/v1/admin/limits', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  adminGetAntivirus(): Promise<AntivirusStatusResponse> {
    return request<AntivirusStatusResponse>('/api/v1/admin/antivirus');
  },

  adminUpdateAntivirus(patch: Partial<AntivirusConfig>): Promise<AntivirusStatusResponse> {
    return request<AntivirusStatusResponse>('/api/v1/admin/antivirus', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  adminTestAntivirus(host?: string): Promise<{ ok: boolean; version: string }> {
    return request<{ ok: boolean; version: string }>('/api/v1/admin/antivirus/test', {
      method: 'POST',
      body: JSON.stringify(host ? { host } : {}),
    });
  },

  adminTriggerAntivirusScan(): Promise<{ started: boolean }> {
    return request<{ started: boolean }>('/api/v1/admin/antivirus/scan', {
      method: 'POST',
    });
  },

  adminUpdateAntivirusDB(): Promise<{ updating: boolean }> {
    return request<{ updating: boolean }>('/api/v1/admin/antivirus/update-db', {
      method: 'POST',
    });
  },

  adminGetNotifications(): Promise<NotifyConfigView> {
    return request<NotifyConfigView>('/api/v1/admin/notifications');
  },

  adminUpdateNotifications(patch: {
    enabled?: boolean;
    channel?: NotifyConfigView['channel'];
    url?: string;
    token?: string;
    alertAntivirus?: boolean;
  }): Promise<NotifyConfigView> {
    return request<NotifyConfigView>('/api/v1/admin/notifications', {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  adminTestNotification(): Promise<{ ok: boolean }> {
    return request<{ ok: boolean }>('/api/v1/admin/notifications/test', {
      method: 'POST',
    });
  },

  totpSetup(password: string): Promise<{ secret: string; otpauthUrl: string }> {
    return request<{ secret: string; otpauthUrl: string }>('/api/v1/account/totp/setup', {
      method: 'POST',
      body: JSON.stringify({ password }),
    });
  },

  totpEnable(code: string): Promise<{ enabled: boolean; recoveryCodes: string[] }> {
    return request<{ enabled: boolean; recoveryCodes: string[] }>('/api/v1/account/totp/enable', {
      method: 'POST',
      body: JSON.stringify({ code }),
    });
  },

  totpDisable(password: string, code: string): Promise<{ disabled: boolean }> {
    return request<{ disabled: boolean }>('/api/v1/account/totp/disable', {
      method: 'POST',
      body: JSON.stringify({ password, code }),
    });
  },

  /* ---------- WebDAV & Mots de passe d'application ---------- */

  listAppPasswords(): Promise<AppPasswordsResponse> {
    return request<AppPasswordsResponse>('/api/v1/account/app-passwords');
  },

  createAppPassword(name: string, password: string): Promise<{ item: AppPassword; secret: string }> {
    return request<{ item: AppPassword; secret: string }>('/api/v1/account/app-passwords', {
      method: 'POST',
      body: JSON.stringify({ name, password }),
    });
  },

  deleteAppPassword(id: string): Promise<{ revoked: boolean }> {
    return request<{ revoked: boolean }>(`/api/v1/account/app-passwords/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  adminToggleWebDAV(enabled: boolean): Promise<{ webdavEnabled: boolean }> {
    return request<{ webdavEnabled: boolean }>('/api/v1/admin/webdav', {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  },

  /* ---------- Favoris (étoiles) ---------- */

  listFavorites(): Promise<FavoritesResponse> {
    return request<FavoritesResponse>('/api/v1/favorites');
  },

  setFileStarred(id: string, starred: boolean): Promise<{ id: string; starred: boolean }> {
    return request<{ id: string; starred: boolean }>(`/api/v1/files/${encodeURIComponent(id)}/star`, {
      method: 'PUT',
      body: JSON.stringify({ starred }),
    });
  },

  setFolderStarred(id: string, starred: boolean): Promise<{ id: string; starred: boolean }> {
    return request<{ id: string; starred: boolean }>(`/api/v1/folders/${encodeURIComponent(id)}/star`, {
      method: 'PUT',
      body: JSON.stringify({ starred }),
    });
  },

  /* ---------- Montages S3 externes (RustFS, MinIO, Garage, R2…) ---------- */

  adminListS3Mounts(): Promise<{ s3Enabled: boolean; mounts: S3MountAdmin[] }> {
    return request<{ s3Enabled: boolean; mounts: S3MountAdmin[] }>('/api/v1/admin/mounts');
  },

  adminToggleS3Global(enabled: boolean): Promise<{ s3Enabled: boolean }> {
    return request<{ s3Enabled: boolean }>('/api/v1/admin/s3', {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  },

  adminToggleS3Mount(id: string, enabled: boolean): Promise<S3MountAdmin> {
    return request<S3MountAdmin>(`/api/v1/admin/mounts/${encodeURIComponent(id)}/toggle`, {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  },

  adminTestS3Mount(payload: Partial<S3MountPayload>): Promise<{ ok: boolean }> {
    return request<{ ok: boolean }>('/api/v1/admin/mounts/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminCreateS3Mount(payload: S3MountPayload): Promise<S3MountAdmin> {
    return request<S3MountAdmin>('/api/v1/admin/mounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminUpdateS3Mount(id: string, payload: S3MountPayload): Promise<S3MountAdmin> {
    return request<S3MountAdmin>(`/api/v1/admin/mounts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  adminDeleteS3Mount(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/admin/mounts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  listS3Mounts(): Promise<{ mounts: S3MountSummary[] }> {
    return request<{ mounts: S3MountSummary[] }>('/api/v1/mounts');
  },

  s3List(mountId: string, prefix = ''): Promise<S3ListResponse> {
    const qs = prefix ? `?prefix=${encodeURIComponent(prefix)}` : '';
    return request<S3ListResponse>(`/api/v1/mounts/${encodeURIComponent(mountId)}/list${qs}`);
  },

  s3CreateFolder(mountId: string, prefix: string, name: string): Promise<{ prefix: string }> {
    return request<{ prefix: string }>(`/api/v1/mounts/${encodeURIComponent(mountId)}/folder`, {
      method: 'POST',
      body: JSON.stringify({ prefix, name }),
    });
  },

  s3Rename(mountId: string, key: string, newName: string): Promise<{ key: string }> {
    return request<{ key: string }>(`/api/v1/mounts/${encodeURIComponent(mountId)}/rename`, {
      method: 'POST',
      body: JSON.stringify({ key, newName }),
    });
  },

  s3PutText(
    mountId: string,
    payload: { prefix?: string; name?: string; key?: string; content: string },
  ): Promise<{ key: string; size: number }> {
    return request<{ key: string; size: number }>(
      `/api/v1/mounts/${encodeURIComponent(mountId)}/text`,
      {
        method: 'PUT',
        body: JSON.stringify(payload),
      },
    );
  },

  s3Delete(mountId: string, key: string, isDir: boolean): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(
      `/api/v1/mounts/${encodeURIComponent(mountId)}/object?key=${encodeURIComponent(key)}&isDir=${isDir ? '1' : '0'}`,
      { method: 'DELETE' },
    );
  },

  s3DownloadUrl(mountId: string, key: string): string {
    return `/api/v1/mounts/${encodeURIComponent(mountId)}/download?key=${encodeURIComponent(key)}`;
  },

  s3PreviewUrl(mountId: string, key: string): string {
    return `/api/v1/mounts/${encodeURIComponent(mountId)}/preview?key=${encodeURIComponent(key)}`;
  },

  async s3FetchText(mountId: string, key: string): Promise<string> {
    const res = await fetch(
      `/api/v1/mounts/${encodeURIComponent(mountId)}/download?key=${encodeURIComponent(key)}`,
      { credentials: 'same-origin' },
    );
    if (!res.ok) {
      throw new ApiError(res.status, `Lecture S3 impossible (HTTP ${res.status})`);
    }
    return res.text();
  },

  s3Upload(
    mountId: string,
    prefix: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<{ key: string }> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      const qs = prefix ? `?prefix=${encodeURIComponent(prefix)}` : '';
      xhr.open('POST', `/api/v1/mounts/${encodeURIComponent(mountId)}/upload${qs}`);
      xhr.withCredentials = true;

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.round((ev.loaded / ev.total) * 100));
        }
      };

      xhr.onload = () => {
        let data: { error?: string; key?: string } | null = null;
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          data = null;
        }
        if (xhr.status >= 200 && xhr.status < 300 && data?.key) {
          resolve({ key: data.key });
          return;
        }
        reject(new ApiError(xhr.status, data?.error || `Échec envoi S3 (HTTP ${xhr.status})`));
      };
      xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert S3'));
      xhr.onabort = () => reject(new ApiError(0, 'Transfert S3 annulé'));

      const form = new FormData();
      form.append('file', file, file.name);
      xhr.send(form);
    });
  },

  /* ---------- Montages SFTP externes (SSH) ---------- */

  adminListSFTPMounts(): Promise<{ sftpEnabled: boolean; mounts: SFTPMountAdmin[] }> {
    return request<{ sftpEnabled: boolean; mounts: SFTPMountAdmin[] }>('/api/v1/admin/sftp-mounts');
  },

  adminToggleSFTPGlobal(enabled: boolean): Promise<{ sftpEnabled: boolean }> {
    return request<{ sftpEnabled: boolean }>('/api/v1/admin/sftp', {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  },

  adminProbeSFTP(host: string, port: number): Promise<{ fingerprint: string; keyType: string }> {
    return request<{ fingerprint: string; keyType: string }>('/api/v1/admin/sftp-mounts/probe', {
      method: 'POST',
      body: JSON.stringify({ host, port }),
    });
  },

  adminTestSFTPMount(payload: Partial<SFTPMountPayload>): Promise<{ ok: boolean }> {
    return request<{ ok: boolean }>('/api/v1/admin/sftp-mounts/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminCreateSFTPMount(payload: SFTPMountPayload): Promise<SFTPMountAdmin> {
    return request<SFTPMountAdmin>('/api/v1/admin/sftp-mounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminUpdateSFTPMount(id: string, payload: SFTPMountPayload): Promise<SFTPMountAdmin> {
    return request<SFTPMountAdmin>(`/api/v1/admin/sftp-mounts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  adminToggleSFTPMount(id: string, enabled: boolean): Promise<SFTPMountAdmin> {
    return request<SFTPMountAdmin>(`/api/v1/admin/sftp-mounts/${encodeURIComponent(id)}/toggle`, {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  },

  adminDeleteSFTPMount(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/admin/sftp-mounts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  listSFTPMounts(): Promise<{ mounts: SFTPMountSummary[] }> {
    return request<{ mounts: SFTPMountSummary[] }>('/api/v1/sftp-mounts');
  },

  sftpList(mountId: string, relPath = ''): Promise<SFTPListResponse> {
    const qs = relPath ? `?path=${encodeURIComponent(relPath)}` : '';
    return request<SFTPListResponse>(`/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/list${qs}`);
  },

  sftpCreateFolder(mountId: string, relPath: string, name: string): Promise<{ path: string }> {
    return request<{ path: string }>(`/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/folder`, {
      method: 'POST',
      body: JSON.stringify({ path: relPath, name }),
    });
  },

  sftpRename(mountId: string, relPath: string, newName: string): Promise<{ path: string }> {
    return request<{ path: string }>(`/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/rename`, {
      method: 'POST',
      body: JSON.stringify({ path: relPath, newName }),
    });
  },

  sftpPutText(
    mountId: string,
    payload: { dir?: string; name?: string; path?: string; content: string },
  ): Promise<{ path: string; size: number }> {
    return request<{ path: string; size: number }>(
      `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/text`,
      {
        method: 'PUT',
        body: JSON.stringify(payload),
      },
    );
  },

  sftpDelete(mountId: string, relPath: string, isDir: boolean): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(
      `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/entry?path=${encodeURIComponent(relPath)}&isDir=${isDir ? '1' : '0'}`,
      { method: 'DELETE' },
    );
  },

  sftpDownloadUrl(mountId: string, relPath: string): string {
    return `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/download?path=${encodeURIComponent(relPath)}`;
  },

  sftpPreviewUrl(mountId: string, relPath: string): string {
    return `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/preview?path=${encodeURIComponent(relPath)}`;
  },

  async sftpFetchText(mountId: string, relPath: string): Promise<string> {
    const res = await fetch(
      `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/download?path=${encodeURIComponent(relPath)}`,
      { credentials: 'same-origin' },
    );
    if (!res.ok) {
      throw new ApiError(res.status, `Lecture SFTP impossible (HTTP ${res.status})`);
    }
    return res.text();
  },

  sftpUpload(
    mountId: string,
    relDir: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<{ path: string }> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      const qs = relDir ? `?path=${encodeURIComponent(relDir)}` : '';
      xhr.open('POST', `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/upload${qs}`);
      xhr.withCredentials = true;

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.round((ev.loaded / ev.total) * 100));
        }
      };

      xhr.onload = () => {
        let data: { error?: string; path?: string } | null = null;
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          data = null;
        }
        if (xhr.status >= 200 && xhr.status < 300 && data?.path) {
          resolve({ path: data.path });
          return;
        }
        reject(new ApiError(xhr.status, data?.error || `Échec envoi SFTP (HTTP ${xhr.status})`));
      };
      xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert SFTP'));
      xhr.onabort = () => reject(new ApiError(0, 'Transfert SFTP annulé'));

      const form = new FormData();
      form.append('file', file, file.name);
      xhr.send(form);
    });
  },

  /* ---------- Administration ---------- */

  adminListUsers(): Promise<{ users: AdminUserSummary[] }> {
    return request<{ users: AdminUserSummary[] }>('/api/v1/admin/users');
  },

  adminCreateUser(payload: {
    username: string;
    password: string;
    role: 'user' | 'admin';
    quotaBytes: number | null;
  }): Promise<User> {
    return request<User>('/api/v1/admin/users', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminUpdateUser(
    id: string,
    payload: { role?: 'user' | 'admin'; quotaBytes?: number | null; password?: string },
  ): Promise<User> {
    return request<User>(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  adminDeleteUser(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  /* ---------- URLs & Upload ---------- */

  downloadUrl(id: string): string {
    return `/api/v1/files/${encodeURIComponent(id)}/download`;
  },

  previewUrl(id: string): string {
    return `/api/v1/files/${encodeURIComponent(id)}/preview`;
  },

  thumbUrl(id: string): string {
    return `/api/v1/files/${encodeURIComponent(id)}/thumb`;
  },

  folderArchiveUrl(id: string): string {
    return `/api/v1/folders/${encodeURIComponent(id)}/archive`;
  },

  uploadFile(
    file: File,
    folderId: string | null,
    onProgress?: (percent: number, bytesPerSec?: number) => void,
  ): Promise<FileRecord> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      const qs = folderId ? `?folder_id=${encodeURIComponent(folderId)}` : '';
      xhr.open('POST', `/api/v1/files${qs}`);
      xhr.withCredentials = true;

      const startTime = performance.now();
      let lastTime = startTime;
      let lastLoaded = 0;
      let smoothSpeed = 0;

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          const now = performance.now();
          const dt = (now - lastTime) / 1000;
          if (dt >= 0.15) {
            const inst = (ev.loaded - lastLoaded) / dt;
            smoothSpeed = smoothSpeed > 0 ? smoothSpeed * 0.65 + inst * 0.35 : inst;
            lastTime = now;
            lastLoaded = ev.loaded;
          } else if (smoothSpeed === 0 && now > startTime) {
            smoothSpeed = ev.loaded / ((now - startTime) / 1000);
          }
          onProgress(Math.round((ev.loaded / ev.total) * 100), smoothSpeed);
        }
      };

      xhr.onload = () => {
        let data: { error?: string } | FileRecord | null = null;
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          data = null;
        }
        if (xhr.status >= 200 && xhr.status < 300 && data) {
          resolve(data as FileRecord);
          return;
        }
        const msg =
          data && 'error' in data && typeof data.error === 'string'
            ? data.error
            : `Échec de l'envoi (HTTP ${xhr.status})`;
        reject(new ApiError(xhr.status, msg));
      };

      xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert'));
      xhr.onabort = () => reject(new ApiError(0, 'Transfert annulé'));

      const form = new FormData();
      form.append('file', file, file.name);
      xhr.send(form);
    });
  },

  /* ---------- Montages WebDAV externes ---------- */

  adminListWebDAVMounts(): Promise<{ webdavMountsEnabled: boolean; mounts: WebDAVMountAdmin[] }> {
    return request<{ webdavMountsEnabled: boolean; mounts: WebDAVMountAdmin[] }>(
      '/api/v1/admin/webdav-mounts',
    );
  },

  adminToggleWebDAVMountsGlobal(enabled: boolean): Promise<{ webdavMountsEnabled: boolean }> {
    return request<{ webdavMountsEnabled: boolean }>('/api/v1/admin/external-webdav', {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  },

  adminTestWebDAVMount(payload: Partial<WebDAVMountPayload>): Promise<{ ok: boolean }> {
    return request<{ ok: boolean }>('/api/v1/admin/webdav-mounts/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminCreateWebDAVMount(payload: WebDAVMountPayload): Promise<WebDAVMountAdmin> {
    return request<WebDAVMountAdmin>('/api/v1/admin/webdav-mounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  adminUpdateWebDAVMount(id: string, payload: WebDAVMountPayload): Promise<WebDAVMountAdmin> {
    return request<WebDAVMountAdmin>(`/api/v1/admin/webdav-mounts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  adminToggleWebDAVMount(id: string, enabled: boolean): Promise<WebDAVMountAdmin> {
    return request<WebDAVMountAdmin>(
      `/api/v1/admin/webdav-mounts/${encodeURIComponent(id)}/toggle`,
      {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      },
    );
  },

  adminDeleteWebDAVMount(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/admin/webdav-mounts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  listWebDAVMounts(): Promise<{ mounts: WebDAVMountSummary[] }> {
    return request<{ mounts: WebDAVMountSummary[] }>('/api/v1/webdav-mounts');
  },

  webdavList(mountId: string, relPath = ''): Promise<WebDAVListResponse> {
    const qs = relPath ? `?path=${encodeURIComponent(relPath)}` : '';
    return request<WebDAVListResponse>(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/list${qs}`,
    );
  },

  webdavCreateFolder(mountId: string, relPath: string, name: string): Promise<{ path: string }> {
    return request<{ path: string }>(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/folder`,
      {
        method: 'POST',
        body: JSON.stringify({ path: relPath, name }),
      },
    );
  },

  webdavRename(
    mountId: string,
    relPath: string,
    newName: string,
    isDir: boolean,
  ): Promise<{ path: string }> {
    return request<{ path: string }>(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/rename`,
      {
        method: 'POST',
        body: JSON.stringify({ path: relPath, newName, isDir }),
      },
    );
  },

  webdavPutText(
    mountId: string,
    payload: { dir?: string; name?: string; path?: string; content: string },
  ): Promise<{ path: string; size: number }> {
    return request<{ path: string; size: number }>(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/text`,
      {
        method: 'PUT',
        body: JSON.stringify(payload),
      },
    );
  },

  webdavDelete(mountId: string, relPath: string, isDir: boolean): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/entry?path=${encodeURIComponent(relPath)}&isDir=${isDir ? '1' : '0'}`,
      { method: 'DELETE' },
    );
  },

  webdavDownloadUrl(mountId: string, relPath: string): string {
    return `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/download?path=${encodeURIComponent(relPath)}`;
  },

  webdavPreviewUrl(mountId: string, relPath: string): string {
    return `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/preview?path=${encodeURIComponent(relPath)}`;
  },

  async webdavFetchText(mountId: string, relPath: string): Promise<string> {
    const res = await fetch(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/download?path=${encodeURIComponent(relPath)}`,
      { credentials: 'same-origin' },
    );
    if (!res.ok) {
      throw new ApiError(res.status, `Lecture WebDAV impossible (HTTP ${res.status})`);
    }
    return res.text();
  },

  webdavUpload(
    mountId: string,
    relDir: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<{ path: string }> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      const qs = relDir ? `?path=${encodeURIComponent(relDir)}` : '';
      xhr.open('POST', `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/upload${qs}`);
      xhr.withCredentials = true;

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.round((ev.loaded / ev.total) * 100));
        }
      };

      xhr.onload = () => {
        let data: { error?: string; path?: string } | null = null;
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          data = null;
        }
        if (xhr.status >= 200 && xhr.status < 300 && data?.path) {
          resolve({ path: data.path });
          return;
        }
        reject(new ApiError(xhr.status, data?.error || `Échec envoi WebDAV (HTTP ${xhr.status})`));
      };
      xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert WebDAV'));
      xhr.onabort = () => reject(new ApiError(0, 'Transfert WebDAV annulé'));

      const form = new FormData();
      form.append('file', file, file.name);
      xhr.send(form);
    });
  },

  /* ---------- Synchronisations uni / bidirectionnelles & chiffrées ---------- */

  listSyncJobs(): Promise<{ jobs: SyncJob[] }> {
    return request<{ jobs: SyncJob[] }>('/api/v1/sync-jobs');
  },

  createSyncJob(payload: SyncJobInput): Promise<SyncJob> {
    return request<SyncJob>('/api/v1/sync-jobs', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  updateSyncJob(id: string, payload: Partial<SyncJobInput>): Promise<SyncJob> {
    return request<SyncJob>(`/api/v1/sync-jobs/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  deleteSyncJob(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/sync-jobs/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  runSyncJob(id: string): Promise<{ started: boolean; jobId: string }> {
    return request<{ started: boolean; jobId: string }>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/run`,
      { method: 'POST' },
    );
  },

  listSyncJobRuns(id: string): Promise<{ runs: SyncRun[] }> {
    return request<{ runs: SyncRun[] }>(`/api/v1/sync-jobs/${encodeURIComponent(id)}/runs`);
  },
};

export interface SyncJob {
  id: string;
  userId: string;
  name: string;
  localFolderId: string | null;
  localFolderName: string;
  targetType: 's3' | 'sftp' | 'webdav';
  targetMountId: string;
  targetMountName: string;
  targetPath: string;
  direction: 'push' | 'pull' | 'bi';
  deleteMirror: boolean;
  conflictPolicy: 'keep_both' | 'newest' | 'local' | 'remote';
  encryptMode: 'none' | 'content' | 'full';
  hasEncryptKey: boolean;
  scheduleMinutes: number;
  autoOnChange: boolean;
  enabled: boolean;
  lastRunAt: number | null;
  lastStatus: '' | 'running' | 'ok' | 'error';
  lastError: string;
  lastSummary: string;
  running: boolean;
  createdAt: number;
  updatedAt: number;
}

export interface SyncJobInput {
  name: string;
  localFolderId: string | null;
  targetType: 's3' | 'sftp' | 'webdav';
  targetMountId: string;
  targetPath: string;
  direction: 'push' | 'pull' | 'bi';
  deleteMirror: boolean;
  conflictPolicy: 'keep_both' | 'newest' | 'local' | 'remote';
  encryptMode: 'none' | 'content' | 'full';
  encryptPassword?: string;
  scheduleMinutes: number;
  autoOnChange: boolean;
  enabled?: boolean;
}

export interface SyncRun {
  id: string;
  jobId: string;
  trigger: 'manual' | 'schedule' | 'auto';
  status: 'running' | 'ok' | 'error';
  uploaded: number;
  downloaded: number;
  deleted: number;
  conflicts: number;
  skipped: number;
  bytesTransferred: number;
  errorMsg: string;
  startedAt: number;
  finishedAt: number | null;
}
