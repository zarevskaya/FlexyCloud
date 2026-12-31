import type {
  AdminUserSummary,
  AntivirusConfig,
  AntivirusStatusResponse,
  AppPassword,
  AppPasswordsResponse,
  AuditResponse,
  AuthStatus,
  Branding,
  ConfigRestoreSummary,
  DashboardResponse,
  DirectoryUser,
  DropLinkRecord,
  FavoritesResponse,
  FileRecord,
  FileTag,
  FileVersion,
  Folder,
  InstanceLimits,
  ListResponse,
  NotifyConfigView,
  OIDCConfigView,
  PasskeyRecord,
  PhotosResponse,
  PublicDropInfo,
  PublicShareInfo,
  S3ListResponse,
  S3MountAdmin,
  S3MountPayload,
  S3MountSummary,
  SFTPListResponse,
  SFTPMountAdmin,
  SFTPMountPayload,
  SFTPMountSummary,
  StorageAnalysisResponse,
  SearchFilters,
  SearchResponse,
  SessionView,
  SharedWithMeListResponse,
  ShareRecord,
  SyncBrowseResponse,
  SyncDryRunResult,
  SyncJob,
  SyncJobInput,
  SyncRun,
  TagColor,
  TrashResponse,
  User,
  UserPreferences,
  UserPreferencesPatch,
  UserShareRecord,
  WebDAVListResponse,
  WebDAVMountAdmin,
  WebDAVMountPayload,
  WebDAVMountSummary,
} from './types';

export * from './types';
export * from './preview';

export class ApiError extends Error {
  status: number;
  data: Record<string, unknown> | null;
  constructor(status: number, message: string, data: Record<string, unknown> | null = null) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

async function downloadBlob(url: string, init: RequestInit, defaultFilename: string): Promise<string> {
  const res = await fetch(url, { credentials: 'same-origin', ...init });
  if (!res.ok) {
    const data = (await res.json().catch(() => null)) as { error?: string } | null;
    throw new ApiError(res.status, data?.error ?? `Erreur HTTP ${res.status}`);
  }
  const cd = res.headers.get('Content-Disposition') || '';
  const m = cd.match(/filename="([^"]+)"/);
  const filename = m ? m[1] : defaultFilename;
  const blob = await res.blob();
  const objUrl = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = objUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(objUrl), 10000);
  return filename;
}

async function fetchRemoteText(url: string, label: string): Promise<string> {
  const res = await fetch(url, { credentials: 'same-origin' });
  if (!res.ok) {
    throw new ApiError(res.status, `Lecture ${label} impossible (HTTP ${res.status})`);
  }
  return res.text();
}

