import {
  DragEvent,
  FormEvent,
  lazy,
  MouseEvent as ReactMouseEvent,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import {
  Archive,
  CheckSquare,
  ChevronRight,
  Cloud,
  Download,
  Eye,
  FilePenLine,
  FilePlus2,
  Folder as FolderIcon,
  FolderInput,
  FolderOpen,
  FolderPlus,
  FolderUp,
  History,
  Home,
  LayoutGrid,
  List,
  MoreHorizontal,
  PackageOpen,
  Pencil,
  Search,
  Share2,
  SlidersHorizontal,
  Square,
  Star,
  Tag,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import {
  api,
  ApiError,
  Branding,
  FileRecord,
  FileTag,
  Folder,
  getPreviewKind,
  hasThumbnail,
  isEditableText,
  S3MountSummary,
  SearchFilters,
  SFTPMountSummary,
  User,
  UserPreferences,
  WebDAVMountSummary,
} from '../api/client';
import { ContextMenu, ContextMenuItem } from '../components/ContextMenu';
import { DriveSidebar, DriveTabMode } from '../components/DriveSidebar';
import { FileIconBadge } from '../components/FileIconBadge';
import {
  FileTagsModal,
  FileVersionsModal,
  tagColorStyle,
} from '../components/FileVersionsAndTagsModal';
import { formatBytes, formatDate, formatSpeed } from '../utils/format';
import { FOLDER_COLOR_OPTIONS, getFolderIconStyle, resolveEffectiveTheme } from '../utils/theme';
import {
  collectDroppedEntries,
  collectInputFolderEntries,
  UploadEntry,
} from '../utils/folderDrop';

const PreviewModal = lazy(() =>
  import('../components/PreviewModal').then((m) => ({ default: m.PreviewModal })),
);
const TextEditorModal = lazy(() =>
  import('../components/TextEditorModal').then((m) => ({ default: m.TextEditorModal })),
);
const MoveModal = lazy(() =>
  import('../components/MoveModal').then((m) => ({ default: m.MoveModal })),
);
const ShareModal = lazy(() =>
  import('../components/ShareModal').then((m) => ({ default: m.ShareModal })),
);
const SharesView = lazy(() =>
  import('../components/SharesView').then((m) => ({ default: m.SharesView })),
);
const SyncView = lazy(() =>
  import('../components/SyncView').then((m) => ({ default: m.SyncView })),
);
const PhotosView = lazy(() =>
  import('../components/PhotosView').then((m) => ({ default: m.PhotosView })),
);
const DashboardView = lazy(() =>
  import('../components/DashboardView').then((m) => ({ default: m.DashboardView })),
);
const SettingsView = lazy(() =>
  import('../components/SettingsView').then((m) => ({ default: m.SettingsView })),
);
const FavoritesView = lazy(() =>
  import('../components/FavoritesView').then((m) => ({ default: m.FavoritesView })),
);
const TrashView = lazy(() =>
  import('../components/TrashView').then((m) => ({ default: m.TrashView })),
);
const RemoteBrowserView = lazy(() =>
  import('../components/RemoteBrowserView').then((m) => ({ default: m.RemoteBrowserView })),
);

function ViewFallback() {
  return (
    <div className="cloud-panel flex items-center justify-center rounded-2xl border py-16 text-xs text-slate-400">
      Chargement…
    </div>
  );
}

interface DrivePageProps {
  user: User;
  prefs: UserPreferences;
  branding: Branding;
  appVersion: string;
  onPrefsChange: (next: UserPreferences) => void;
  onWallpaperChanged: () => void;
  onBrandingChange: (next: Branding) => void;
  onUserUpdated: (patch: Partial<User>) => void;
  onLogout: () => void;
  onSessionExpired: () => void;
}

interface UploadItem {
  id: string;
  name: string;
  progress: number;
  speedBps?: number;
  error?: string;
}

interface ToastState {
  type: 'ok' | 'err';
  text: string;
  undo?: () => void;
}

interface InternalDragItem {
  kind: 'file' | 'folder';
  id: string;
  name: string;
  parentId?: string | null;
}

type SortKey = 'name' | 'size' | 'date';
type ViewMode = 'list' | 'grid';
type TabMode = DriveTabMode;

interface NavLocation {
  tab: TabMode;
  folderId: string | null;
  mountId: string | null;
  remotePath: string;
}

const VALID_TABS = new Set<TabMode>([
  'dashboard',
  'files',
  'photos',
  'favorites',
  'shares',
  'sync',
  'trash',
  'settings',
  's3',
  'sftp',
  'webdav',
]);

function parseNavHash(fallbackTab: TabMode): NavLocation {
  const rawHash = window.location.hash.replace(/^#\/?/, '').trim();
  if (!rawHash) {
    return { tab: fallbackTab, folderId: null, mountId: null, remotePath: '' };
  }
  const qIdx = rawHash.indexOf('?');
  const pathPart = qIdx >= 0 ? rawHash.slice(0, qIdx) : rawHash;
  const queryPart = qIdx >= 0 ? rawHash.slice(qIdx + 1) : '';
  const remotePath = queryPart ? new URLSearchParams(queryPart).get('path') || '' : '';

  const [seg0, ...rest] = pathPart.split('/');
  const candidate = seg0 as TabMode;
  if (!VALID_TABS.has(candidate)) {
    return { tab: fallbackTab, folderId: null, mountId: null, remotePath: '' };
  }
  let decodedRest: string | null = null;
  if (rest.length > 0) {
    try {
      decodedRest = decodeURIComponent(rest.join('/')) || null;
    } catch {
      decodedRest = rest.join('/') || null;
    }
  }
  if (candidate === 'files') {
    return { tab: 'files', folderId: decodedRest, mountId: null, remotePath: '' };
  }
  if (candidate === 's3' || candidate === 'sftp' || candidate === 'webdav') {
    return { tab: candidate, folderId: null, mountId: decodedRest, remotePath };
  }
  return { tab: candidate, folderId: null, mountId: null, remotePath: '' };
}

function buildNavHash(
  tab: TabMode,
  folderId: string | null,
  activeMountId: string | null,
  activeSftpId: string | null,
  activeWebdavId: string | null,
  remotePath: string,
): string {
  if (tab === 'files' && folderId) {
    return `#/files/${encodeURIComponent(folderId)}`;
  }
  const qs = remotePath ? `?path=${encodeURIComponent(remotePath)}` : '';
  if (tab === 's3' && activeMountId) {
    return `#/s3/${encodeURIComponent(activeMountId)}${qs}`;
  }
  if (tab === 'sftp' && activeSftpId) {
    return `#/sftp/${encodeURIComponent(activeSftpId)}${qs}`;
  }
  if (tab === 'webdav' && activeWebdavId) {
    return `#/webdav/${encodeURIComponent(activeWebdavId)}${qs}`;
  }
  return `#/${tab}`;
}

const INTERNAL_DRAG_MIME = 'application/x-cloud-item';
const FILE_PAGE_STEP = 120;

function readInitialViewMode(): ViewMode {
  try {
    return window.localStorage.getItem('cloud_view_mode') === 'grid' ? 'grid' : 'list';
  } catch {
    return 'list';
  }
}

function readInitialSortKey(): SortKey {
  try {
    const v = window.localStorage.getItem('cloud_sort_key');
    return v === 'date' || v === 'size' ? v : 'name';
  } catch {
    return 'name';
  }
}

function fileExtension(name: string): string {
  const dot = name.lastIndexOf('.');
  if (dot <= 0 || dot === name.length - 1) return '';
  return name.slice(dot + 1).slice(0, 6).toUpperCase();
}

export function DrivePage({
  user,
  prefs,
  branding,
  appVersion,
  onPrefsChange,
  onWallpaperChanged,
  onBrandingChange,
  onUserUpdated,
  onLogout,
  onSessionExpired,
}: DrivePageProps) {
  const initialNav = useMemo(
    () => parseNavHash(prefs.startTab || 'files'),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );
  const [tab, setTab] = useState<TabMode>(initialNav.tab);
  const [viewMode, setViewMode] = useState<ViewMode>(() => prefs.defaultView || readInitialViewMode());
  const [folderId, setFolderId] = useState<string | null>(initialNav.folderId);
  const [breadcrumbs, setBreadcrumbs] = useState<Folder[]>([]);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [files, setFiles] = useState<FileRecord[]>([]);
  const [usedBytes, setUsedBytes] = useState<number>(0);
  const [quotaBytes, setQuotaBytes] = useState<number | null>(user.quotaBytes);
  const [diskTotalBytes, setDiskTotalBytes] = useState<number>(0);
  const [diskFreeBytes, setDiskFreeBytes] = useState<number>(0);
  const [trashCount, setTrashCount] = useState<number>(0);
  const [starredCount, setStarredCount] = useState<number>(0);
  const [dashboardKey, setDashboardKey] = useState<number>(0);

  // Favoris
  const [favFolders, setFavFolders] = useState<Folder[]>([]);
  const [favFiles, setFavFiles] = useState<FileRecord[]>([]);
  const [favPaths, setFavPaths] = useState<Record<string, string>>({});

  // Montages externes (S3 + SFTP + WebDAV)
  const [s3Mounts, setS3Mounts] = useState<S3MountSummary[]>([]);
  const [activeMountId, setActiveMountId] = useState<string | null>(
    initialNav.tab === 's3' ? initialNav.mountId : null,
  );
  const [sftpMounts, setSftpMounts] = useState<SFTPMountSummary[]>([]);
  const [activeSftpId, setActiveSftpId] = useState<string | null>(
    initialNav.tab === 'sftp' ? initialNav.mountId : null,
  );
  const [webdavMounts, setWebdavMounts] = useState<WebDAVMountSummary[]>([]);
  const [activeWebdavId, setActiveWebdavId] = useState<string | null>(
    initialNav.tab === 'webdav' ? initialNav.mountId : null,
  );
  const [remotePath, setRemotePath] = useState<string>(initialNav.remotePath);

  // Synchronisation de l'historique navigateur (Précédent / Suivant + F5)
  const applyingPopstateRef = useRef(false);
  const initializedHistoryRef = useRef(false);

  useEffect(() => {
    const nextHash = buildNavHash(
      tab,
      folderId,
      activeMountId,
      activeSftpId,
      activeWebdavId,
      remotePath,
    );
    if (!initializedHistoryRef.current) {
      initializedHistoryRef.current = true;
      if (window.location.hash !== nextHash) {
        window.history.replaceState(null, '', nextHash);
      }
      return;
    }
    if (applyingPopstateRef.current) {
      applyingPopstateRef.current = false;
      return;
    }
    if (window.location.hash === nextHash) {
      return;
    }
    // Si un montage vient d'être auto-sélectionné depuis `#/s3` sans ID, remplace l'entrée au lieu d'empiler
    const currentHash = window.location.hash;
    if (currentHash === `#/${tab}` && nextHash.startsWith(`#/${tab}/`) && (tab === 's3' || tab === 'sftp' || tab === 'webdav')) {
      window.history.replaceState(null, '', nextHash);
      return;
    }
    window.history.pushState(null, '', nextHash);
  }, [tab, folderId, activeMountId, activeSftpId, activeWebdavId, remotePath]);

  useEffect(() => {
    const onPopState = () => {
      const nav = parseNavHash(prefs.startTab || 'files');
      applyingPopstateRef.current = true;
      setTab(nav.tab);
      setFolderId(nav.tab === 'files' ? nav.folderId : null);
      setRemotePath(nav.remotePath);
      if (nav.tab === 's3' && nav.mountId) setActiveMountId(nav.mountId);
      if (nav.tab === 'sftp' && nav.mountId) setActiveSftpId(nav.mountId);
      if (nav.tab === 'webdav' && nav.mountId) setActiveWebdavId(nav.mountId);
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, [prefs.startTab]);

  // Sélection multiple
  const [selectedFiles, setSelectedFiles] = useState<Set<string>>(new Set());
  const [selectedFolders, setSelectedFolders] = useState<Set<string>>(new Set());
  const [batchBusy, setBatchBusy] = useState(false);

  // Corbeille
  const [trashFolders, setTrashFolders] = useState<Folder[]>([]);
  const [trashFiles, setTrashFiles] = useState<FileRecord[]>([]);
  const [trashBytes, setTrashBytes] = useState<number>(0);

  // Recherche globale & filtres
  const [search, setSearch] = useState<string>('');
  const [showFilters, setShowFilters] = useState<boolean>(false);
  const [filters, setFilters] = useState<SearchFilters>({
    type: '',
    tag: '',
    days: '',
    size: '',
  });
  const [searchLoading, setSearchLoading] = useState<boolean>(false);
  const [searchResults, setSearchResults] = useState<{
    folders: Folder[];
    files: FileRecord[];
    folderPaths: Record<string, string>;
    snippets?: Record<string, string>;
  } | null>(null);

  // Tags colorés & historique des versions
  const [allTags, setAllTags] = useState<FileTag[]>([]);
  const [fileTagsMap, setFileTagsMap] = useState<Record<string, string[]>>({});
  const [versionsTarget, setVersionsTarget] = useState<FileRecord | null>(null);
  const [tagsTarget, setTagsTarget] = useState<FileRecord | null>(null);

  const [loading, setLoading] = useState<boolean>(true);
  const [sortKey, setSortKey] = useState<SortKey>(readInitialSortKey);
  const [visibleFileLimit, setVisibleFileLimit] = useState<number>(FILE_PAGE_STEP);
  const [draggingExternal, setDraggingExternal] = useState<boolean>(false);
  const [dropTargetId, setDropTargetId] = useState<string | null>(null);

  const [uploads, setUploads] = useState<UploadItem[]>([]);
  const [toast, setToast] = useState<ToastState | null>(null);
  const [inspectedItem, setInspectedItem] = useState<
    { kind: 'file'; file: FileRecord } | { kind: 'folder'; folder: Folder } | null
  >(null);

  // Menu contextuel clic-droit / bouton ⋯
  const [ctxMenu, setCtxMenu] = useState<{
    x: number;
    y: number;
    items: ContextMenuItem[];
  } | null>(null);

  // Modales
  const [showNewFolder, setShowNewFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [newFolderColor, setNewFolderColor] = useState<string>('');
  const [creatingFolder, setCreatingFolder] = useState(false);

  const [previewFile, setPreviewFile] = useState<FileRecord | null>(null);
  const [previewSiblings, setPreviewSiblings] = useState<FileRecord[] | null>(null);
  const [editorState, setEditorState] = useState<{ open: boolean; file: FileRecord | null }>({
    open: false,
    file: null,
  });
  const [renameTarget, setRenameTarget] = useState<{
    kind: 'file' | 'folder';
    id: string;
    name: string;
    color?: string | null;
  } | null>(null);
  const [renameValue, setRenameValue] = useState('');
  const [renameColor, setRenameColor] = useState<string>('');
  const [renaming, setRenaming] = useState(false);

  const [moveTarget, setMoveTarget] = useState<{
    kind: 'file' | 'folder' | 'batch';
    id: string;
    name: string;
    currentParentId: string | null;
    forbiddenFolderIds?: string[];
  } | null>(null);

  const [shareTarget, setShareTarget] = useState<{
    kind: 'file' | 'folder';
    id: string;
    name: string;
  } | null>(null);

  const [confirmAction, setConfirmAction] = useState<{
    title: string;
    description: string;
    confirmLabel: string;
    run: () => Promise<void>;
  } | null>(null);

  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const folderInputRef = useRef<HTMLInputElement | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const dragCounter = useRef(0);
  const toastTimer = useRef<number | null>(null);

  const clearSelection = useCallback(() => {
    setSelectedFiles(new Set());
    setSelectedFolders(new Set());
  }, []);

  const changeViewMode = useCallback(
    (mode: ViewMode) => {
      setViewMode(mode);
      try {
        window.localStorage.setItem('cloud_view_mode', mode);
      } catch {
        // ignore storage quota errors
      }
      if (prefs.defaultView !== mode) {
        onPrefsChange({ ...prefs, defaultView: mode });
        void api
          .updatePreferences({ defaultView: mode })
          .then((updated) => onPrefsChange(updated))
          .catch(() => {});
      }
    },
    [prefs, onPrefsChange],
  );

  const changeFilesLayout = useCallback(
    (layout: UserPreferences['filesLayout']) => {
      if ((prefs.filesLayout || 'centered') === layout) return;
      onPrefsChange({ ...prefs, filesLayout: layout });
      void api
        .updatePreferences({ filesLayout: layout })
        .then((updated) => onPrefsChange(updated))
        .catch(() => {});
    },
    [prefs, onPrefsChange],
  );

  const changeSortKey = useCallback((key: SortKey) => {
    setSortKey(key);
    try {
      window.localStorage.setItem('cloud_sort_key', key);
    } catch {
      // ignore storage quota errors
    }
  }, []);

  useEffect(() => {
    setViewMode(prefs.defaultView);
    try {
      window.localStorage.setItem('cloud_view_mode', prefs.defaultView);
    } catch {
      // ignore storage quota errors
    }
  }, [prefs.defaultView]);

  // Raccourcis clavier : "/" ou "Ctrl+K" pour focaliser la recherche
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (tab !== 'files') return;
      const target = e.target as HTMLElement | null;
      const inField =
        target &&
        (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable);
      if ((e.key === '/' && !inField) || ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k')) {
        e.preventDefault();
        searchInputRef.current?.focus();
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [tab]);

  const notify = useCallback((type: 'ok' | 'err', text: string, undo?: () => void) => {
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    setToast({ type, text, undo });
    toastTimer.current = window.setTimeout(() => {
      setToast((cur) => (cur?.text === text ? null : cur));
    }, undo ? 6000 : 4000);
  }, []);

  const handleApiError = useCallback(
    (err: unknown, fallback: string) => {
      if (err instanceof ApiError && err.status === 401) {
        onSessionExpired();
        return;
      }
      notify('err', err instanceof ApiError ? err.message : fallback);
    },
    [notify, onSessionExpired],
  );

  const loadFolder = useCallback(
    async (targetId: string | null) => {
      setLoading(true);
      clearSelection();
      try {
        const res = await api.listFiles(targetId);
        setBreadcrumbs(res.breadcrumbs ?? []);
        setFolders(res.folders ?? []);
        setFiles(res.files ?? []);
        setUsedBytes(res.usedBytes ?? 0);
        setQuotaBytes(res.quotaBytes);
        if (typeof res.diskTotalBytes === 'number') setDiskTotalBytes(res.diskTotalBytes);
        if (typeof res.diskFreeBytes === 'number') setDiskFreeBytes(res.diskFreeBytes);
        setTrashCount(res.trashCount ?? 0);
        if (typeof res.starredCount === 'number') {
          setStarredCount(res.starredCount);
        }
      } catch (err) {
        handleApiError(err, 'Chargement impossible.');
      } finally {
        setLoading(false);
      }
    },
    [clearSelection, handleApiError],
  );

  const loadTrash = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listTrash();
      setTrashFolders(res.folders ?? []);
      setTrashFiles(res.files ?? []);
      setTrashBytes(res.totalBytes ?? 0);
      setTrashCount(res.count ?? 0);
    } catch (err) {
      handleApiError(err, 'Chargement de la corbeille impossible.');
    } finally {
      setLoading(false);
    }
  }, [handleApiError]);

  const loadFavorites = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listFavorites();
      setFavFolders(res.folders ?? []);
      setFavFiles(res.files ?? []);
      setFavPaths(res.folderPaths ?? {});
      setStarredCount(res.count ?? 0);
    } catch (err) {
      handleApiError(err, 'Chargement des favoris impossible.');
    } finally {
      setLoading(false);
    }
  }, [handleApiError]);

  const loadExternalMounts = useCallback(async () => {
    try {
      const [s3Res, sftpRes, webdavRes] = await Promise.all([
        api.listS3Mounts().catch(() => ({ mounts: [] })),
        api.listSFTPMounts().catch(() => ({ mounts: [] })),
        api.listWebDAVMounts().catch(() => ({ mounts: [] })),
      ]);
      const s3List = s3Res.mounts ?? [];
      const sftpList = sftpRes.mounts ?? [];
      const webdavList = webdavRes.mounts ?? [];
      setS3Mounts(s3List);
      setActiveMountId((cur) => {
        if (cur && s3List.some((m) => m.id === cur)) return cur;
        return s3List[0]?.id ?? null;
      });
      setSftpMounts(sftpList);
      setActiveSftpId((cur) => {
        if (cur && sftpList.some((m) => m.id === cur)) return cur;
        return sftpList[0]?.id ?? null;
      });
      setWebdavMounts(webdavList);
      setActiveWebdavId((cur) => {
        if (cur && webdavList.some((m) => m.id === cur)) return cur;
        return webdavList[0]?.id ?? null;
      });
    } catch {
      // ignore silently
    }
  }, []);

  const loadTags = useCallback(async () => {
    try {
      const res = await api.listTags();
      setAllTags(res.tags ?? []);
      setFileTagsMap(res.fileTags ?? {});
    } catch {
      // ignore silently
    }
  }, []);

  useEffect(() => {
    void loadExternalMounts();
    void loadTags();
  }, [loadExternalMounts, loadTags]);

  const toggleStar = useCallback(
    async (kind: 'file' | 'folder', id: string, current: boolean, name: string) => {
      const next = !current;
      try {
        if (kind === 'file') {
          await api.setFileStarred(id, next);
          setFiles((prev) => prev.map((f) => (f.id === id ? { ...f, starred: next } : f)));
          setSearchResults((prev) =>
            prev
              ? {
                  ...prev,
                  files: prev.files.map((f) => (f.id === id ? { ...f, starred: next } : f)),
                }
              : null,
          );
          if (!next) {
            setFavFiles((prev) => prev.filter((f) => f.id !== id));
          }
        } else {
          await api.setFolderStarred(id, next);
          setFolders((prev) => prev.map((f) => (f.id === id ? { ...f, starred: next } : f)));
          setSearchResults((prev) =>
            prev
              ? {
                  ...prev,
                  folders: prev.folders.map((f) => (f.id === id ? { ...f, starred: next } : f)),
                }
              : null,
          );
          if (!next) {
            setFavFolders((prev) => prev.filter((f) => f.id !== id));
          }
        }
        setStarredCount((c) => Math.max(0, c + (next ? 1 : -1)));
        notify('ok', next ? `« ${name} » ajouté aux favoris.` : `« ${name} » retiré des favoris.`);
        if (tab === 'favorites') {
          void loadFavorites();
        }
      } catch (err) {
        handleApiError(err, 'Mise à jour du favori impossible.');
      }
    },
    [handleApiError, loadFavorites, notify, tab],
  );

  const refreshCurrent = useCallback(async () => {
    if (tab === 'trash') {
      await loadTrash();
    } else if (tab === 'favorites') {
      await loadFavorites();
    } else if (tab === 'files') {
      await loadFolder(folderId);
    }
  }, [folderId, loadFavorites, loadFolder, loadTrash, tab]);

  useEffect(() => {
    clearSelection();
    if (tab === 'trash') {
      void loadTrash();
    } else if (tab === 'favorites') {
      void loadFavorites();
    } else if (tab === 'files') {
      void loadFolder(folderId);
    }
  }, [tab, folderId, clearSelection, loadFavorites, loadFolder, loadTrash]);

  const hasActiveFilter = Boolean(filters.type || filters.tag || filters.days || filters.size);
  const activeFilterCount =
    (filters.type ? 1 : 0) +
    (filters.tag ? 1 : 0) +
    (filters.days ? 1 : 0) +
    (filters.size ? 1 : 0);

  // Recherche globale & filtrée (debounced)
  useEffect(() => {
    const q = search.trim();
    if ((!q && !hasActiveFilter) || tab !== 'files') {
      setSearchResults(null);
      setSearchLoading(false);
      return;
    }
    let active = true;
    setSearchLoading(true);
    const id = window.setTimeout(() => {
      api
        .search(q, filters)
        .then((res) => {
          if (!active) return;
          setSearchResults({
            folders: res.folders ?? [],
            files: res.files ?? [],
            folderPaths: res.folderPaths ?? {},
            snippets: res.snippets ?? {},
          });
        })
        .catch((err) => {
          if (active) handleApiError(err, 'Recherche impossible.');
        })
        .finally(() => {
          if (active) setSearchLoading(false);
        });
    }, 180);
    return () => {
      active = false;
      window.clearTimeout(id);
    };
  }, [search, filters, hasActiveFilter, tab, handleApiError]);

  async function handleExtractZip(file: FileRecord) {
    try {
      const res = await api.extractZip(file.id);
      notify(
        'ok',
        `« ${file.name} » extraite dans « ${res.folder.name} » (${res.extractedFiles} fichier${res.extractedFiles > 1 ? 's' : ''}).`,
      );
      await loadFolder(folderId);
    } catch (err) {
      handleApiError(err, "Décompression de l'archive impossible.");
    }
  }

  // Import de fichiers ou d'arborescences complètes de dossiers
  const handleUploadEntries = useCallback(
    async (entries: UploadEntry[]) => {
      if (entries.length === 0) return;
      if (tab !== 'files') setTab('files');

      const folderCache = new Map<string, string>();
      const baseParent = folderId;
      let uploadedCount = 0;

      for (const entry of entries) {
        const displayName =
          entry.relDirs.length > 0
            ? `${entry.relDirs.join('/')}/${entry.file.name}`
            : entry.file.name;
        const uid = `${Date.now()}-${Math.random().toString(36).slice(2)}`;
        setUploads((prev) => [...prev, { id: uid, name: displayName, progress: 0 }]);

        try {
          let targetFolder = baseParent;
          if (entry.relDirs.length > 0) {
            const cacheKey = entry.relDirs.join('/');
            const cached = folderCache.get(cacheKey);
            if (cached) {
              targetFolder = cached;
            } else {
              const ensured = await api.ensureFolderPath(baseParent, entry.relDirs);
              targetFolder = ensured.folder.id;
              folderCache.set(cacheKey, targetFolder);
            }
          }

          await api.uploadFile(entry.file, targetFolder, (pct, speedBps) => {
            setUploads((prev) =>
              prev.map((u) => (u.id === uid ? { ...u, progress: pct, speedBps } : u)),
            );
          });
          uploadedCount++;
          setUploads((prev) => prev.filter((u) => u.id !== uid));
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) {
            onSessionExpired();
            return;
          }
          const msg = err instanceof ApiError ? err.message : 'Transfert échoué';
          setUploads((prev) =>
            prev.map((u) => (u.id === uid ? { ...u, error: msg } : u)),
          );
          notify('err', `${displayName} : ${msg}`);
        }
      }

      if (uploadedCount > 0) {
        notify(
          'ok',
          uploadedCount === 1
            ? 'Fichier importé.'
            : `${uploadedCount} fichiers importés.`,
        );
        await loadFolder(folderId);
      }
    },
    [folderId, loadFolder, notify, onSessionExpired, tab],
  );

  async function handleCreateFolder(e: FormEvent) {
    e.preventDefault();
    const trimmed = newFolderName.trim();
    if (!trimmed) return;
    setCreatingFolder(true);
    try {
      await api.createFolder(trimmed, folderId, newFolderColor || null);
      setNewFolderName('');
      setNewFolderColor('');
      setShowNewFolder(false);
      notify('ok', `Dossier « ${trimmed} » créé.`);
      await loadFolder(folderId);
    } catch (err) {
      handleApiError(err, 'Création impossible.');
    } finally {
      setCreatingFolder(false);
    }
  }

  async function handleRenameSubmit(e: FormEvent) {
    e.preventDefault();
    if (!renameTarget) return;
    const trimmed = renameValue.trim();
    const colorChanged =
      renameTarget.kind === 'folder' && (renameColor || null) !== (renameTarget.color || null);
    if (!trimmed || (trimmed === renameTarget.name && !colorChanged)) {
      setRenameTarget(null);
      return;
    }
    setRenaming(true);
    try {
      if (renameTarget.kind === 'file') {
        await api.updateFile(renameTarget.id, { name: trimmed });
      } else {
        await api.updateFolder(renameTarget.id, {
          name: trimmed,
          color: renameColor || null,
        });
      }
      setRenameTarget(null);
      notify('ok', trimmed !== renameTarget.name ? `Renommé en « ${trimmed} ».` : 'Dossier mis à jour.');
      await refreshCurrent();
    } catch (err) {
      handleApiError(err, 'Modification impossible.');
    } finally {
      setRenaming(false);
    }
  }

  async function moveItem(
    kind: 'file' | 'folder' | 'batch',
    id: string,
    name: string,
    targetFolderId: string | null,
  ) {
    if (kind === 'batch') {
      const fIds = Array.from(selectedFiles);
      const dIds = Array.from(selectedFolders);
      if (fIds.length === 0 && dIds.length === 0) return;
      setBatchBusy(true);
      try {
        const res = await api.batchMove(fIds, dIds, targetFolderId);
        const total = res.movedFiles + res.movedFolders;
        notify(
          'ok',
          res.skipped > 0
            ? `${total} élément(s) déplacé(s), ${res.skipped} ignoré(s).`
            : `${total} élément(s) déplacé(s).`,
        );
        clearSelection();
        await loadFolder(folderId);
      } catch (err) {
        handleApiError(err, 'Déplacement groupé impossible.');
      } finally {
        setBatchBusy(false);
      }
      return;
    }

    if (kind === 'folder' && id === targetFolderId) return;
    // Ignore silencieusement si l'élément est déjà dans le dossier cible (évite l'erreur "existe déjà")
    if (kind === 'file') {
      const curFile = files.find((f) => f.id === id) || searchResults?.files.find((f) => f.id === id);
      if (curFile && (curFile.folderId ?? null) === (targetFolderId ?? null)) return;
    } else if (kind === 'folder') {
      const curDir = folders.find((f) => f.id === id) || searchResults?.folders.find((f) => f.id === id);
      if (curDir && (curDir.parentId ?? null) === (targetFolderId ?? null)) return;
    }
    try {
      if (kind === 'file') {
        await api.updateFile(id, { folderId: targetFolderId });
      } else {
        await api.updateFolder(id, { parentId: targetFolderId });
      }
      notify('ok', `« ${name} » déplacé.`);
      await refreshCurrent();
    } catch (err) {
      handleApiError(err, 'Déplacement impossible.');
    }
  }

  async function handleTrash(kind: 'file' | 'folder', id: string, name: string) {
    try {
      if (kind === 'file') {
        await api.trashFile(id);
      } else {
        await api.trashFolder(id);
      }
      notify('ok', `« ${name} » déplacé dans la corbeille.`, () => {
        void api
          .restoreTrash(kind, id)
          .then(() => {
            notify('ok', `« ${name} » restauré.`);
            return loadFolder(folderId);
          })
          .catch((err) => handleApiError(err, 'Restauration impossible.'));
      });
      if (search.trim()) {
        setSearch('');
      }
      await loadFolder(folderId);
    } catch (err) {
      handleApiError(err, 'Mise à la corbeille impossible.');
    }
  }

  async function handleBatchTrash() {
    const fIds = Array.from(selectedFiles);
    const dIds = Array.from(selectedFolders);
    if (fIds.length === 0 && dIds.length === 0) return;
    setBatchBusy(true);
    try {
      const res = await api.batchTrash(fIds, dIds);
      const total = res.trashedFiles + res.trashedFolders;
      notify('ok', `${total} élément(s) déplacé(s) dans la corbeille.`);
      clearSelection();
      await loadFolder(folderId);
    } catch (err) {
      handleApiError(err, 'Mise à la corbeille groupée impossible.');
    } finally {
      setBatchBusy(false);
    }
  }

  async function handleBatchZip() {
    const fIds = Array.from(selectedFiles);
    const dIds = Array.from(selectedFolders);
    if (fIds.length === 0 && dIds.length === 0) return;
    setBatchBusy(true);
    try {
      await api.batchArchiveDownload(fIds, dIds);
      notify('ok', 'Archive ZIP téléchargée.');
    } catch (err) {
      handleApiError(err, 'Création de l’archive impossible.');
    } finally {
      setBatchBusy(false);
    }
  }

  async function handleRestore(kind: 'file' | 'folder', id: string, name: string) {
    try {
      await api.restoreTrash(kind, id);
      notify('ok', `« ${name} » restauré.`);
      await loadTrash();
    } catch (err) {
      handleApiError(err, 'Restauration impossible.');
    }
  }

  function requestPurge(kind: 'file' | 'folder', id: string, name: string) {
    setConfirmAction({
      title: 'Supprimer définitivement ?',
      description: `« ${name} » sera effacé définitivement du disque. Cette action est irréversible.`,
      confirmLabel: 'Supprimer définitivement',
      run: async () => {
        try {
          await api.purgeTrashItem(kind, id);
          notify('ok', `« ${name} » supprimé définitivement.`);
          await loadTrash();
        } catch (err) {
          handleApiError(err, 'Suppression définitive impossible.');
        }
      },
    });
  }

  function requestEmptyTrash() {
    setConfirmAction({
      title: 'Vider la corbeille ?',
      description: `Tous les éléments de la corbeille (${formatBytes(trashBytes)}) seront supprimés définitivement du disque.`,
      confirmLabel: 'Vider la corbeille',
      run: async () => {
        try {
          await api.emptyTrash();
          notify('ok', 'Corbeille vidée.');
          await loadTrash();
        } catch (err) {
          handleApiError(err, 'Vidage impossible.');
        }
      },
    });
  }

  // Menus contextuels (clic droit ou bouton ⋯)
  function openFolderMenu(e: ReactMouseEvent, folder: Folder) {
    e.preventDefault();
    e.stopPropagation();
    setCtxMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        {
          label: 'Ouvrir',
          icon: <FolderOpen className="h-3.5 w-3.5" />,
          onClick: () => {
            setTab('files');
            setSearch('');
            setFolderId(folder.id);
          },
        },
        {
          label: folder.starred ? 'Retirer des favoris' : 'Ajouter aux favoris',
          icon: (
            <Star
              className={`h-3.5 w-3.5 ${folder.starred ? 'fill-amber-400 text-amber-400' : ''}`}
            />
          ),
          onClick: () => void toggleStar('folder', folder.id, Boolean(folder.starred), folder.name),
        },
        {
          label: 'Renommer / Couleur',
          icon: <Pencil className="h-3.5 w-3.5" />,
          onClick: () => {
            setRenameTarget({
              kind: 'folder',
              id: folder.id,
              name: folder.name,
              color: folder.color ?? null,
            });
            setRenameValue(folder.name);
            setRenameColor(folder.color ?? '');
          },
        },
        {
          label: 'Déplacer',
          icon: <FolderInput className="h-3.5 w-3.5" />,
          onClick: () =>
            setMoveTarget({
              kind: 'folder',
              id: folder.id,
              name: folder.name,
              currentParentId: folder.parentId,
            }),
        },
        {
          label: 'Partager',
          icon: <Share2 className="h-3.5 w-3.5" />,
          onClick: () => setShareTarget({ kind: 'folder', id: folder.id, name: folder.name }),
        },
        {
          label: 'Télécharger en ZIP',
          icon: <Archive className="h-3.5 w-3.5" />,
          href: api.folderArchiveUrl(folder.id),
        },
        {
          label: 'Mettre à la corbeille',
          icon: <Trash2 className="h-3.5 w-3.5" />,
          danger: true,
          dividerBefore: true,
          onClick: () => void handleTrash('folder', folder.id, folder.name),
        },
      ],
    });
  }

  function openFileMenu(e: ReactMouseEvent, file: FileRecord) {
    e.preventDefault();
    e.stopPropagation();
    const canPreview = getPreviewKind(file) !== null;
    const canEdit = isEditableText(file);
    const items: ContextMenuItem[] = [];
    if (canPreview) {
      items.push({
        label: 'Aperçu',
        icon: <Eye className="h-3.5 w-3.5" />,
        onClick: () => setPreviewFile(file),
      });
    }
    if (canEdit) {
      items.push({
        label: 'Éditer le texte',
        icon: <FilePenLine className="h-3.5 w-3.5" />,
        onClick: () => setEditorState({ open: true, file }),
      });
    }
    if (file.name.toLowerCase().endsWith('.zip') || file.mimeType === 'application/zip') {
      items.push({
        label: "Extraire l'archive (.zip)",
        icon: <PackageOpen className="h-3.5 w-3.5 text-emerald-400" />,
        onClick: () => void handleExtractZip(file),
      });
    }
    items.push(
      {
        label: 'Tags colorés',
        icon: <Tag className="h-3.5 w-3.5 text-violet-400" />,
        onClick: () => setTagsTarget(file),
      },
      {
        label: 'Historique des versions',
        icon: <History className="h-3.5 w-3.5 text-sky-400" />,
        onClick: () => setVersionsTarget(file),
      },
      {
        label: file.starred ? 'Retirer des favoris' : 'Ajouter aux favoris',
        icon: (
          <Star className={`h-3.5 w-3.5 ${file.starred ? 'fill-amber-400 text-amber-400' : ''}`} />
        ),
        onClick: () => void toggleStar('file', file.id, Boolean(file.starred), file.name),
      },
      {
        label: 'Télécharger',
        icon: <Download className="h-3.5 w-3.5" />,
        href: api.downloadUrl(file.id),
        download: file.name,
      },
      {
        label: 'Partager',
        icon: <Share2 className="h-3.5 w-3.5" />,
        onClick: () => setShareTarget({ kind: 'file', id: file.id, name: file.name }),
      },
      {
        label: 'Renommer',
        icon: <Pencil className="h-3.5 w-3.5" />,
        onClick: () => {
          setRenameTarget({ kind: 'file', id: file.id, name: file.name });
          setRenameValue(file.name);
        },
      },
      {
        label: 'Déplacer',
        icon: <FolderInput className="h-3.5 w-3.5" />,
        onClick: () =>
          setMoveTarget({
            kind: 'file',
            id: file.id,
            name: file.name,
            currentParentId: file.folderId,
          }),
      },
      {
        label: 'Mettre à la corbeille',
        icon: <Trash2 className="h-3.5 w-3.5" />,
        danger: true,
        dividerBefore: true,
        onClick: () => void handleTrash('file', file.id, file.name),
      },
    );
    setCtxMenu({ x: e.clientX, y: e.clientY, items });
  }

  // Glisser-déposer externe (fichiers + dossiers entiers)
  function onWindowDragEnter(e: DragEvent) {
    if (previewFile || editorState.open) return;
    if (tab === 's3' || tab === 'sftp' || tab === 'webdav') return;
    if (e.dataTransfer.types.includes(INTERNAL_DRAG_MIME)) return;
    if (!e.dataTransfer.types.includes('Files')) return;
    e.preventDefault();
    dragCounter.current += 1;
    setDraggingExternal(true);
  }

  function onWindowDragLeave(e: DragEvent) {
    if (previewFile || editorState.open) return;
    if (tab === 's3' || tab === 'sftp' || tab === 'webdav') return;
    if (e.dataTransfer.types.includes(INTERNAL_DRAG_MIME)) return;
    e.preventDefault();
    dragCounter.current -= 1;
    if (dragCounter.current <= 0) {
      dragCounter.current = 0;
      setDraggingExternal(false);
    }
  }

  function onWindowDrop(e: DragEvent) {
    if (previewFile || editorState.open) return;
    if (tab === 's3' || tab === 'sftp' || tab === 'webdav') return;
    if (e.dataTransfer.types.includes(INTERNAL_DRAG_MIME)) return;
    e.preventDefault();
    dragCounter.current = 0;
    setDraggingExternal(false);
    void collectDroppedEntries(e.dataTransfer).then((entries) => {
      if (entries.length > 0) {
        void handleUploadEntries(entries);
      }
    });
  }

  // Glisser-déposer interne (déplacement dans un dossier)
  function startInternalDrag(e: DragEvent, item: InternalDragItem) {
    if (previewFile || editorState.open) {
      e.preventDefault();
      return;
    }
    e.dataTransfer.setData(INTERNAL_DRAG_MIME, JSON.stringify(item));
    e.dataTransfer.effectAllowed = 'move';
  }

  function onFolderDragOver(e: DragEvent, targetKey: string) {
    if (previewFile || editorState.open) return;
    if (!e.dataTransfer.types.includes(INTERNAL_DRAG_MIME)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    if (dropTargetId !== targetKey) setDropTargetId(targetKey);
  }

  function onFolderDrop(e: DragEvent, targetFolderId: string | null) {
    if (previewFile || editorState.open) return;
    if (!e.dataTransfer.types.includes(INTERNAL_DRAG_MIME)) return;
    e.preventDefault();
    e.stopPropagation();
    setDropTargetId(null);
    try {
      const item = JSON.parse(e.dataTransfer.getData(INTERNAL_DRAG_MIME)) as InternalDragItem;
      if (item.parentId !== undefined && (item.parentId ?? null) === (targetFolderId ?? null)) {
        return;
      }
      void moveItem(item.kind, item.id, item.name, targetFolderId);
    } catch {
      // ignore malformed drag payload
    }
  }

  function toggleFolderSelect(id: string) {
    setSelectedFolders((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function toggleFileSelect(id: string) {
    setSelectedFiles((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  const isSearching = tab === 'files' && (search.trim().length > 0 || hasActiveFilter);
  const activeFolders = isSearching ? searchResults?.folders ?? [] : folders;
  const activeFiles = isSearching ? searchResults?.files ?? [] : files;

  const sortedFolders = useMemo(() => {
    return [...activeFolders].sort((a, b) =>
      sortKey === 'date'
        ? b.createdAt - a.createdAt
        : a.name.localeCompare(b.name, 'fr', { sensitivity: 'base' }),
    );
  }, [activeFolders, sortKey]);

  const sortedFiles = useMemo(() => {
    return [...activeFiles].sort((a, b) => {
      if (sortKey === 'size') return b.size - a.size;
      if (sortKey === 'date') return b.createdAt - a.createdAt;
      return a.name.localeCompare(b.name, 'fr', { sensitivity: 'base' });
    });
  }, [activeFiles, sortKey]);

  const totalVisible = sortedFolders.length + sortedFiles.length;
  const selectedCount = selectedFiles.size + selectedFolders.size;
  const allSelected = totalVisible > 0 && selectedCount === totalVisible;

  function toggleSelectAll() {
    if (allSelected) {
      clearSelection();
    } else {
      setSelectedFolders(new Set(sortedFolders.map((f) => f.id)));
      setSelectedFiles(new Set(sortedFiles.map((f) => f.id)));
    }
  }

  useEffect(() => {
    setVisibleFileLimit(FILE_PAGE_STEP);
    setInspectedItem(null);
  }, [folderId, search, sortKey, tab]);

  const visibleFiles = useMemo(
    () => sortedFiles.slice(0, visibleFileLimit),
    [sortedFiles, visibleFileLimit],
  );
  const hasMoreFiles = sortedFiles.length > visibleFiles.length;
  const isSplit = prefs.filesLayout === 'split';
  const dragAllowed = !isSearching && !previewFile && !editorState.open;

  // Navigation clavier ↑ / ↓ / Entrée en mode Volet détails
  useEffect(() => {
    if (!isSplit || tab !== 'files' || previewFile || editorState.open) return;
    const allItems: Array<{ kind: 'folder'; folder: Folder } | { kind: 'file'; file: FileRecord }> = [
      ...sortedFolders.map((folder) => ({ kind: 'folder' as const, folder })),
      ...visibleFiles.map((file) => ({ kind: 'file' as const, file })),
    ];
    if (allItems.length === 0) return;

    function onKey(e: KeyboardEvent) {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable)
      ) {
        return;
      }
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Enter') return;
      const curIdx = inspectedItem
        ? allItems.findIndex((it) =>
            it.kind === 'folder' && inspectedItem.kind === 'folder'
              ? it.folder.id === inspectedItem.folder.id
              : it.kind === 'file' && inspectedItem.kind === 'file'
                ? it.file.id === inspectedItem.file.id
                : false,
          )
        : -1;
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        const next = curIdx < allItems.length - 1 ? curIdx + 1 : 0;
        setInspectedItem(allItems[next]);
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        const prev = curIdx > 0 ? curIdx - 1 : allItems.length - 1;
        setInspectedItem(allItems[prev]);
      } else if (e.key === 'Enter' && inspectedItem) {
        e.preventDefault();
        if (inspectedItem.kind === 'folder') {
          setSearch('');
          setFolderId(inspectedItem.folder.id);
        } else if (getPreviewKind(inspectedItem.file) !== null) {
          setPreviewFile(inspectedItem.file);
        }
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [isSplit, tab, previewFile, editorState.open, sortedFolders, visibleFiles, inspectedItem]);

  return (
    <div
      className="relative flex min-h-screen w-full flex-col overflow-x-clip lg:flex-row"
      onDragEnter={onWindowDragEnter}
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes('Files')) e.preventDefault();
      }}
      onDragLeave={onWindowDragLeave}
      onDrop={onWindowDrop}
    >
      {/* Inputs cachés pour import fichiers & dossiers */}
      <input
        ref={folderInputRef}
        type="file"
        multiple
        {...({ webkitdirectory: '', directory: '' } as Record<string, string>)}
        className="hidden"
        onChange={(e) => {
          if (e.target.files) {
            void handleUploadEntries(collectInputFolderEntries(e.target.files));
            e.target.value = '';
          }
        }}
      />
      <input
        ref={fileInputRef}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files) {
            const entries: UploadEntry[] = Array.from(e.target.files).map((file) => ({
              file,
              relDirs: [],
            }));
            void handleUploadEntries(entries);
            e.target.value = '';
          }
        }}
      />

      {/* Overlay glisser-déposer externe */}
      {draggingExternal && (
        <div className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-black/80 backdrop-blur-sm">
          <div className="cloud-panel flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed border-sky-400 px-12 py-10 text-center">
            <Upload className="h-10 w-10 text-sky-400" />
            <p className="text-base font-medium text-white">
              Déposez vos fichiers ou dossiers complets ici
            </p>
            <p className="text-xs text-slate-400">
              L&apos;arborescence des sous-dossiers sera recréée automatiquement
            </p>
          </div>
        </div>
      )}

      <DriveSidebar
        user={user}
        branding={branding}
        appVersion={appVersion}
        tab={tab}
        starredCount={starredCount}
        trashCount={trashCount}
        usedBytes={usedBytes}
        quotaBytes={quotaBytes}
        diskTotalBytes={diskTotalBytes}
        diskFreeBytes={diskFreeBytes}
        s3Mounts={s3Mounts}
        activeMountId={activeMountId}
        sftpMounts={sftpMounts}
        activeSftpId={activeSftpId}
        webdavMounts={webdavMounts}
        activeWebdavId={activeWebdavId}
        onSelectTab={(nextTab) => {
          if (nextTab === 'files' && prefs.filesClickBehavior === 'root') {
            setFolderId(null);
            setSearch('');
          }
          setTab(nextTab);
        }}
        onSelectS3={(id) => {
          setActiveMountId(id);
          setRemotePath('');
          setTab('s3');
        }}
        onSelectSftp={(id) => {
          setActiveSftpId(id);
          setRemotePath('');
          setTab('sftp');
        }}
        onSelectWebdav={(id) => {
          setActiveWebdavId(id);
          setRemotePath('');
          setTab('webdav');
        }}
        onGoHome={() => {
          setTab('files');
          setSearch('');
          setFolderId(null);
        }}
        isLightTheme={resolveEffectiveTheme(prefs.theme) === 'light'}
        onToggleTheme={() => {
          const nextTheme: UserPreferences['theme'] =
            resolveEffectiveTheme(prefs.theme) === 'light' ? 'dark' : 'light';
          onPrefsChange({ ...prefs, theme: nextTheme });
          void api
            .updatePreferences({ theme: nextTheme })
            .then(onPrefsChange)
            .catch(() => {});
        }}
        onLogout={onLogout}
      />

      {/* ---------- ZONE PRINCIPALE ---------- */}
      <main
        className={`mx-auto flex w-full min-w-0 flex-1 flex-col gap-5 px-3 py-4 sm:px-6 sm:py-5 lg:px-8 lg:py-6 ${
          tab === 'files' && (prefs.filesLayout === 'full' || prefs.filesLayout === 'split')
            ? 'max-w-none'
            : 'max-w-6xl'
        }`}
      >
        {tab === 'dashboard' ? (
          <Suspense fallback={<ViewFallback />}>
            <DashboardView
            key={dashboardKey}
            user={user}
            prefs={prefs}
            branding={branding}
            onNavigateTab={(next) => setTab(next)}
            onOpenSettingsSection={(section) => {
              try {
                window.sessionStorage.setItem('cloud.settingsTab', section);
              } catch {
                // ignore storage errors
              }
              setTab('settings');
            }}
            onOpenFolder={(targetFolderId) => {
              setSearch('');
              setFolderId(targetFolderId);
              setTab('files');
            }}
            onPreviewFile={(file) => setPreviewFile(file)}
            onEditFile={(file) => setEditorState({ open: true, file })}
            onStatsSync={({
              usedBytes: uBytes,
              quotaBytes: qBytes,
              diskTotalBytes: dTotal,
              diskFreeBytes: dFree,
              trashCount: tCount,
              starredCount: sCount,
            }) => {
              setUsedBytes(uBytes);
              setQuotaBytes(qBytes);
              if (typeof dTotal === 'number') setDiskTotalBytes(dTotal);
              if (typeof dFree === 'number') setDiskFreeBytes(dFree);
              setTrashCount(tCount);
              setStarredCount(sCount);
            }}
            onApiError={handleApiError}
          />
          </Suspense>
        ) : tab === 'files' ? (
          <>
            {/* Barre d'outils unifiée & élégante (actions + recherche + tri + vue liste/grille) + Fil d'Ariane */}
            <div className="space-y-2.5">
              <div className="cloud-panel flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border p-2.5">
                {/* Groupe actions principales */}
                <div className="flex flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => fileInputRef.current?.click()}
                    className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950 shadow-xs transition hover:bg-sky-400"
                  >
                    <Upload className="h-3.5 w-3.5" />
                    <span>Importer</span>
                  </button>
                  <button
                    type="button"
                    title="Nouveau dossier"
                    onClick={() => {
                      setNewFolderName('');
                      setNewFolderColor('');
                      setShowNewFolder(true);
                    }}
                    className="flex items-center gap-1.5 rounded-xl border border-slate-700/70 bg-slate-950/45 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:border-sky-500/40 hover:bg-slate-800/70"
                  >
                    <FolderPlus className="h-3.5 w-3.5 text-sky-400" />
                    <span className="hidden sm:inline">Nouveau dossier</span>
                  </button>
                  <button
                    type="button"
                    title="Nouvelle note / fichier texte ou Markdown"
                    onClick={() => setEditorState({ open: true, file: null })}
                    className="flex items-center gap-1.5 rounded-xl border border-slate-700/70 bg-slate-950/45 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:border-amber-500/40 hover:bg-slate-800/70"
                  >
                    <FilePlus2 className="h-3.5 w-3.5 text-amber-400" />
                    <span className="hidden sm:inline">Nouvelle note</span>
                  </button>
                  <button
                    type="button"
                    title="Importer un dossier complet"
                    onClick={() => folderInputRef.current?.click()}
                    className="flex items-center gap-1.5 rounded-xl border border-slate-700/70 bg-slate-950/45 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:border-emerald-500/40 hover:bg-slate-800/70"
                  >
                    <FolderUp className="h-3.5 w-3.5 text-emerald-400" />
                    <span className="hidden md:inline">Importer dossier</span>
                  </button>
                  {folderId && !isSearching && (
                    <a
                      href={api.folderArchiveUrl(folderId)}
                      title="Télécharger ce dossier en ZIP"
                      className="flex items-center gap-1.5 rounded-xl border border-slate-700/70 bg-slate-950/45 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800/70"
                    >
                      <Archive className="h-3.5 w-3.5 text-amber-400" />
                      <span className="hidden sm:inline">ZIP</span>
                    </a>
                  )}
                </div>

                {/* Groupe recherche + tri + bascule Liste / Grille */}
                <div className="flex w-full min-w-0 flex-wrap items-center justify-between gap-2 sm:w-auto sm:flex-none sm:justify-end">
                  <div className="relative min-w-0 flex-1 basis-full sm:w-52 sm:flex-none sm:basis-auto">
                    <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
                    <input
                      ref={searchInputRef}
                      type="search"
                      value={search}
                      onChange={(e) => setSearch(e.target.value)}
                      placeholder="Rechercher…"
                      className="w-full rounded-xl border border-slate-700/70 bg-slate-950/50 py-1.5 pr-7 pl-8 text-xs text-slate-200 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                    />
                    {search ? (
                      <button
                        type="button"
                        onClick={() => setSearch('')}
                        title="Effacer"
                        className="absolute top-1/2 right-2 -translate-y-1/2 text-slate-500 hover:text-slate-200"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    ) : (
                      <kbd className="pointer-events-none absolute top-1/2 right-2 hidden -translate-y-1/2 rounded border border-slate-700/80 px-1 py-0.5 font-mono text-[9px] text-slate-500 sm:inline">
                        /
                      </kbd>
                    )}
                  </div>

                  {/* Bouton Filtres avancés (type, date, taille, tags) */}
                  <button
                    type="button"
                    onClick={() => setShowFilters((v) => !v)}
                    title="Filtrer par type, date, taille ou tag"
                    className={`flex items-center gap-1.5 rounded-xl border px-2.5 py-1.5 text-xs font-medium transition ${
                      showFilters || activeFilterCount > 0
                        ? 'border-sky-500/50 bg-sky-500/15 text-sky-300'
                        : 'border-slate-700/70 bg-slate-950/50 text-slate-300 hover:bg-slate-800/70'
                    }`}
                  >
                    <SlidersHorizontal className="h-3.5 w-3.5" />
                    <span className="hidden sm:inline">Filtres</span>
                    {activeFilterCount > 0 && (
                      <span className="rounded-full bg-sky-500 px-1.5 py-0.2 font-mono text-[10px] font-bold text-slate-950">
                        {activeFilterCount}
                      </span>
                    )}
                  </button>

                  {/* Tri compact */}
                  <div className="flex items-center rounded-xl border border-slate-700/70 bg-slate-950/50 p-0.5 text-[11px]">
                    {(['name', 'date', 'size'] as SortKey[]).map((key) => (
                      <button
                        key={key}
                        type="button"
                        onClick={() => changeSortKey(key)}
                        className={`rounded-lg px-2 py-1 transition ${
                          sortKey === key
                            ? 'bg-slate-800 font-medium text-white shadow-xs'
                            : 'text-slate-400 hover:text-slate-200'
                        }`}
                      >
                        {key === 'name' ? 'Nom' : key === 'date' ? 'Date' : 'Taille'}
                      </button>
                    ))}
                  </div>

                  {/* Bascule Liste / Grille réunie dans la barre */}
                  <div className="flex items-center rounded-xl border border-slate-700/70 bg-slate-950/50 p-0.5">
                    <button
                      type="button"
                      title="Vue liste"
                      onClick={() => changeViewMode('list')}
                      className={`flex items-center gap-1 rounded-lg px-2 py-1 text-[11px] font-medium transition ${
                        viewMode === 'list'
                          ? 'bg-sky-500/20 text-sky-300 shadow-xs'
                          : 'text-slate-400 hover:text-slate-200'
                      }`}
                    >
                      <List className="h-3.5 w-3.5" />
                      <span className="hidden xl:inline">Liste</span>
                    </button>
                    <button
                      type="button"
                      title="Vue grille / galerie"
                      onClick={() => changeViewMode('grid')}
                      className={`flex items-center gap-1 rounded-lg px-2 py-1 text-[11px] font-medium transition ${
                        viewMode === 'grid'
                          ? 'bg-sky-500/20 text-sky-300 shadow-xs'
                          : 'text-slate-400 hover:text-slate-200'
                      }`}
                    >
                      <LayoutGrid className="h-3.5 w-3.5" />
                      <span className="hidden xl:inline">Grille</span>
                    </button>
                  </div>

                  {/* Sélecteur d'icônes Mise en page (Centré / Pleine largeur / Volet détails) */}
                  <div
                    className="hidden items-center rounded-xl border border-slate-700/70 bg-slate-950/50 p-0.5 lg:flex"
                    role="group"
                    aria-label="Mise en page de Mes fichiers"
                  >
                    <button
                      type="button"
                      title="Mise en page : Centré"
                      aria-pressed={(prefs.filesLayout || 'centered') === 'centered'}
                      onClick={() => changeFilesLayout('centered')}
                      className={`rounded-lg p-1.5 transition ${
                        (prefs.filesLayout || 'centered') === 'centered'
                          ? 'bg-sky-500/20 text-sky-300 shadow-xs'
                          : 'text-slate-400 hover:text-slate-200'
                      }`}
                    >
                      <svg className="h-3.5 w-3.5" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                        <rect x="1.5" y="2.5" width="13" height="11" rx="2" strokeOpacity="0.45" />
                        <rect x="4.5" y="4.5" width="7" height="7" rx="1" fill="currentColor" fillOpacity="0.28" />
                      </svg>
                    </button>
                    <button
                      type="button"
                      title="Mise en page : Pleine largeur"
                      aria-pressed={prefs.filesLayout === 'full'}
                      onClick={() => changeFilesLayout('full')}
                      className={`rounded-lg p-1.5 transition ${
                        prefs.filesLayout === 'full'
                          ? 'bg-sky-500/20 text-sky-300 shadow-xs'
                          : 'text-slate-400 hover:text-slate-200'
                      }`}
                    >
                      <svg className="h-3.5 w-3.5" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                        <rect x="1.5" y="2.5" width="13" height="11" rx="2" fill="currentColor" fillOpacity="0.22" />
                        <path d="M4.5 8h7M9.5 6l2 2-2 2M6.5 6l-2 2 2 2" />
                      </svg>
                    </button>
                    <button
                      type="button"
                      title="Mise en page : Volet détails"
                      aria-pressed={prefs.filesLayout === 'split'}
                      onClick={() => changeFilesLayout('split')}
                      className={`rounded-lg p-1.5 transition ${
                        prefs.filesLayout === 'split'
                          ? 'bg-sky-500/20 text-sky-300 shadow-xs'
                          : 'text-slate-400 hover:text-slate-200'
                      }`}
                    >
                      <svg className="h-3.5 w-3.5" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                        <rect x="1.5" y="2.5" width="13" height="11" rx="2" />
                        <line x1="10" y1="2.5" x2="10" y2="13.5" />
                        <rect x="10" y="2.5" width="4.5" height="11" rx="1" fill="currentColor" fillOpacity="0.28" stroke="none" />
                      </svg>
                    </button>
                  </div>
                </div>
              </div>

              {/* Barre de filtres avancés (type, date, taille, tags colorés) */}
              {(showFilters || activeFilterCount > 0) && (
                <div className="cloud-panel flex flex-wrap items-center gap-2 rounded-2xl border p-2.5 text-xs">
                  <div className="flex flex-wrap items-center gap-1">
                    {(
                      [
                        ['', 'Tous'],
                        ['image', 'Images'],
                        ['video', 'Vidéos'],
                        ['audio', 'Audio'],
                        ['pdf', 'PDF'],
                        ['doc', 'Documents'],
                        ['archive', 'Archives'],
                      ] as const
                    ).map(([val, label]) => (
                      <button
                        key={val || 'all'}
                        type="button"
                        onClick={() => setFilters((f) => ({ ...f, type: val }))}
                        className={`rounded-lg px-2.5 py-1 text-[11px] font-medium transition ${
                          (filters.type || '') === val
                            ? 'bg-sky-500 text-slate-950'
                            : 'bg-slate-950/50 text-slate-400 hover:bg-slate-800 hover:text-slate-200'
                        }`}
                      >
                        {label}
                      </button>
                    ))}
                  </div>

                  <select
                    value={filters.days || ''}
                    onChange={(e) =>
                      setFilters((f) => ({
                        ...f,
                        days: e.target.value as SearchFilters['days'],
                      }))
                    }
                    className="rounded-lg border border-slate-700/80 bg-slate-950/70 px-2.5 py-1 text-[11px] text-slate-200 focus:border-sky-500 focus:outline-none"
                  >
                    <option value="">Toutes dates</option>
                    <option value="7">7 derniers jours</option>
                    <option value="30">30 derniers jours</option>
                    <option value="90">90 derniers jours</option>
                  </select>

                  <select
                    value={filters.size || ''}
                    onChange={(e) =>
                      setFilters((f) => ({
                        ...f,
                        size: e.target.value as SearchFilters['size'],
                      }))
                    }
                    className="rounded-lg border border-slate-700/80 bg-slate-950/70 px-2.5 py-1 text-[11px] text-slate-200 focus:border-sky-500 focus:outline-none"
                  >
                    <option value="">Toutes tailles</option>
                    <option value="small">&lt; 1 Mo</option>
                    <option value="medium">1 – 50 Mo</option>
                    <option value="large">&gt; 50 Mo</option>
                  </select>

                  <button
                    type="button"
                    onClick={() => setFilters((f) => ({ ...f, content: !f.content }))}
                    title="Rechercher aussi à l'intérieur des fichiers texte, Markdown, JSON et code"
                    className={`rounded-lg px-2.5 py-1 text-[11px] font-medium transition ${
                      filters.content
                        ? 'bg-cyan-500/20 text-cyan-300 ring-1 ring-inset ring-cyan-500/40'
                        : 'bg-slate-950/50 text-slate-400 hover:bg-slate-800 hover:text-slate-200'
                    }`}
                  >
                    Dans le contenu
                  </button>

                  {allTags.length > 0 && (
                    <div className="flex flex-wrap items-center gap-1 border-l border-slate-800 pl-2">
                      {allTags.map((t) => {
                        const st = tagColorStyle(t.color);
                        const active = filters.tag === t.id;
                        return (
                          <button
                            key={t.id}
                            type="button"
                            onClick={() =>
                              setFilters((f) => ({ ...f, tag: active ? '' : t.id }))
                            }
                            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ring-1 ring-inset transition ${
                              active
                                ? `${st.bg} ${st.text} ${st.ring}`
                                : 'bg-slate-950/50 text-slate-400 ring-slate-800 hover:text-slate-200'
                            }`}
                          >
                            <span className={`h-1.5 w-1.5 rounded-full ${st.dot}`} />
                            <span>{t.name}</span>
                          </button>
                        );
                      })}
                    </div>
                  )}

                  {activeFilterCount > 0 && (
                    <button
                      type="button"
                      onClick={() => setFilters({ type: '', tag: '', days: '', size: '' })}
                      className="ml-auto rounded-lg px-2 py-1 text-[11px] text-rose-300 hover:bg-rose-500/15"
                    >
                      Réinitialiser
                    </button>
                  )}
                </div>
              )}

              {/* Ligne 2 : Fil d'Ariane dédié, propre et cliquable */}
              <nav
                aria-label="Fil d'Ariane"
                className="cloud-panel flex items-center gap-1 overflow-x-auto rounded-xl border px-2.5 py-1.5 text-xs"
              >
                <button
                  type="button"
                  onClick={() => {
                    setSearch('');
                    setFolderId(null);
                  }}
                  onDragOver={(e) => onFolderDragOver(e, '__root__')}
                  onDragLeave={() => setDropTargetId(null)}
                  onDrop={(e) => onFolderDrop(e, null)}
                  className={`flex shrink-0 items-center gap-1.5 rounded-lg px-2 py-1 transition ${
                    dropTargetId === '__root__'
                      ? 'bg-sky-500/20 text-sky-300 ring-2 ring-sky-400'
                      : folderId === null && !isSearching
                        ? 'bg-slate-800/80 font-semibold text-white'
                        : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-200'
                  }`}
                >
                  <Home className="h-3.5 w-3.5" />
                  <span>Racine</span>
                </button>
                {!isSearching &&
                  breadcrumbs.map((crumb, idx) => {
                    const isLast = idx === breadcrumbs.length - 1;
                    return (
                      <div key={crumb.id} className="flex shrink-0 items-center gap-1">
                        <ChevronRight className="h-3.5 w-3.5 text-slate-600" />
                        <button
                          type="button"
                          onClick={() => setFolderId(crumb.id)}
                          onDragOver={(e) => onFolderDragOver(e, crumb.id)}
                          onDragLeave={() => setDropTargetId(null)}
                          onDrop={(e) => onFolderDrop(e, crumb.id)}
                          title={crumb.name}
                          className={`max-w-[200px] truncate rounded-lg px-2 py-1 transition ${
                            dropTargetId === crumb.id
                              ? 'bg-sky-500/20 text-sky-300 ring-2 ring-sky-400'
                              : isLast
                                ? 'bg-slate-800/80 font-semibold text-white'
                                : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-200'
                          }`}
                        >
                          {crumb.name}
                        </button>
                      </div>
                    );
                  })}
                {isSearching && (
                  <div className="flex shrink-0 items-center gap-1">
                    <ChevronRight className="h-3.5 w-3.5 text-slate-600" />
                    <span className="rounded-lg bg-sky-500/15 px-2 py-1 font-medium text-sky-300">
                      Recherche : « {search.trim()} »
                    </span>
                  </div>
                )}
              </nav>
            </div>

            {/* Transferts en cours */}
            {uploads.length > 0 && (
              <div className="cloud-panel max-h-48 space-y-2 overflow-auto rounded-2xl border p-3.5">
                {uploads.map((u) => (
                  <div key={u.id} className="space-y-1.5">
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <span className="truncate font-medium text-slate-200">{u.name}</span>
                      {u.error ? (
                        <button
                          type="button"
                          onClick={() => setUploads((prev) => prev.filter((x) => x.id !== u.id))}
                          className="flex items-center gap-1 text-rose-400 hover:text-rose-300"
                        >
                          <span>{u.error}</span>
                          <X className="h-3.5 w-3.5" />
                        </button>
                      ) : (
                        <span className="flex shrink-0 items-center gap-2 font-mono text-sky-400">
                          {u.speedBps && u.speedBps > 0 ? (
                            <span className="text-[11px] text-slate-400">
                              {formatSpeed(u.speedBps)}
                            </span>
                          ) : null}
                          <span>{u.progress}%</span>
                        </span>
                      )}
                    </div>
                    {!u.error && (
                      <div className="cloud-progress h-1.5">
                        <i
                          className="cloud-progress-fill"
                          style={{ width: `${u.progress}%` }}
                        />
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}

            {/* Contenu : Skeletons, Vide, Liste ou Grille (+ volet détails en mode Split) */}
            <div
              className={
                prefs.filesLayout === 'split'
                  ? 'flex flex-col items-start gap-5 xl:flex-row'
                  : 'space-y-4'
              }
            >
              <div className="min-w-0 flex-1 w-full space-y-4">
            {loading || searchLoading ? (
              viewMode === 'list' ? (
                <div className="cloud-panel divide-y divide-slate-800/60 overflow-hidden rounded-2xl border">
                  {Array.from({ length: 5 }).map((_, i) => (
                    <div key={i} className="flex items-center gap-3.5 px-4 py-3.5">
                      <div className="h-9 w-9 animate-pulse rounded-xl bg-slate-800/70" />
                      <div className="flex-1 space-y-2">
                        <div className="h-3 w-44 animate-pulse rounded bg-slate-800/70" />
                        <div className="h-2.5 w-28 animate-pulse rounded bg-slate-800/50" />
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
                  {Array.from({ length: 8 }).map((_, i) => (
                    <div key={i} className="cloud-panel overflow-hidden rounded-2xl border">
                      <div className="aspect-4/3 w-full animate-pulse bg-slate-800/50" />
                      <div className="space-y-1.5 p-3">
                        <div className="h-3 w-3/4 animate-pulse rounded bg-slate-800/70" />
                        <div className="h-2.5 w-1/3 animate-pulse rounded bg-slate-800/50" />
                      </div>
                    </div>
                  ))}
                </div>
              )
            ) : sortedFolders.length === 0 && sortedFiles.length === 0 ? (
              <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
                <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-sky-500/12 text-sky-400">
                  {isSearching ? <Search className="h-6 w-6" /> : <Upload className="h-6 w-6" />}
                </div>
                <div className="text-sm font-semibold text-white">
                  {isSearching ? 'Aucun résultat trouvé' : 'Ce dossier est vide'}
                </div>
                {!isSearching && (
                  <p className="max-w-sm text-xs text-slate-400">
                    Glissez-déposez des fichiers ou des dossiers entiers ici, ou utilisez le bouton
                    « Importer ».
                  </p>
                )}
              </div>
            ) : viewMode === 'list' ? (
              /* ---------- VUE LISTE ÉPURÉE (pastilles + actions au survol + clic droit) ---------- */
              <div className="cloud-panel overflow-hidden rounded-2xl border">
                <div className="divide-y divide-slate-800/60">
                  {sortedFolders.map((folder) => {
                    const checked = selectedFolders.has(folder.id);
                    const inspected =
                      isSplit && inspectedItem?.kind === 'folder' && inspectedItem.folder.id === folder.id;
                    const folderStyle = getFolderIconStyle(folder.color, prefs.folderColor);
                    const parentPath =
                      isSearching && folder.parentId
                        ? searchResults?.folderPaths[folder.parentId]
                        : null;
                    return (
                      <div
                        key={folder.id}
                        draggable={dragAllowed}
                        onContextMenu={(e) => openFolderMenu(e, folder)}
                        onDragStart={(e) =>
                          startInternalDrag(e, {
                            kind: 'folder',
                            id: folder.id,
                            name: folder.name,
                            parentId: folder.parentId,
                          })
                        }
                        onDragOver={(e) => onFolderDragOver(e, folder.id)}
                        onDragLeave={() => setDropTargetId(null)}
                        onDrop={(e) => onFolderDrop(e, folder.id)}
                        className={`cloud-row group flex items-center justify-between gap-3 px-4 py-3 transition ${
                          dropTargetId === folder.id
                            ? 'bg-sky-500/15 ring-1 ring-inset ring-sky-400'
                            : inspected
                              ? 'bg-sky-500/12 ring-1 ring-inset ring-sky-400/50'
                              : checked
                                ? 'bg-sky-500/10'
                                : 'hover:bg-slate-800/35'
                        }`}
                      >
                        <div className="flex min-w-0 flex-1 items-center gap-3">
                          <button
                            type="button"
                            onClick={() => toggleFolderSelect(folder.id)}
                            aria-label={`Sélectionner ${folder.name}`}
                            className={`shrink-0 transition ${
                              checked
                                ? 'text-sky-400 opacity-100'
                                : 'text-slate-500 opacity-40 hover:text-slate-200 group-hover:opacity-100'
                            }`}
                          >
                            {checked ? (
                              <CheckSquare className="h-4 w-4" />
                            ) : (
                              <Square className="h-4 w-4" />
                            )}
                          </button>

                          <button
                            type="button"
                            onClick={() => {
                              if (isSplit) {
                                setInspectedItem({ kind: 'folder', folder });
                              } else {
                                setSearch('');
                                setFolderId(folder.id);
                              }
                            }}
                            onDoubleClick={() => {
                              setSearch('');
                              setFolderId(folder.id);
                            }}
                            className="flex min-w-0 flex-1 items-center gap-3 text-left"
                          >
                            <div
                              className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl transition group-hover:scale-105"
                              style={{ backgroundColor: folderStyle.fill }}
                            >
                              <FolderIcon className="h-4.5 w-4.5" style={folderStyle} />
                            </div>
                            <div className="min-w-0">
                              <div className="truncate text-sm font-medium text-slate-100 group-hover:text-white">
                                {folder.name}
                              </div>
                              <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-slate-500">
                                <span>Dossier</span>
                                {parentPath && (
                                  <>
                                    <span>·</span>
                                    <span className="truncate text-sky-400/80">{parentPath}</span>
                                  </>
                                )}
                                <span>·</span>
                                <span>{formatDate(folder.createdAt)}</span>
                              </div>
                            </div>
                          </button>
                        </div>

                        <div className="flex items-center gap-0.5">
                          <button
                            type="button"
                            title={folder.starred ? 'Retirer des favoris' : 'Ajouter aux favoris'}
                            onClick={() =>
                              void toggleStar('folder', folder.id, Boolean(folder.starred), folder.name)
                            }
                            className={`rounded-lg p-2 transition ${
                              folder.starred
                                ? 'bg-amber-500/12 text-amber-400 opacity-100 ring-1 ring-inset ring-amber-400/20 hover:bg-amber-500/20'
                                : 'text-slate-500 opacity-0 group-hover:opacity-100 hover:bg-amber-500/12 hover:text-amber-300'
                            }`}
                          >
                            <Star
                              strokeWidth={1.8}
                              className={`h-4 w-4 ${folder.starred ? 'fill-amber-400/30' : ''}`}
                            />
                          </button>
                          <div className="hidden items-center gap-0.5 opacity-0 transition group-hover:opacity-100 focus-within:opacity-100 sm:flex">
                            <button
                              type="button"
                              title="Partager"
                              onClick={() =>
                                setShareTarget({ kind: 'folder', id: folder.id, name: folder.name })
                              }
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-sky-500/12 hover:text-sky-400"
                            >
                              <Share2 className="h-4 w-4" />
                            </button>
                            <a
                              href={api.folderArchiveUrl(folder.id)}
                              title="Télécharger en ZIP"
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-amber-500/12 hover:text-amber-400"
                            >
                              <Archive className="h-4 w-4" />
                            </a>
                            <button
                              type="button"
                              title="Renommer / couleur"
                              onClick={() => {
                                setRenameTarget({
                                  kind: 'folder',
                                  id: folder.id,
                                  name: folder.name,
                                  color: folder.color ?? null,
                                });
                                setRenameValue(folder.name);
                                setRenameColor(folder.color ?? '');
                              }}
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-slate-700/60 hover:text-slate-100"
                            >
                              <Pencil className="h-4 w-4" />
                            </button>
                            <button
                              type="button"
                              title="Mettre à la corbeille"
                              onClick={() => handleTrash('folder', folder.id, folder.name)}
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-rose-500/12 hover:text-rose-400"
                            >
                              <Trash2 className="h-4 w-4" />
                            </button>
                          </div>
                          <button
                            type="button"
                            title="Plus d'actions"
                            onClick={(e) => openFolderMenu(e, folder)}
                            className="rounded-lg p-2 text-slate-500 transition hover:bg-slate-800/80 hover:text-slate-200"
                          >
                            <MoreHorizontal className="h-4 w-4" />
                          </button>
                        </div>
                      </div>
                    );
                  })}

                  {visibleFiles.map((file) => {
                    const checked = selectedFiles.has(file.id);
                    const inspected =
                      isSplit && inspectedItem?.kind === 'file' && inspectedItem.file.id === file.id;
                    const canPreview = getPreviewKind(file) !== null;
                    const canEdit = isEditableText(file);
                    const locPath =
                      isSearching && file.folderId
                        ? searchResults?.folderPaths[file.folderId]
                        : null;
                    return (
                      <div
                        key={file.id}
                        draggable={dragAllowed}
                        onContextMenu={(e) => openFileMenu(e, file)}
                        onDragStart={(e) =>
                          startInternalDrag(e, {
                            kind: 'file',
                            id: file.id,
                            name: file.name,
                            parentId: file.folderId,
                          })
                        }
                        onClick={() => {
                          if (isSplit) setInspectedItem({ kind: 'file', file });
                        }}
                        onDoubleClick={() => {
                          if (isSplit && canPreview) setPreviewFile(file);
                        }}
                        className={`cloud-row group flex items-center justify-between gap-3 px-4 py-3 transition ${
                          inspected
                            ? 'bg-sky-500/12 ring-1 ring-inset ring-sky-400/50'
                            : checked
                              ? 'bg-sky-500/10'
                              : 'hover:bg-slate-800/35'
                        }`}
                      >
                        <div className="flex min-w-0 flex-1 items-center gap-3">
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              toggleFileSelect(file.id);
                            }}
                            aria-label={`Sélectionner ${file.name}`}
                            className={`shrink-0 transition ${
                              checked
                                ? 'text-sky-400 opacity-100'
                                : 'text-slate-500 opacity-40 hover:text-slate-200 group-hover:opacity-100'
                            }`}
                          >
                            {checked ? (
                              <CheckSquare className="h-4 w-4" />
                            ) : (
                              <Square className="h-4 w-4" />
                            )}
                          </button>

                          {prefs.showPreviews !== false && hasThumbnail(file) ? (
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation();
                                if (isSplit) {
                                  setInspectedItem({ kind: 'file', file });
                                } else {
                                  setPreviewFile(file);
                                }
                              }}
                              onDoubleClick={(e) => {
                                e.stopPropagation();
                                setPreviewFile(file);
                              }}
                              className="h-9 w-9 shrink-0 overflow-hidden rounded-xl border border-slate-700/60 bg-slate-950 transition group-hover:scale-105"
                            >
                              <img
                                src={api.thumbUrl(file.id)}
                                alt=""
                                draggable={false}
                                loading="lazy"
                                className="h-full w-full object-cover"
                              />
                            </button>
                          ) : (
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation();
                                setInspectedItem({ kind: 'file', file });
                              }}
                              className="shrink-0"
                            >
                              <FileIconBadge mimeType={file.mimeType} />
                            </button>
                          )}

                          <div className="min-w-0">
                            {canPreview ? (
                              <button
                                type="button"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  if (isSplit) {
                                    setInspectedItem({ kind: 'file', file });
                                  } else {
                                    setPreviewFile(file);
                                  }
                                }}
                                onDoubleClick={(e) => {
                                  e.stopPropagation();
                                  setPreviewFile(file);
                                }}
                                className="block max-w-full truncate text-left text-sm font-medium text-slate-100 transition hover:text-sky-300"
                              >
                                {file.name}
                              </button>
                            ) : (
                              <div className="truncate text-sm font-medium text-slate-100">
                                {file.name}
                              </div>
                            )}
                            <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-slate-500">
                              <span>{formatBytes(file.size)}</span>
                              {locPath && (
                                <>
                                  <span>·</span>
                                  <button
                                    type="button"
                                    onClick={() => {
                                      setSearch('');
                                      setFolderId(file.folderId);
                                    }}
                                    className="truncate text-sky-400/80 hover:underline"
                                  >
                                    {locPath}
                                  </button>
                                </>
                              )}
                              <span>·</span>
                              <span>{formatDate(file.createdAt)}</span>
                              {(fileTagsMap[file.id] || []).map((tid) => {
                                const tag = allTags.find((t) => t.id === tid);
                                if (!tag) return null;
                                const st = tagColorStyle(tag.color);
                                return (
                                  <span
                                    key={tid}
                                    className={`inline-flex items-center gap-1 rounded-full px-1.5 py-0.2 text-[10px] font-medium ring-1 ring-inset ${st.bg} ${st.text} ${st.ring}`}
                                  >
                                    <span className={`h-1.5 w-1.5 rounded-full ${st.dot}`} />
                                    {tag.name}
                                  </span>
                                );
                              })}
                            </div>
                            {isSearching && searchResults?.snippets?.[file.id] && (
                              <div className="mt-1 truncate rounded bg-slate-950/70 px-2 py-0.5 font-mono text-[10px] text-cyan-300/90">
                                {searchResults.snippets[file.id]}
                              </div>
                            )}
                          </div>
                        </div>

                        <div className="flex items-center gap-0.5">
                          <button
                            type="button"
                            title={file.starred ? 'Retirer des favoris' : 'Ajouter aux favoris'}
                            onClick={() =>
                              void toggleStar('file', file.id, Boolean(file.starred), file.name)
                            }
                            className={`rounded-lg p-2 transition ${
                              file.starred
                                ? 'bg-amber-500/12 text-amber-400 opacity-100 ring-1 ring-inset ring-amber-400/20 hover:bg-amber-500/20'
                                : 'text-slate-500 opacity-0 group-hover:opacity-100 hover:bg-amber-500/12 hover:text-amber-300'
                            }`}
                          >
                            <Star
                              strokeWidth={1.8}
                              className={`h-4 w-4 ${file.starred ? 'fill-amber-400/30' : ''}`}
                            />
                          </button>
                          <div className="hidden items-center gap-0.5 opacity-0 transition group-hover:opacity-100 focus-within:opacity-100 sm:flex">
                            {canPreview && (
                              <button
                                type="button"
                                title="Aperçu"
                                onClick={() => setPreviewFile(file)}
                                className="rounded-lg p-2 text-slate-400 transition hover:bg-sky-500/12 hover:text-sky-400"
                              >
                                <Eye className="h-4 w-4" />
                              </button>
                            )}
                            {canEdit && (
                              <button
                                type="button"
                                title="Éditer le texte"
                                onClick={() => setEditorState({ open: true, file })}
                                className="rounded-lg p-2 text-slate-400 transition hover:bg-amber-500/15 hover:text-amber-300"
                              >
                                <FilePenLine className="h-4 w-4" />
                              </button>
                            )}
                            <a
                              href={api.downloadUrl(file.id)}
                              download={file.name}
                              title="Télécharger"
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-sky-500/12 hover:text-sky-400"
                            >
                              <Download className="h-4 w-4" />
                            </a>
                            <button
                              type="button"
                              title="Partager"
                              onClick={() =>
                                setShareTarget({ kind: 'file', id: file.id, name: file.name })
                              }
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-sky-500/12 hover:text-sky-400"
                            >
                              <Share2 className="h-4 w-4" />
                            </button>
                            <button
                              type="button"
                              title="Mettre à la corbeille"
                              onClick={() => handleTrash('file', file.id, file.name)}
                              className="rounded-lg p-2 text-slate-400 transition hover:bg-rose-500/12 hover:text-rose-400"
                            >
                              <Trash2 className="h-4 w-4" />
                            </button>
                          </div>
                          <button
                            type="button"
                            title="Plus d'actions"
                            onClick={(e) => openFileMenu(e, file)}
                            className="rounded-lg p-2 text-slate-500 transition hover:bg-slate-800/80 hover:text-slate-200"
                          >
                            <MoreHorizontal className="h-4 w-4" />
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>
            ) : (
              /* ---------- VUE GRILLE / GALERIE UNIFIÉE ---------- */
              <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5">
                {sortedFolders.map((folder) => {
                  const checked = selectedFolders.has(folder.id);
                  const inspected =
                    isSplit && inspectedItem?.kind === 'folder' && inspectedItem.folder.id === folder.id;
                  const folderStyle = getFolderIconStyle(folder.color, prefs.folderColor);
                  return (
                    <div
                      key={folder.id}
                      draggable={dragAllowed}
                      onContextMenu={(e) => openFolderMenu(e, folder)}
                      onDragStart={(e) =>
                        startInternalDrag(e, {
                          kind: 'folder',
                          id: folder.id,
                          name: folder.name,
                          parentId: folder.parentId,
                        })
                      }
                      onDragOver={(e) => onFolderDragOver(e, folder.id)}
                      onDragLeave={() => setDropTargetId(null)}
                      onDrop={(e) => onFolderDrop(e, folder.id)}
                      className={`cloud-panel group relative flex flex-col overflow-hidden rounded-2xl border transition hover:-translate-y-0.5 ${
                        dropTargetId === folder.id
                          ? 'border-sky-400 bg-sky-500/15 ring-2 ring-sky-400/50'
                          : inspected
                            ? 'border-sky-400 ring-2 ring-sky-400/50'
                            : checked
                              ? 'border-sky-500 ring-1 ring-sky-500/40'
                              : 'hover:border-slate-600/80'
                      }`}
                    >
                      <button
                        type="button"
                        onClick={() => toggleFolderSelect(folder.id)}
                        aria-label={`Sélectionner ${folder.name}`}
                        className={`absolute top-2 left-2 z-10 rounded-lg bg-slate-950/75 p-1 backdrop-blur-xs transition ${
                          checked
                            ? 'text-sky-400 opacity-100'
                            : 'text-slate-300 opacity-0 group-hover:opacity-100'
                        }`}
                      >
                        {checked ? (
                          <CheckSquare className="h-4 w-4" />
                        ) : (
                          <Square className="h-4 w-4" />
                        )}
                      </button>

                      <div className="absolute top-2 right-2 z-10 flex items-center gap-1">
                        <button
                          type="button"
                          title={folder.starred ? 'Retirer des favoris' : 'Ajouter aux favoris'}
                          onClick={(e) => {
                            e.stopPropagation();
                            void toggleStar('folder', folder.id, Boolean(folder.starred), folder.name);
                          }}
                          className={`rounded-lg bg-slate-950/75 p-1 backdrop-blur-xs transition ${
                            folder.starred
                              ? 'text-amber-400 opacity-100 ring-1 ring-amber-400/30'
                              : 'text-slate-300 opacity-0 group-hover:opacity-100 hover:text-amber-300'
                          }`}
                        >
                          <Star
                            strokeWidth={1.8}
                            className={`h-4 w-4 ${folder.starred ? 'fill-amber-400/30' : ''}`}
                          />
                        </button>
                        <button
                          type="button"
                          title="Actions"
                          onClick={(e) => openFolderMenu(e, folder)}
                          className="rounded-lg bg-slate-950/75 p-1 text-slate-300 opacity-0 backdrop-blur-xs transition group-hover:opacity-100 hover:text-white"
                        >
                          <MoreHorizontal className="h-4 w-4" />
                        </button>
                      </div>

                      <button
                        type="button"
                        onClick={() => {
                          if (isSplit) {
                            setInspectedItem({ kind: 'folder', folder });
                          } else {
                            setSearch('');
                            setFolderId(folder.id);
                          }
                        }}
                        onDoubleClick={() => {
                          setSearch('');
                          setFolderId(folder.id);
                        }}
                        className="relative flex aspect-4/3 w-full cursor-pointer items-center justify-center overflow-hidden bg-slate-950/45"
                      >
                        <div
                          className="flex h-16 w-16 items-center justify-center rounded-2xl transition duration-300 group-hover:scale-110"
                          style={{ backgroundColor: folderStyle.fill }}
                        >
                          <FolderIcon className="h-9 w-9" style={folderStyle} />
                        </div>
                      </button>

                      <button
                        type="button"
                        onClick={() => {
                          if (isSplit) {
                            setInspectedItem({ kind: 'folder', folder });
                          } else {
                            setSearch('');
                            setFolderId(folder.id);
                          }
                        }}
                        onDoubleClick={() => {
                          setSearch('');
                          setFolderId(folder.id);
                        }}
                        className="px-3 py-2.5 text-left"
                      >
                        <div
                          className="truncate text-xs font-medium text-slate-100"
                          title={folder.name}
                        >
                          {folder.name}
                        </div>
                        <div className="text-[10px] text-slate-500">
                          Dossier · {formatDate(folder.createdAt)}
                        </div>
                      </button>
                    </div>
                  );
                })}

                {visibleFiles.map((file) => {
                  const checked = selectedFiles.has(file.id);
                  const inspected =
                    isSplit && inspectedItem?.kind === 'file' && inspectedItem.file.id === file.id;
                  const canPreview = getPreviewKind(file) !== null;
                  const isThumb = hasThumbnail(file);
                  const ext = fileExtension(file.name);
                  return (
                    <div
                      key={file.id}
                      draggable={dragAllowed}
                      onContextMenu={(e) => openFileMenu(e, file)}
                      onDragStart={(e) =>
                        startInternalDrag(e, {
                          kind: 'file',
                          id: file.id,
                          name: file.name,
                          parentId: file.folderId,
                        })
                      }
                      className={`cloud-panel group relative flex flex-col overflow-hidden rounded-2xl border transition hover:-translate-y-0.5 ${
                        inspected
                          ? 'border-sky-400 ring-2 ring-sky-400/50'
                          : checked
                            ? 'border-sky-500 ring-1 ring-sky-500/40'
                            : 'hover:border-slate-600/80'
                      }`}
                    >
                      <button
                        type="button"
                        onClick={() => toggleFileSelect(file.id)}
                        aria-label={`Sélectionner ${file.name}`}
                        className={`absolute top-2 left-2 z-10 rounded-lg bg-slate-950/75 p-1 backdrop-blur-xs transition ${
                          checked
                            ? 'text-sky-400 opacity-100'
                            : 'text-slate-300 opacity-0 group-hover:opacity-100'
                        }`}
                      >
                        {checked ? (
                          <CheckSquare className="h-4 w-4" />
                        ) : (
                          <Square className="h-4 w-4" />
                        )}
                      </button>

                      <div className="absolute top-2 right-2 z-10 flex items-center gap-1">
                        <button
                          type="button"
                          title={file.starred ? 'Retirer des favoris' : 'Ajouter aux favoris'}
                          onClick={(e) => {
                            e.stopPropagation();
                            void toggleStar('file', file.id, Boolean(file.starred), file.name);
                          }}
                          className={`rounded-lg bg-slate-950/75 p-1 backdrop-blur-xs transition ${
                            file.starred
                              ? 'text-amber-400 opacity-100 ring-1 ring-amber-400/30'
                              : 'text-slate-300 opacity-0 group-hover:opacity-100 hover:text-amber-300'
                          }`}
                        >
                          <Star
                            strokeWidth={1.8}
                            className={`h-4 w-4 ${file.starred ? 'fill-amber-400/30' : ''}`}
                          />
                        </button>
                        <button
                          type="button"
                          title="Actions"
                          onClick={(e) => openFileMenu(e, file)}
                          className="rounded-lg bg-slate-950/75 p-1 text-slate-300 opacity-0 backdrop-blur-xs transition group-hover:opacity-100 hover:text-white"
                        >
                          <MoreHorizontal className="h-4 w-4" />
                        </button>
                      </div>

                      <button
                        type="button"
                        onClick={() => {
                          if (isSplit) {
                            setInspectedItem({ kind: 'file', file });
                          } else if (canPreview) {
                            setPreviewFile(file);
                          }
                        }}
                        onDoubleClick={() => {
                          if (canPreview) setPreviewFile(file);
                        }}
                        className={`relative flex aspect-4/3 w-full items-center justify-center overflow-hidden bg-slate-950/45 ${
                          isSplit || canPreview ? 'cursor-pointer' : 'cursor-default'
                        }`}
                      >
                        {prefs.showPreviews !== false && isThumb ? (
                          <img
                            src={api.thumbUrl(file.id)}
                            alt={file.name}
                            draggable={false}
                            loading="lazy"
                            className="h-full w-full object-cover transition duration-300 group-hover:scale-105"
                          />
                        ) : (
                          <>
                            <FileIconBadge mimeType={file.mimeType} size="lg" />
                            {ext && (
                              <span className="absolute right-2 bottom-2 rounded-md bg-slate-950/70 px-1.5 py-0.5 font-mono text-[9px] font-semibold text-slate-400">
                                {ext}
                              </span>
                            )}
                          </>
                        )}
                      </button>

                      <div className="px-3 py-2.5">
                        <div
                          className="truncate text-xs font-medium text-slate-100"
                          title={file.name}
                        >
                          {file.name}
                        </div>
                        <div className="text-[10px] text-slate-500">
                          {formatBytes(file.size)}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
            {!loading && hasMoreFiles && (
              <div className="cloud-panel flex flex-wrap items-center justify-between gap-2 rounded-2xl border px-4 py-3 text-xs">
                <span className="text-slate-400">
                  Affichage de{' '}
                  <span className="font-medium text-slate-200">{visibleFiles.length}</span> sur{' '}
                  <span className="font-medium text-slate-200">{sortedFiles.length}</span> fichiers
                </span>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setVisibleFileLimit((n) => n + FILE_PAGE_STEP)}
                    className="rounded-xl bg-sky-500/15 px-3 py-1.5 font-medium text-sky-300 transition hover:bg-sky-500/25"
                  >
                    Afficher {Math.min(FILE_PAGE_STEP, sortedFiles.length - visibleFiles.length)} de
                    plus
                  </button>
                  <button
                    type="button"
                    onClick={() => setVisibleFileLimit(sortedFiles.length)}
                    className="rounded-xl border border-slate-700 px-3 py-1.5 text-slate-300 transition hover:bg-slate-800"
                  >
                    Tout afficher
                  </button>
                </div>
              </div>
            )}
              </div>

              {/* Volet latéral détails / aperçu (3e mise en page : Split) */}
              {isSplit && (
                <aside className="cloud-panel sticky top-6 w-full shrink-0 space-y-4 rounded-2xl border p-4 xl:w-80">
                  {inspectedItem && inspectedItem.kind === 'file' ? (
                    (() => {
                      const f =
                        files.find((x) => x.id === inspectedItem.file.id) || inspectedItem.file;
                      const canPrev = getPreviewKind(f) !== null;
                      const canEd = isEditableText(f);
                      return (
                        <>
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
                              Détails du fichier
                            </span>
                            <div className="flex items-center gap-1">
                              <button
                                type="button"
                                title={f.starred ? 'Retirer des favoris' : 'Ajouter aux favoris'}
                                onClick={() =>
                                  void toggleStar('file', f.id, Boolean(f.starred), f.name)
                                }
                                className={`rounded-lg p-1.5 transition ${
                                  f.starred
                                    ? 'bg-amber-500/12 text-amber-400 ring-1 ring-inset ring-amber-400/20'
                                    : 'text-slate-500 hover:bg-slate-800 hover:text-amber-300'
                                }`}
                              >
                                <Star
                                  strokeWidth={1.8}
                                  className={`h-3.5 w-3.5 ${f.starred ? 'fill-amber-400/30' : ''}`}
                                />
                              </button>
                              <button
                                type="button"
                                onClick={() => setInspectedItem(null)}
                                className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-800 hover:text-slate-200"
                                title="Fermer"
                              >
                                <X className="h-3.5 w-3.5" />
                              </button>
                            </div>
                          </div>

                          <div
                            onClick={() => {
                              if (canPrev) setPreviewFile(f);
                            }}
                            className={`flex aspect-4/3 w-full items-center justify-center overflow-hidden rounded-xl border border-slate-800 bg-slate-950/60 ${
                              canPrev ? 'cursor-pointer' : ''
                            }`}
                          >
                            {prefs.showPreviews !== false && hasThumbnail(f) ? (
                              <img
                                src={api.thumbUrl(f.id)}
                                alt={f.name}
                                draggable={false}
                                className="h-full w-full object-cover"
                              />
                            ) : (
                              <FileIconBadge mimeType={f.mimeType} size="lg" />
                            )}
                          </div>

                          <div className="space-y-1">
                            <div className="break-words text-sm font-semibold text-white">
                              {f.name}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              {formatBytes(f.size)} · {f.mimeType}
                            </div>
                            <div className="text-[11px] text-slate-500">
                              Ajouté le {formatDate(f.createdAt)}
                            </div>
                          </div>

                          <div className="grid grid-cols-2 gap-2 pt-1">
                            {canPrev && (
                              <button
                                type="button"
                                onClick={() => setPreviewFile(f)}
                                className="flex items-center justify-center gap-1.5 rounded-xl bg-sky-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400"
                              >
                                <Eye className="h-3.5 w-3.5" />
                                <span>Aperçu</span>
                              </button>
                            )}
                            {canEd && (
                              <button
                                type="button"
                                onClick={() => setEditorState({ open: true, file: f })}
                                className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                              >
                                <FilePenLine className="h-3.5 w-3.5 text-amber-400" />
                                <span>Éditer</span>
                              </button>
                            )}
                            {(f.name.toLowerCase().endsWith('.zip') || f.mimeType === 'application/zip') && (
                              <button
                                type="button"
                                onClick={() => void handleExtractZip(f)}
                                className="flex items-center justify-center gap-1.5 rounded-xl border border-emerald-500/35 bg-emerald-500/12 px-3 py-2 text-xs font-medium text-emerald-300 hover:bg-emerald-500/20"
                              >
                                <PackageOpen className="h-3.5 w-3.5" />
                                <span>Extraire</span>
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() => setTagsTarget(f)}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Tag className="h-3.5 w-3.5 text-violet-400" />
                              <span>Tags</span>
                            </button>
                            <button
                              type="button"
                              onClick={() => setVersionsTarget(f)}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <History className="h-3.5 w-3.5 text-sky-400" />
                              <span>Versions</span>
                            </button>
                            <a
                              href={api.downloadUrl(f.id)}
                              download={f.name}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Download className="h-3.5 w-3.5 text-sky-400" />
                              <span>Télécharger</span>
                            </a>
                            <button
                              type="button"
                              onClick={() =>
                                setShareTarget({ kind: 'file', id: f.id, name: f.name })
                              }
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Share2 className="h-3.5 w-3.5 text-sky-400" />
                              <span>Partager</span>
                            </button>
                            <button
                              type="button"
                              onClick={() => {
                                setRenameTarget({ kind: 'file', id: f.id, name: f.name });
                                setRenameValue(f.name);
                              }}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Pencil className="h-3.5 w-3.5 text-slate-400" />
                              <span>Renommer</span>
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleTrash('file', f.id, f.name)}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/20"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              <span>Corbeille</span>
                            </button>
                          </div>
                        </>
                      );
                    })()
                  ) : inspectedItem && inspectedItem.kind === 'folder' ? (
                    (() => {
                      const d =
                        folders.find((x) => x.id === inspectedItem.folder.id) ||
                        inspectedItem.folder;
                      const fStyle = getFolderIconStyle(d.color, prefs.folderColor);
                      return (
                        <>
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
                              Détails du dossier
                            </span>
                            <div className="flex items-center gap-1">
                              <button
                                type="button"
                                title={d.starred ? 'Retirer des favoris' : 'Ajouter aux favoris'}
                                onClick={() =>
                                  void toggleStar('folder', d.id, Boolean(d.starred), d.name)
                                }
                                className={`rounded-lg p-1.5 transition ${
                                  d.starred
                                    ? 'bg-amber-500/12 text-amber-400 ring-1 ring-inset ring-amber-400/20'
                                    : 'text-slate-500 hover:bg-slate-800 hover:text-amber-300'
                                }`}
                              >
                                <Star
                                  strokeWidth={1.8}
                                  className={`h-3.5 w-3.5 ${d.starred ? 'fill-amber-400/30' : ''}`}
                                />
                              </button>
                              <button
                                type="button"
                                onClick={() => setInspectedItem(null)}
                                className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-800 hover:text-slate-200"
                                title="Fermer"
                              >
                                <X className="h-3.5 w-3.5" />
                              </button>
                            </div>
                          </div>

                          <div
                            onClick={() => {
                              setSearch('');
                              setFolderId(d.id);
                            }}
                            className="flex aspect-4/3 w-full cursor-pointer items-center justify-center rounded-xl border border-slate-800 bg-slate-950/60"
                          >
                            <div
                              className="flex h-16 w-16 items-center justify-center rounded-2xl"
                              style={{ backgroundColor: fStyle.fill }}
                            >
                              <FolderIcon className="h-9 w-9" style={fStyle} />
                            </div>
                          </div>

                          <div className="space-y-1">
                            <div className="break-words text-sm font-semibold text-white">
                              {d.name}
                            </div>
                            <div className="text-[11px] text-slate-400">Dossier</div>
                            <div className="text-[11px] text-slate-500">
                              Créé le {formatDate(d.createdAt)}
                            </div>
                          </div>

                          <div className="grid grid-cols-2 gap-2 pt-1">
                            <button
                              type="button"
                              onClick={() => {
                                setSearch('');
                                setFolderId(d.id);
                              }}
                              className="flex items-center justify-center gap-1.5 rounded-xl bg-sky-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400"
                            >
                              <FolderOpen className="h-3.5 w-3.5" />
                              <span>Ouvrir</span>
                            </button>
                            <a
                              href={api.folderArchiveUrl(d.id)}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Archive className="h-3.5 w-3.5 text-amber-400" />
                              <span>ZIP</span>
                            </a>
                            <button
                              type="button"
                              onClick={() =>
                                setShareTarget({ kind: 'folder', id: d.id, name: d.name })
                              }
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Share2 className="h-3.5 w-3.5 text-sky-400" />
                              <span>Partager</span>
                            </button>
                            <button
                              type="button"
                              onClick={() => {
                                setRenameTarget({
                                  kind: 'folder',
                                  id: d.id,
                                  name: d.name,
                                  color: d.color ?? null,
                                });
                                setRenameValue(d.name);
                                setRenameColor(d.color ?? '');
                              }}
                              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
                            >
                              <Pencil className="h-3.5 w-3.5 text-slate-400" />
                              <span>Renommer</span>
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleTrash('folder', d.id, d.name)}
                              className="col-span-2 flex items-center justify-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/20"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              <span>Mettre à la corbeille</span>
                            </button>
                          </div>
                        </>
                      );
                    })()
                  ) : (
                    <div className="space-y-3 py-4 text-center">
                      <div className="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-sky-500/12 text-sky-400">
                        <FolderOpen className="h-5 w-5" />
                      </div>
                      <div>
                        <div className="text-xs font-semibold text-white">
                          {breadcrumbs.length > 0
                            ? breadcrumbs[breadcrumbs.length - 1].name
                            : 'Racine'}
                        </div>
                        <p className="mt-1 text-[11px] text-slate-400">
                          {sortedFolders.length} dossier{sortedFolders.length > 1 ? 's' : ''} ·{' '}
                          {sortedFiles.length} fichier{sortedFiles.length > 1 ? 's' : ''}
                        </p>
                      </div>
                      <p className="text-[11px] text-slate-500">
                        1 clic sur un élément affiche ses détails ici. Double-clic (ou Entrée) pour
                        l&apos;ouvrir.
                      </p>
                    </div>
                  )}
                </aside>
              )}
            </div>
          </>
        ) : tab === 'favorites' ? (
          <Suspense fallback={<ViewFallback />}>
            <FavoritesView
              loading={loading}
              starredCount={starredCount}
              folders={favFolders}
              files={favFiles}
              paths={favPaths}
              folderColorPref={prefs.folderColor}
              showPreviews={prefs.showPreviews !== false}
              onOpenFolder={(id) => {
                setTab('files');
                setSearch('');
                setFolderId(id);
              }}
              onPreviewFile={(file) => setPreviewFile(file)}
              onEditFile={(file) => setEditorState({ open: true, file })}
              onToggleStar={(kind, id, starred, name) => void toggleStar(kind, id, starred, name)}
              onOpenFolderMenu={openFolderMenu}
              onOpenFileMenu={openFileMenu}
            />
          </Suspense>
        ) : tab === 's3' ? (
          (() => {
            const activeMount = s3Mounts.find((m) => m.id === activeMountId) ?? s3Mounts[0];
            if (!activeMount) {
              return (
                <div className="cloud-panel rounded-2xl border p-10 text-center text-xs text-slate-400">
                  Aucun stockage S3 disponible.
                </div>
              );
            }
            return (
              <Suspense fallback={<ViewFallback />}>
                <RemoteBrowserView
                  protocol="s3"
                  mount={activeMount}
                  prefs={prefs}
                  initialPath={remotePath}
                  onPathChange={setRemotePath}
                  onNotify={notify}
                  onApiError={handleApiError}
                />
              </Suspense>
            );
          })()
        ) : tab === 'sftp' ? (
          (() => {
            const activeSftp = sftpMounts.find((m) => m.id === activeSftpId) ?? sftpMounts[0];
            if (!activeSftp) {
              return (
                <div className="cloud-panel rounded-2xl border p-10 text-center text-xs text-slate-400">
                  Aucun stockage SFTP disponible.
                </div>
              );
            }
            return (
              <Suspense fallback={<ViewFallback />}>
                <RemoteBrowserView
                  protocol="sftp"
                  mount={activeSftp}
                  prefs={prefs}
                  initialPath={remotePath}
                  onPathChange={setRemotePath}
                  onNotify={notify}
                  onApiError={handleApiError}
                />
              </Suspense>
            );
          })()
        ) : tab === 'webdav' ? (
          (() => {
            const activeWebdav =
              webdavMounts.find((m) => m.id === activeWebdavId) ?? webdavMounts[0];
            if (!activeWebdav) {
              return (
                <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
                  <Cloud className="h-8 w-8 text-slate-500" />
                  <div className="text-sm font-medium text-slate-200">
                    Aucun montage WebDAV externe disponible
                  </div>
                </div>
              );
            }
            return (
              <Suspense fallback={<ViewFallback />}>
                <RemoteBrowserView
                  protocol="webdav"
                  mount={activeWebdav}
                  prefs={prefs}
                  initialPath={remotePath}
                  onPathChange={setRemotePath}
                  onNotify={notify}
                  onApiError={handleApiError}
                />
              </Suspense>
            );
          })()
        ) : tab === 'photos' ? (
          <Suspense fallback={<ViewFallback />}>
            <PhotosView
              onPreview={(file, gallery) => {
                setPreviewSiblings(gallery);
                setPreviewFile(file);
              }}
              onApiError={handleApiError}
            />
          </Suspense>
        ) : tab === 'shares' ? (
          <Suspense fallback={<ViewFallback />}>
            <SharesView onNotify={notify} onApiError={handleApiError} />
          </Suspense>
        ) : tab === 'sync' ? (
          <Suspense fallback={<ViewFallback />}>
            <SyncView
              s3Mounts={s3Mounts}
              sftpMounts={sftpMounts}
              webdavMounts={webdavMounts}
              onNotify={notify}
              onApiError={handleApiError}
            />
          </Suspense>
        ) : tab === 'settings' ? (
          <Suspense fallback={<ViewFallback />}>
            <SettingsView
              user={user}
              prefs={prefs}
              branding={branding}
              appVersion={appVersion}
              onPrefsChange={onPrefsChange}
              onWallpaperChanged={onWallpaperChanged}
              onBrandingChange={onBrandingChange}
              onUserUpdated={onUserUpdated}
              onMountsChanged={() => void loadExternalMounts()}
              onNotify={notify}
              onApiError={handleApiError}
            />
          </Suspense>
        ) : (
          <Suspense fallback={<ViewFallback />}>
            <TrashView
              loading={loading}
              trashCount={trashCount}
              trashBytes={trashBytes}
              folders={trashFolders}
              files={trashFiles}
              onEmptyTrash={requestEmptyTrash}
              onRestore={(kind, id, name) => void handleRestore(kind, id, name)}
              onPurge={requestPurge}
            />
          </Suspense>
        )}
      </main>

      {/* Menu contextuel clic-droit / ⋯ */}
      {ctxMenu && (
        <ContextMenu
          x={ctxMenu.x}
          y={ctxMenu.y}
          items={ctxMenu.items}
          onClose={() => setCtxMenu(null)}
        />
      )}

      {/* Modale Nouveau dossier */}
      {showNewFolder && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setShowNewFolder(false);
          }}
        >
          <form
            onSubmit={handleCreateFolder}
            className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl"
          >
            <h2 className="mb-1 text-base font-semibold text-white">Nouveau dossier</h2>
            <p className="mb-4 text-xs text-slate-400">
              Choisissez un nom pour le dossier dans l&apos;emplacement courant.
            </p>
            <input
              type="text"
              required
              autoFocus
              maxLength={255}
              placeholder="Ex. Factures 2026"
              value={newFolderName}
              onChange={(e) => setNewFolderName(e.target.value)}
              className="mb-4 w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
            <div className="mb-5">
              <div className="mb-2 text-[11px] font-medium text-slate-400">Couleur (optionnelle)</div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setNewFolderColor('')}
                  className={`rounded-lg border px-2 py-1 text-[11px] transition ${
                    newFolderColor === ''
                      ? 'border-sky-500 bg-sky-500/15 text-white'
                      : 'border-slate-700 text-slate-400 hover:border-slate-600'
                  }`}
                >
                  Par défaut
                </button>
                {FOLDER_COLOR_OPTIONS.map((c) => (
                  <button
                    key={c.id}
                    type="button"
                    title={c.label}
                    onClick={() => setNewFolderColor(c.id)}
                    className={`h-6 w-6 rounded-full transition ${
                      newFolderColor === c.id
                        ? 'ring-2 ring-slate-100 ring-offset-2 ring-offset-slate-900'
                        : 'opacity-80 hover:opacity-100'
                    }`}
                    style={{ backgroundColor: c.stroke }}
                  />
                ))}
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setShowNewFolder(false)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={creatingFolder}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {creatingFolder ? 'Création…' : 'Créer'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modale Renommer / Modifier */}
      {renameTarget && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setRenameTarget(null);
          }}
        >
          <form
            onSubmit={handleRenameSubmit}
            className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl"
          >
            <h2 className="mb-1 text-base font-semibold text-white">
              {renameTarget.kind === 'folder' ? 'Modifier le dossier' : 'Renommer le fichier'}
            </h2>
            <p className="mb-4 truncate text-xs text-slate-400">{renameTarget.name}</p>
            <input
              type="text"
              required
              autoFocus
              maxLength={255}
              value={renameValue}
              onChange={(e) => setRenameValue(e.target.value)}
              className="mb-4 w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
            {renameTarget.kind === 'folder' && (
              <div className="mb-5">
                <div className="mb-2 text-[11px] font-medium text-slate-400">Couleur du dossier</div>
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setRenameColor('')}
                    className={`rounded-lg border px-2 py-1 text-[11px] transition ${
                      renameColor === ''
                        ? 'border-sky-500 bg-sky-500/15 text-white'
                        : 'border-slate-700 text-slate-400 hover:border-slate-600'
                    }`}
                  >
                    Par défaut
                  </button>
                  {FOLDER_COLOR_OPTIONS.map((c) => (
                    <button
                      key={c.id}
                      type="button"
                      title={c.label}
                      onClick={() => setRenameColor(c.id)}
                      className={`h-6 w-6 rounded-full transition ${
                        renameColor === c.id
                          ? 'ring-2 ring-slate-100 ring-offset-2 ring-offset-slate-900'
                          : 'opacity-80 hover:opacity-100'
                      }`}
                      style={{ backgroundColor: c.stroke }}
                    />
                  ))}
                </div>
              </div>
            )}
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setRenameTarget(null)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={renaming}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {renaming ? 'Enregistrement…' : 'Enregistrer'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modale Déplacer (unitaire ou groupé) */}
      {moveTarget && (
        <Suspense fallback={null}>
          <MoveModal
            itemKind={moveTarget.kind}
            itemId={moveTarget.id}
            itemName={moveTarget.name}
            currentParentId={moveTarget.currentParentId}
            forbiddenFolderIds={moveTarget.forbiddenFolderIds}
            onMove={(targetId) => moveItem(moveTarget.kind, moveTarget.id, moveTarget.name, targetId)}
            onClose={() => setMoveTarget(null)}
          />
        </Suspense>
      )}

      {/* Modale Partager */}
      {shareTarget && (
        <Suspense fallback={null}>
          <ShareModal
            kind={shareTarget.kind}
            id={shareTarget.id}
            name={shareTarget.name}
            onCreated={() => notify('ok', 'Lien de partage créé.')}
            onClose={() => setShareTarget(null)}
          />
        </Suspense>
      )}

      {/* Modale Prévisualisation */}
      {previewFile && (
        <Suspense fallback={null}>
          <PreviewModal
            file={previewFile}
            siblings={previewSiblings ?? sortedFiles}
            onSelect={(f) => setPreviewFile(f)}
            onEdit={(f) => {
              setPreviewFile(null);
              setPreviewSiblings(null);
              setEditorState({ open: true, file: f });
            }}
            onClose={() => {
              setPreviewFile(null);
              setPreviewSiblings(null);
            }}
          />
        </Suspense>
      )}

      {/* Modale Éditeur texte / Markdown */}
      {editorState.open && (
        <Suspense fallback={null}>
          <TextEditorModal
            file={editorState.file}
            folderId={folderId}
            onSaved={(saved, created) => {
              notify(
                'ok',
                created
                  ? `Fichier « ${saved.name} » créé.`
                  : `Fichier « ${saved.name} » enregistré.`,
              );
              void loadFolder(folderId);
              if (tab === 'dashboard') {
                setDashboardKey((k) => k + 1);
              }
            }}
            onClose={() => setEditorState({ open: false, file: null })}
          />
        </Suspense>
      )}

      {/* Modale Confirmation définitive */}
      {confirmAction && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setConfirmAction(null);
          }}
        >
          <div className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl">
            <h2 className="mb-1.5 text-base font-semibold text-white">{confirmAction.title}</h2>
            <p className="mb-5 text-xs leading-relaxed text-slate-400">
              {confirmAction.description}
            </p>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setConfirmAction(null)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="button"
                onClick={() => {
                  const fn = confirmAction.run;
                  setConfirmAction(null);
                  void fn();
                }}
                className="rounded-xl bg-rose-500 px-4 py-2 text-xs font-medium text-white hover:bg-rose-400"
              >
                {confirmAction.confirmLabel}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Modale Historique des versions */}
      {versionsTarget && (
        <FileVersionsModal
          file={versionsTarget}
          onRestored={() => void refreshCurrent()}
          onNotify={notify}
          onApiError={handleApiError}
          onClose={() => setVersionsTarget(null)}
        />
      )}

      {/* Modale Tags colorés */}
      {tagsTarget && (
        <FileTagsModal
          file={tagsTarget}
          allTags={allTags}
          assignedTagIds={fileTagsMap[tagsTarget.id] || []}
          onUpdated={(nextTags, nextIds) => {
            setAllTags(nextTags);
            setFileTagsMap((prev) => ({ ...prev, [tagsTarget.id]: nextIds }));
          }}
          onNotify={notify}
          onApiError={handleApiError}
          onClose={() => setTagsTarget(null)}
        />
      )}

      {/* Barre d'actions flottante en bas d'écran (sélection multiple, zéro saut de mise en page) */}
      {tab === 'files' && selectedCount > 0 && (
        <div
          role="region"
          aria-label="Actions sur la sélection"
          className="cloud-panel cloud-modal-in fixed bottom-5 left-1/2 z-40 flex max-w-[calc(100vw-24px)] -translate-x-1/2 flex-wrap items-center justify-center gap-2 rounded-2xl border border-sky-500/40 bg-slate-900/95 px-3.5 py-2.5 shadow-2xl backdrop-blur-md lg:left-[calc(50%+7.5rem)]"
        >
          <button
            type="button"
            onClick={toggleSelectAll}
            title={allSelected ? 'Tout désélectionner' : 'Tout sélectionner'}
            className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-xs font-semibold text-sky-300 transition hover:bg-slate-800 hover:text-white"
          >
            {allSelected ? (
              <CheckSquare className="h-4 w-4" />
            ) : (
              <Square className="h-4 w-4" />
            )}
            <span>
              {selectedCount} sélectionné{selectedCount > 1 ? 's' : ''}
            </span>
          </button>

          <span className="h-4 w-px bg-slate-700/80" aria-hidden="true" />

          <button
            type="button"
            disabled={batchBusy}
            onClick={handleBatchZip}
            className="flex items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-950/70 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
          >
            <Archive className="h-3.5 w-3.5 text-amber-400" />
            <span>ZIP</span>
          </button>
          <button
            type="button"
            disabled={batchBusy}
            onClick={() =>
              setMoveTarget({
                kind: 'batch',
                id: '',
                name: `${selectedCount} élément(s) sélectionné(s)`,
                currentParentId: folderId,
                forbiddenFolderIds: Array.from(selectedFolders),
              })
            }
            className="flex items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-950/70 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
          >
            <FolderInput className="h-3.5 w-3.5 text-sky-400" />
            <span>Déplacer</span>
          </button>
          <button
            type="button"
            disabled={batchBusy}
            onClick={handleBatchTrash}
            className="flex items-center gap-1.5 rounded-xl border border-rose-500/35 bg-rose-500/15 px-2.5 py-1.5 text-xs font-medium text-rose-200 transition hover:bg-rose-500/25 disabled:opacity-60"
          >
            <Trash2 className="h-3.5 w-3.5" />
            <span>Corbeille</span>
          </button>
          <button
            type="button"
            onClick={clearSelection}
            title="Annuler la sélection"
            className="rounded-xl p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Toast avec bouton Annuler éventuel */}
      {toast && (
        <div
          role="status"
          className={`cloud-panel cloud-modal-in fixed right-3 bottom-4 left-3 z-50 flex items-center justify-between gap-3 rounded-xl border px-4 py-2.5 text-xs font-medium shadow-xl sm:right-5 sm:bottom-5 sm:left-auto sm:max-w-md ${
            toast.type === 'ok' ? 'border-emerald-500/35 text-emerald-300' : 'border-rose-500/35 text-rose-300'
          }`}
        >
          <span>{toast.text}</span>
          {toast.undo && (
            <button
              type="button"
              onClick={() => {
                const fn = toast.undo;
                setToast(null);
                fn?.();
              }}
              className="rounded-lg bg-slate-800 px-2 py-1 text-sky-300 transition hover:bg-slate-700 hover:text-white"
            >
              Annuler
            </button>
          )}
        </div>
      )}
    </div>
  );
}
