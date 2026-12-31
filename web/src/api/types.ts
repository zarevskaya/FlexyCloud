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
  content?: boolean;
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
  failClosed?: boolean;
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
  alertSyncError?: boolean;
}

export interface OIDCConfigView {
  enabled: boolean;
  providerName: string;
  issuerUrl: string;
  clientId: string;
  hasClientSecret: boolean;
  scopes: string;
  autoCreateUsers: boolean;
  callbackUrl: string;
}

export interface AuthStatus {
  version?: string;
  setup: boolean;
  loggedIn: boolean;
  user: User | null;
  preferences?: UserPreferences | null;
  branding?: Branding | null;
  oidc?: {
    enabled: boolean;
    providerName: string;
  };
  passkeysAvailable?: boolean;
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
  syncJobs: boolean;
  services: boolean;
  recentActivity: boolean;
  recentActivityLimit: number;
  adminOverview: boolean;
}

export type DarkAmbiance =
  | 'graphite'
  | 'noir'
  | 'nuit'
  | 'moka'
  | 'catppuccin'
  | 'gruvbox'
  | 'nord'
  | 'tokyo'
  | 'dracula'
  | 'rose-pine'
  | 'forest';

export type AccentColor =
  | 'sky'
  | 'indigo'
  | 'violet'
  | 'emerald'
  | 'cyan'
  | 'amber'
  | 'coral'
  | 'rose'
  | 'slate';

export type ProgressFx = 'aucun' | 'shimmer' | 'pulse' | 'rayures' | 'flux' | 'neon';

export type FilesLayout = 'centered' | 'full' | 'split';
export type FilesClickBehavior = 'resume' | 'root';

export interface UserPreferences {
  theme: 'dark' | 'midnight' | 'light' | 'system';
  ambiance: DarkAmbiance;
  accent: 'auto' | AccentColor;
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
  antiCoilWhine: boolean;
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
  loginAccent: AccentColor;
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
  snippets?: Record<string, string>;
}

export interface PhotoItem extends FileRecord {
  takenAt: number;
  mediaKind: 'image' | 'video';
}

export interface PhotosResponse {
  items: PhotoItem[];
  total: number;
  offset: number;
  limit: number;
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
    antivirus?: { enabled: boolean; mode: string };
    autoBackup?: { count: number; max: number; lastAt: number } | null;
    totpEnabled: boolean;
    trashRetentionDays: number;
  };
  sync?: {
    total: number;
    enabled: number;
    running: number;
    errors: number;
    jobs: SyncJob[];
  };
  admin: DashboardAdminSummary | null;
  recentFiles: FileRecord[];
  folderPaths: Record<string, string>;
  recentAudit: AuditEntry[];
}

export interface SyncActionDetail {
  action: 'upload' | 'download' | 'delete_local' | 'delete_remote' | 'conflict_keep_both' | 'error';
  path: string;
  size?: number;
  error?: string;
}

export interface SyncDryRunResult {
  items: SyncActionDetail[];
  totalItems: number;
  truncated: boolean;
  uploaded: number;
  downloaded: number;
  deletedLocal: number;
  deletedRemote: number;
  conflicts: number;
  skipped: number;
  bytesToTransfer: number;
  deleteGuardAlert: boolean;
  deleteGuardReason?: string;
}

export interface SyncProgress {
  phase: 'scanning' | 'syncing';
  action: '' | 'upload' | 'download' | 'delete';
  currentFile: string;
  filesDone: number;
  filesTotal: number;
  bytesDone: number;
  bytesTotal: number;
  bytesPerSec: number;
  uploaded: number;
  downloaded: number;
  deleted: number;
  skipped: number;
  failed?: number;
  startedAt: number;
}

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
  scheduleTime?: string;
  autoOnChange: boolean;
  excludePatterns?: string;
  bandwidthLimitKbps?: number;
  concurrency?: number;
  maxDeletePct?: number;
  continueOnError?: boolean;
  enabled: boolean;
  lastRunAt: number | null;
  nextRunAt?: number | null;
  lastStatus: '' | 'running' | 'ok' | 'partial' | 'guard_blocked' | 'error';
  lastError: string;
  lastSummary: string;
  running: boolean;
  progress?: SyncProgress | null;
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
  scheduleTime?: string;
  autoOnChange: boolean;
  excludePatterns?: string;
  bandwidthLimitKbps?: number;
  concurrency?: number;
  maxDeletePct?: number;
  continueOnError?: boolean;
  enabled?: boolean;
}

export interface SyncRun {
  id: string;
  jobId: string;
  trigger: 'manual' | 'schedule' | 'auto';
  status: 'running' | 'ok' | 'partial' | 'guard_blocked' | 'error';
  uploaded: number;
  downloaded: number;
  deleted: number;
  conflicts: number;
  skipped: number;
  failed?: number;
  bytesTransferred: number;
  errorMsg: string;
  detailsJson?: string;
  startedAt: number;
  finishedAt: number | null;
}

export interface SyncBrowseFolder {
  name: string;
  path: string;
  fileCount: number;
}

export interface SyncBrowseFile {
  name: string;
  path: string;
  size: number;
  modTime: number;
  mimeType: string;
}

export interface SyncBrowseResponse {
  path: string;
  folders: SyncBrowseFolder[];
  files: SyncBrowseFile[];
  totalFiles: number;
}

export interface StorageFileEntry {
  id: string;
  folderId: string | null;
  folderPath: string;
  name: string;
  size: number;
  mimeType: string;
  sha256: string;
  createdAt: number;
}

export interface DuplicateGroup {
  sha256: string;
  size: number;
  count: number;
  reclaimableBytes: number;
  files: StorageFileEntry[];
}

export interface StorageAnalysisResponse {
  totalFiles: number;
  totalBytes: number;
  duplicateGroupsCount: number;
  duplicateFilesCount: number;
  totalReclaimableBytes: number;
  largestFiles: StorageFileEntry[];
  duplicateGroups: DuplicateGroup[];
}

export interface DropLinkRecord {
  id: string;
  token: string;
  folderId: string | null;
  folderName: string;
  title: string;
  hasPassword: boolean;
  expiresAt: number | null;
  maxFiles: number | null;
  maxTotalBytes: number | null;
  maxFileBytes: number | null;
  uploadedFiles: number;
  uploadedBytes: number;
  createdAt: number;
}

export interface PublicDropInfo {
  title: string;
  hasPassword: boolean;
  unlocked: boolean;
  expiresAt: number | null;
  maxFiles: number | null;
  maxTotalBytes: number | null;
  maxFileBytes: number | null;
  uploadedFiles: number;
  uploadedBytes: number;
  remainingFiles: number | null;
  remainingBytes: number | null;
}

export interface DirectoryUser {
  id: string;
  username: string;
}

export interface UserShareRecord {
  id: string;
  ownerId: string;
  ownerUsername: string;
  recipientId: string;
  recipientUsername: string;
  kind: 'file' | 'folder';
  folderId: string | null;
  fileId: string | null;
  itemName: string;
  permission: 'read' | 'write';
  createdAt: number;
}

export interface SharedWithMeListResponse {
  share: UserShareRecord;
  folderId: string;
  breadcrumbs: Folder[];
  folders: Folder[];
  files: FileRecord[];
}

export interface PasskeyRecord {
  id: string;
  name: string;
  backupEligible: boolean;
  backupState: boolean;
  createdAt: number;
  lastUsedAt: number | null;
}