function xhrUploadFile<T extends Record<string, unknown>>(
  url: string,
  file: File,
  label: string,
  requiredField: keyof T,
  onProgress?: (percent: number) => void,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', url);
    xhr.withCredentials = true;

    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && onProgress) {
        onProgress(Math.round((ev.loaded / ev.total) * 100));
      }
    };

    xhr.onload = () => {
      let data: (T & { error?: string }) | null = null;
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        data = null;
      }
      if (xhr.status >= 200 && xhr.status < 300 && data && data[requiredField]) {
        resolve(data);
        return;
      }
      reject(new ApiError(xhr.status, data?.error || `Échec envoi ${label} (HTTP ${xhr.status})`));
    };
    xhr.onerror = () => reject(new ApiError(0, `Erreur réseau pendant le transfert ${label}`));
    xhr.onabort = () => reject(new ApiError(0, `Transfert ${label} annulé`));

    const form = new FormData();
    form.append('file', file, file.name);
    xhr.send(form);
  });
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

  analyzeStorage(): Promise<StorageAnalysisResponse> {
    return request<StorageAnalysisResponse>('/api/v1/storage/analyze');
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
    await downloadBlob(
      '/api/v1/batch/archive',
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ fileIds, folderIds }),
      },
      'selection.zip',
    );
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
    if (filters?.content) params.set('content', '1');
    return request<SearchResponse>(`/api/v1/search?${params.toString()}`);
  },

  listPhotos(
    kind: '' | 'image' | 'video' = '',
    limit = 180,
    offset = 0,
  ): Promise<PhotosResponse> {
    const params = new URLSearchParams();
    if (kind) params.set('kind', kind);
    params.set('limit', String(limit));
    params.set('offset', String(offset));
    return request<PhotosResponse>(`/api/v1/photos?${params.toString()}`);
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

  adminExportConfigBackup(passphrase: string): Promise<string> {
    return downloadBlob(
      '/api/v1/admin/backup/config',
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ passphrase }),
      },
      'flexycloud-config.fcbackup',
    );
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
    alertSyncError?: boolean;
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

  adminGetOIDC(): Promise<OIDCConfigView> {
    return request<OIDCConfigView>('/api/v1/admin/oidc');
  },

  adminUpdateOIDC(payload: {
    enabled?: boolean;
    providerName?: string;
    issuerUrl?: string;
    clientId?: string;
    clientSecret?: string;
    scopes?: string;
    autoCreateUsers?: boolean;
  }): Promise<OIDCConfigView> {
    return request<OIDCConfigView>('/api/v1/admin/oidc', {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  adminTestOIDC(issuerUrl: string): Promise<{ ok: boolean; issuer: string }> {
    return request<{ ok: boolean; issuer: string }>('/api/v1/admin/oidc/test', {
      method: 'POST',
      body: JSON.stringify({ issuerUrl }),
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

  s3FetchText(mountId: string, key: string): Promise<string> {
    return fetchRemoteText(
      `/api/v1/mounts/${encodeURIComponent(mountId)}/download?key=${encodeURIComponent(key)}`,
      'S3',
    );
  },

  s3Upload(
    mountId: string,
    prefix: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<{ key: string }> {
    const qs = prefix ? `?prefix=${encodeURIComponent(prefix)}` : '';
    return xhrUploadFile<{ key: string }>(
      `/api/v1/mounts/${encodeURIComponent(mountId)}/upload${qs}`,
      file,
      'S3',
      'key',
      onProgress,
    );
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

  sftpFetchText(mountId: string, relPath: string): Promise<string> {
    return fetchRemoteText(
      `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/download?path=${encodeURIComponent(relPath)}`,
      'SFTP',
    );
  },

  sftpUpload(
    mountId: string,
    relDir: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<{ path: string }> {
    const qs = relDir ? `?path=${encodeURIComponent(relDir)}` : '';
    return xhrUploadFile<{ path: string }>(
      `/api/v1/sftp-mounts/${encodeURIComponent(mountId)}/upload${qs}`,
      file,
      'SFTP',
      'path',
      onProgress,
    );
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

  async uploadFile(
    file: File,
    folderId: string | null,
    onProgress?: (percent: number, bytesPerSec?: number) => void,
  ): Promise<FileRecord> {
    // Upload reprenable par morceaux (8 Mo) pour les fichiers >= 16 Mo
    const CHUNK_THRESHOLD = 16 * 1024 * 1024;
    const CHUNK_SIZE = 8 * 1024 * 1024;
    if (file.size >= CHUNK_THRESHOLD) {
      const init = await request<{
        uploadId: string;
        chunkSize: number;
        totalChunks: number;
        receivedChunks: number[];
      }>('/api/v1/uploads/init', {
        method: 'POST',
        body: JSON.stringify({
          name: file.name,
          size: file.size,
          folderId,
          chunkSize: CHUNK_SIZE,
        }),
      });
      const received = new Set<number>(init.receivedChunks ?? []);
      const chunkSize = init.chunkSize || CHUNK_SIZE;
      const startTime = performance.now();
      let completedBytes = 0;
      for (const idx of received) {
        const s = idx * chunkSize;
        completedBytes += Math.min(chunkSize, Math.max(0, file.size - s));
      }

      const sendChunk = (idx: number, blob: Blob, baseBytes: number) =>
        new Promise<void>((resolve, reject) => {
          const xhr = new XMLHttpRequest();
          xhr.open(
            'PUT',
            `/api/v1/uploads/${encodeURIComponent(init.uploadId)}/chunk/${idx}`,
          );
          xhr.withCredentials = true;
          xhr.upload.onprogress = (ev) => {
            if (ev.lengthComputable && onProgress) {
              const totalLoaded = Math.min(file.size, baseBytes + ev.loaded);
              const elapsed = Math.max(0.05, (performance.now() - startTime) / 1000);
              onProgress(
                Math.min(99, Math.round((totalLoaded / file.size) * 100)),
                totalLoaded / elapsed,
              );
            }
          };
          xhr.onload = () => {
            if (xhr.status >= 200 && xhr.status < 300) {
              resolve();
              return;
            }
            let msg = `Échec morceau ${idx + 1} (HTTP ${xhr.status})`;
            try {
              const d = JSON.parse(xhr.responseText);
              if (d?.error) msg = d.error;
            } catch {
              // ignore
            }
            reject(new ApiError(xhr.status, msg));
          };
          xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert'));
          xhr.onabort = () => reject(new ApiError(0, 'Transfert annulé'));
          xhr.send(blob);
        });

      for (let i = 0; i < init.totalChunks; i++) {
        if (received.has(i)) continue;
        const start = i * chunkSize;
        const end = Math.min(file.size, start + chunkSize);
        const slice = file.slice(start, end);
        let lastErr: unknown;
        for (let attempt = 0; attempt < 3; attempt++) {
          try {
            await sendChunk(i, slice, completedBytes);
            lastErr = null;
            break;
          } catch (err) {
            lastErr = err;
            if (err instanceof ApiError && err.status >= 400 && err.status < 500) {
              break;
            }
            await new Promise((r) => setTimeout(r, 800 * (attempt + 1)));
          }
        }
        if (lastErr) {
          throw lastErr;
        }
        completedBytes += end - start;
        if (onProgress) {
          const elapsed = Math.max(0.05, (performance.now() - startTime) / 1000);
          onProgress(
            Math.min(99, Math.round((completedBytes / file.size) * 100)),
            completedBytes / elapsed,
          );
        }
      }

      const rec = await request<FileRecord>(
        `/api/v1/uploads/${encodeURIComponent(init.uploadId)}/complete`,
        { method: 'POST' },
      );
      if (onProgress) onProgress(100);
      return rec;
    }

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

  webdavFetchText(mountId: string, relPath: string): Promise<string> {
    return fetchRemoteText(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/download?path=${encodeURIComponent(relPath)}`,
      'WebDAV',
    );
  },

  webdavUpload(
    mountId: string,
    relDir: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<{ path: string }> {
    const qs = relDir ? `?path=${encodeURIComponent(relDir)}` : '';
    return xhrUploadFile<{ path: string }>(
      `/api/v1/webdav-mounts/${encodeURIComponent(mountId)}/upload${qs}`,
      file,
      'WebDAV',
      'path',
      onProgress,
    );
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

  runSyncJob(id: string, forceDeleteGuard = false): Promise<{ started: boolean; jobId: string }> {
    return request<{ started: boolean; jobId: string }>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/run`,
      {
        method: 'POST',
        body: JSON.stringify({ forceDeleteGuard }),
      },
    );
  },

  runAllSyncJobs(): Promise<{ started: number }> {
    return request<{ started: number }>('/api/v1/sync-jobs/run-all', {
      method: 'POST',
    });
  },

  dryRunSyncJob(id: string): Promise<SyncDryRunResult> {
    return request<SyncDryRunResult>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/dry-run`,
      { method: 'POST' },
    );
  },

  resetSyncJobState(id: string): Promise<{ reset: boolean }> {
    return request<{ reset: boolean }>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/reset-state`,
      { method: 'POST' },
    );
  },

  cancelSyncJob(id: string): Promise<{ cancelled: boolean; jobId: string }> {
    return request<{ cancelled: boolean; jobId: string }>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/cancel`,
      { method: 'POST' },
    );
  },

  listSyncJobRuns(id: string): Promise<{ runs: SyncRun[] }> {
    return request<{ runs: SyncRun[] }>(`/api/v1/sync-jobs/${encodeURIComponent(id)}/runs`);
  },

  browseSyncJob(id: string, relPath = '', q = ''): Promise<SyncBrowseResponse> {
    const params = new URLSearchParams();
    if (relPath) params.set('path', relPath);
    if (q) params.set('q', q);
    const qs = params.toString();
    return request<SyncBrowseResponse>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/browse${qs ? `?${qs}` : ''}`,
    );
  },

  syncJobDownloadUrl(id: string, relPath: string, inline = false): string {
    const params = new URLSearchParams({ path: relPath });
    if (inline) params.set('inline', '1');
    return `/api/v1/sync-jobs/${encodeURIComponent(id)}/download?${params.toString()}`;
  },

  restoreSyncJobFiles(
    id: string,
    paths: string[],
    opts: { targetFolderId?: string | null; useJobFolder?: boolean } = {},
  ): Promise<{ restored: number; errors?: string[] }> {
    return request<{ restored: number; errors?: string[] }>(
      `/api/v1/sync-jobs/${encodeURIComponent(id)}/restore`,
      {
        method: 'POST',
        body: JSON.stringify({
          paths,
          targetFolderId: opts.targetFolderId ?? null,
          useJobFolder: opts.useJobFolder ?? false,
        }),
      },
    );
  },

  listDrops(): Promise<{ drops: DropLinkRecord[] }> {
    return request<{ drops: DropLinkRecord[] }>('/api/v1/drops');
  },

  createDrop(payload: {
    folderId: string | null;
    title: string;
    password?: string;
    expiresInHours?: number | null;
    maxFiles?: number | null;
    maxTotalBytes?: number | null;
    maxFileBytes?: number | null;
  }): Promise<DropLinkRecord> {
    return request<DropLinkRecord>('/api/v1/drops', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  deleteDrop(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/drops/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  getPublicDrop(token: string): Promise<PublicDropInfo> {
    return request<PublicDropInfo>(`/api/v1/public/drops/${encodeURIComponent(token)}`);
  },

  unlockPublicDrop(token: string, password: string): Promise<{ unlocked: boolean }> {
    return request<{ unlocked: boolean }>(
      `/api/v1/public/drops/${encodeURIComponent(token)}/unlock`,
      {
        method: 'POST',
        body: JSON.stringify({ password }),
      },
    );
  },

  uploadPublicDrop(
    token: string,
    file: File,
    onProgress?: (pct: number) => void,
  ): Promise<{ id: string; name: string; size: number }> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', `/api/v1/public/drops/${encodeURIComponent(token)}/upload`);
      xhr.withCredentials = true;
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.round((ev.loaded / ev.total) * 100));
        }
      };
      xhr.onload = () => {
        let data: Record<string, unknown> | null = null;
        try {
          data = JSON.parse(xhr.responseText) as Record<string, unknown>;
        } catch {
          // ignore
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(data as { id: string; name: string; size: number });
        } else {
          const msg =
            (data && typeof data.error === 'string' && data.error) ||
            `Échec de l'envoi (HTTP ${xhr.status})`;
          reject(new ApiError(xhr.status, msg, data));
        }
      };
      xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert'));
      const fd = new FormData();
      fd.append('file', file, file.name);
      xhr.send(fd);
    });
  },

  listUserDirectory(): Promise<{ users: DirectoryUser[] }> {
    return request<{ users: DirectoryUser[] }>('/api/v1/users/directory');
  },

  listUserSharesSent(): Promise<{ shares: UserShareRecord[] }> {
    return request<{ shares: UserShareRecord[] }>('/api/v1/user-shares');
  },

  createUserShare(payload: {
    kind: 'file' | 'folder';
    id: string;
    recipientId: string;
    permission: 'read' | 'write';
  }): Promise<UserShareRecord> {
    return request<UserShareRecord>('/api/v1/user-shares', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  updateUserSharePermission(id: string, permission: 'read' | 'write'): Promise<{ permission: string }> {
    return request<{ permission: string }>(`/api/v1/user-shares/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify({ permission }),
    });
  },

  deleteUserShare(id: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/user-shares/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  listSharedWithMe(): Promise<{ shares: UserShareRecord[] }> {
    return request<{ shares: UserShareRecord[] }>('/api/v1/shared-with-me');
  },

  listSharedFolder(shareId: string, folderId?: string | null): Promise<SharedWithMeListResponse> {
    const qs = folderId ? `?folder_id=${encodeURIComponent(folderId)}` : '';
    return request<SharedWithMeListResponse>(
      `/api/v1/shared-with-me/${encodeURIComponent(shareId)}/list${qs}`,
    );
  },

  sharedDownloadUrl(shareId: string, fileId?: string | null, inline = false): string {
    const params = new URLSearchParams();
    if (fileId) params.set('file_id', fileId);
    if (inline) params.set('inline', '1');
    const qs = params.toString();
    return `/api/v1/shared-with-me/${encodeURIComponent(shareId)}/download${qs ? `?${qs}` : ''}`;
  },

  uploadToSharedFolder(
    shareId: string,
    file: File,
    folderId?: string | null,
    onProgress?: (pct: number) => void,
  ): Promise<FileRecord> {
    return new Promise((resolve, reject) => {
      const qs = folderId ? `?folder_id=${encodeURIComponent(folderId)}` : '';
      const xhr = new XMLHttpRequest();
      xhr.open('POST', `/api/v1/shared-with-me/${encodeURIComponent(shareId)}/upload${qs}`);
      xhr.withCredentials = true;
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.round((ev.loaded / ev.total) * 100));
        }
      };
      xhr.onload = () => {
        let data: Record<string, unknown> | null = null;
        try {
          data = JSON.parse(xhr.responseText) as Record<string, unknown>;
        } catch {
          // ignore
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(data as unknown as FileRecord);
        } else {
          const msg =
            (data && typeof data.error === 'string' && data.error) ||
            `Échec de l'envoi (HTTP ${xhr.status})`;
          reject(new ApiError(xhr.status, msg, data));
        }
      };
      xhr.onerror = () => reject(new ApiError(0, 'Erreur réseau pendant le transfert'));
      const fd = new FormData();
      fd.append('file', file, file.name);
      xhr.send(fd);
    });
  },

  listPasskeys(): Promise<{ passkeys: PasskeyRecord[] }> {
    return request<{ passkeys: PasskeyRecord[] }>('/api/v1/account/passkeys');
  },

  beginPasskeyRegister(): Promise<{ sessionId: string; options: Record<string, unknown> }> {
    return request<{ sessionId: string; options: Record<string, unknown> }>(
      '/api/v1/account/passkeys/register/begin',
      { method: 'POST', body: JSON.stringify({}) },
    );
  },

  finishPasskeyRegister(
    sessionId: string,
    name: string,
    credential: Record<string, unknown>,
  ): Promise<PasskeyRecord> {
    return request<PasskeyRecord>('/api/v1/account/passkeys/register/finish', {
      method: 'POST',
      body: JSON.stringify({ sessionId, name, credential }),
    });
  },

  renamePasskey(id: string, name: string): Promise<{ name: string }> {
    return request<{ name: string }>(`/api/v1/account/passkeys/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify({ name }),
    });
  },

  deletePasskey(id: string, password?: string): Promise<{ deleted: boolean }> {
    return request<{ deleted: boolean }>(`/api/v1/account/passkeys/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      body: JSON.stringify(password ? { password } : {}),
    });
  },

  beginPasskeyLogin(): Promise<{ sessionId: string; options: Record<string, unknown> }> {
    return request<{ sessionId: string; options: Record<string, unknown> }>(
      '/api/v1/auth/passkey/login/begin',
      { method: 'POST', body: JSON.stringify({}) },
    );
  },

  finishPasskeyLogin(
    sessionId: string,
    credential: Record<string, unknown>,
  ): Promise<{ user: User }> {
    return request<{ user: User }>('/api/v1/auth/passkey/login/finish', {
      method: 'POST',
      body: JSON.stringify({ sessionId, credential }),
    });
  },
};
