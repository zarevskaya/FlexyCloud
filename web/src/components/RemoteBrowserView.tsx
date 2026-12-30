import { DragEvent, FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ChevronRight,
  Cloud,
  Database,
  Download,
  Eye,
  File as FileIcon,
  FileArchive,
  FileAudio,
  FileCode,
  FileImage,
  FilePenLine,
  FilePlus2,
  FileText,
  FileVideo,
  Folder as FolderIcon,
  FolderPlus,
  LayoutGrid,
  List,
  Lock,
  Pencil,
  RefreshCw,
  Save,
  Search,
  Server,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { api, ApiError, MAX_EDITABLE_BYTES, PreviewKind, UserPreferences } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';
import { getFolderIconStyle } from '../utils/theme';

export type RemoteProtocol = 's3' | 'sftp' | 'webdav';

export interface RemoteMountSummary {
  id: string;
  name: string;
  readOnly: boolean;
}

interface RemoteEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  modTime: number;
}

interface RemoteBrowserViewProps {
  protocol: RemoteProtocol;
  mount: RemoteMountSummary;
  prefs: UserPreferences;
  initialPath?: string;
  onPathChange?: (nextPath: string) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const IMAGE_EXTS = new Set(['.jpg', '.jpeg', '.png', '.gif', '.webp', '.avif']);
const VIDEO_EXTS = new Set(['.mp4', '.webm', '.ogg', '.mov']);
const AUDIO_EXTS = new Set(['.mp3', '.wav', '.ogg', '.flac', '.m4a', '.aac', '.opus']);
const TEXT_EXTS = new Set([
  '.txt', '.md', '.markdown', '.csv', '.tsv', '.json', '.yaml', '.yml', '.toml',
  '.ini', '.conf', '.env', '.log', '.go', '.ts', '.tsx', '.js', '.jsx', '.py',
  '.rs', '.sh', '.sql', '.css', '.c', '.h', '.cpp', '.java', '.php', '.rb',
]);

function extOf(name: string): string {
  const i = name.lastIndexOf('.');
  return i >= 0 ? name.slice(i).toLowerCase() : '';
}

function remotePreviewKind(name: string): PreviewKind {
  const ext = extOf(name);
  if (ext === '.html' || ext === '.htm' || ext === '.svg' || ext === '.xhtml') return null;
  if (IMAGE_EXTS.has(ext)) return 'image';
  if (VIDEO_EXTS.has(ext)) return 'video';
  if (AUDIO_EXTS.has(ext)) return 'audio';
  if (ext === '.pdf') return 'pdf';
  if (TEXT_EXTS.has(ext)) return 'text';
  return null;
}

function remoteIsEditable(entry: RemoteEntry): boolean {
  if (entry.isDir || entry.size > MAX_EDITABLE_BYTES) return false;
  const ext = extOf(entry.name);
  return TEXT_EXTS.has(ext) || ext === '.xml' || ext === '.html' || ext === '.htm' || ext === '.svg';
}

function remoteIconForName(name: string) {
  const ext = extOf(name);
  if (IMAGE_EXTS.has(ext)) return { Icon: FileImage, color: 'text-emerald-400', bg: 'bg-emerald-500/12' };
  if (VIDEO_EXTS.has(ext)) return { Icon: FileVideo, color: 'text-violet-400', bg: 'bg-violet-500/12' };
  if (AUDIO_EXTS.has(ext)) return { Icon: FileAudio, color: 'text-amber-400', bg: 'bg-amber-500/12' };
  if (['.zip', '.tar', '.gz', '.7z', '.rar', '.bz2', '.xz'].includes(ext)) {
    return { Icon: FileArchive, color: 'text-orange-400', bg: 'bg-orange-500/12' };
  }
  if (ext === '.pdf' || ext === '.md' || ext === '.txt' || ext === '.doc' || ext === '.docx') {
    return { Icon: FileText, color: 'text-sky-400', bg: 'bg-sky-500/12' };
  }
  if (TEXT_EXTS.has(ext) || ext === '.xml' || ext === '.html') {
    return { Icon: FileCode, color: 'text-cyan-400', bg: 'bg-cyan-500/12' };
  }
  return { Icon: FileIcon, color: 'text-slate-400', bg: 'bg-slate-500/12' };
}

interface ProtocolMeta {
  label: string;
  shortTarget: string;
  dropSubtitle: string;
  emptyFolderText: string;
  folderLabel: string;
  deleteTitle: string;
  Icon: typeof Database;
  iconColor: string;
  emptyBg: string;
  dropBorder: string;
  progressBorder: string;
  progressText: string;
  progressBar: string;
  trailingSlashBreadcrumb: boolean;
  canRenameDir: boolean;
  list: (mountId: string, path: string) => Promise<RemoteEntry[]>;
  upload: (
    mountId: string,
    path: string,
    file: File,
    onProgress: (pct: number) => void,
  ) => Promise<unknown>;
  createFolder: (mountId: string, path: string, name: string) => Promise<unknown>;
  rename: (mountId: string, path: string, nextName: string, isDir: boolean) => Promise<unknown>;
  remove: (mountId: string, path: string, isDir: boolean) => Promise<unknown>;
  fetchText: (mountId: string, path: string) => Promise<string>;
  putText: (
    mountId: string,
    payload: { existingPath: string | null; dir: string; name: string; content: string },
  ) => Promise<string>;
  downloadUrl: (mountId: string, path: string) => string;
  previewUrl: (mountId: string, path: string) => string;
}

const PROTOCOLS: Record<RemoteProtocol, ProtocolMeta> = {
  s3: {
    label: 'S3',
    shortTarget: 'sur S3',
    dropSubtitle: 'Envoi en streaming direct vers le bucket S3',
    emptyFolderText: 'Ce dossier S3 est vide',
    folderLabel: 'Dossier S3',
    deleteTitle: 'Supprimer du bucket S3 ?',
    Icon: Database,
    iconColor: 'text-cyan-400',
    emptyBg: 'bg-cyan-500/12 text-cyan-400',
    dropBorder: 'border-cyan-400',
    progressBorder: 'border-cyan-500/35',
    progressText: 'text-cyan-300',
    progressBar: 'bg-cyan-400',
    trailingSlashBreadcrumb: true,
    canRenameDir: false,
    async list(mountId, path) {
      const res = await api.s3List(mountId, path);
      const dirs: RemoteEntry[] = (res.folders ?? []).map((f) => ({
        name: f.name,
        path: f.prefix,
        isDir: true,
        size: 0,
        modTime: 0,
      }));
      const objs: RemoteEntry[] = (res.objects ?? []).map((o) => ({
        name: o.name,
        path: o.key,
        isDir: false,
        size: o.size,
        modTime: o.lastModified,
      }));
      return [...dirs, ...objs];
    },
    upload: (id, path, file, onProgress) => api.s3Upload(id, path, file, onProgress),
    createFolder: (id, path, name) => api.s3CreateFolder(id, path, name),
    rename: (id, path, next) => api.s3Rename(id, path, next),
    remove: (id, path, isDir) => api.s3Delete(id, path, isDir),
    fetchText: (id, path) => api.s3FetchText(id, path),
    async putText(id, { existingPath, dir, name, content }) {
      if (existingPath) {
        await api.s3PutText(id, { key: existingPath, content });
        return name;
      }
      const res = await api.s3PutText(id, { prefix: dir, name, content });
      return res.key.split('/').pop() || name;
    },
    downloadUrl: (id, path) => api.s3DownloadUrl(id, path),
    previewUrl: (id, path) => api.s3PreviewUrl(id, path),
  },
  sftp: {
    label: 'SFTP',
    shortTarget: 'en SFTP',
    dropSubtitle: 'Envoi direct par SFTP chiffré',
    emptyFolderText: 'Ce dossier SFTP est vide',
    folderLabel: 'Dossier SFTP',
    deleteTitle: 'Supprimer sur le serveur SFTP ?',
    Icon: Server,
    iconColor: 'text-indigo-400',
    emptyBg: 'bg-indigo-500/12 text-indigo-400',
    dropBorder: 'border-indigo-400',
    progressBorder: 'border-indigo-500/35',
    progressText: 'text-indigo-300',
    progressBar: 'bg-indigo-400',
    trailingSlashBreadcrumb: false,
    canRenameDir: true,
    async list(mountId, path) {
      const res = await api.sftpList(mountId, path);
      return res.entries ?? [];
    },
    upload: (id, path, file, onProgress) => api.sftpUpload(id, path, file, onProgress),
    createFolder: (id, path, name) => api.sftpCreateFolder(id, path, name),
    rename: (id, path, next) => api.sftpRename(id, path, next),
    remove: (id, path, isDir) => api.sftpDelete(id, path, isDir),
    fetchText: (id, path) => api.sftpFetchText(id, path),
    async putText(id, { existingPath, dir, name, content }) {
      if (existingPath) {
        await api.sftpPutText(id, { path: existingPath, content });
        return name;
      }
      const res = await api.sftpPutText(id, { dir, name, content });
      return res.path.split('/').pop() || name;
    },
    downloadUrl: (id, path) => api.sftpDownloadUrl(id, path),
    previewUrl: (id, path) => api.sftpPreviewUrl(id, path),
  },
  webdav: {
    label: 'WebDAV',
    shortTarget: 'sur WebDAV',
    dropSubtitle: 'Envoi direct vers le serveur WebDAV',
    emptyFolderText: 'Ce dossier WebDAV est vide',
    folderLabel: 'Dossier WebDAV',
    deleteTitle: 'Supprimer sur le serveur WebDAV ?',
    Icon: Cloud,
    iconColor: 'text-teal-400',
    emptyBg: 'bg-teal-500/12 text-teal-400',
    dropBorder: 'border-teal-400',
    progressBorder: 'border-teal-500/35',
    progressText: 'text-teal-300',
    progressBar: 'bg-teal-400',
    trailingSlashBreadcrumb: false,
    canRenameDir: true,
    async list(mountId, path) {
      const res = await api.webdavList(mountId, path);
      return res.entries ?? [];
    },
    upload: (id, path, file, onProgress) => api.webdavUpload(id, path, file, onProgress),
    createFolder: (id, path, name) => api.webdavCreateFolder(id, path, name),
    rename: (id, path, next, isDir) => api.webdavRename(id, path, next, isDir),
    remove: (id, path, isDir) => api.webdavDelete(id, path, isDir),
    fetchText: (id, path) => api.webdavFetchText(id, path),
    async putText(id, { existingPath, dir, name, content }) {
      if (existingPath) {
        await api.webdavPutText(id, { path: existingPath, content });
        return name;
      }
      const res = await api.webdavPutText(id, { dir, name, content });
      return res.path.split('/').pop() || name;
    },
    downloadUrl: (id, path) => api.webdavDownloadUrl(id, path),
    previewUrl: (id, path) => api.webdavPreviewUrl(id, path),
  },
};

export function RemoteBrowserView({
  protocol,
  mount,
  prefs,
  initialPath = '',
  onPathChange,
  onNotify,
  onApiError,
}: RemoteBrowserViewProps) {
  const proto = PROTOCOLS[protocol];
  const ProtoIcon = proto.Icon;

  const [curPath, setCurPath] = useState(initialPath);
  const navigateTo = useCallback(
    (nextPath: string) => {
      setCurPath(nextPath);
      onPathChange?.(nextPath);
    },
    [onPathChange],
  );
  const [entries, setEntries] = useState<RemoteEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [filter, setFilter] = useState('');
  const [viewMode, setViewMode] = useState<'list' | 'grid'>(prefs.defaultView || 'list');
  const [dragging, setDragging] = useState(false);
  const [uploadProgress, setUploadProgress] = useState<{ name: string; pct: number } | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const [showNewFolder, setShowNewFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [creatingFolder, setCreatingFolder] = useState(false);

  const [renameTarget, setRenameTarget] = useState<RemoteEntry | null>(null);
  const [renameVal, setRenameVal] = useState('');
  const [renaming, setRenaming] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<RemoteEntry | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [previewEntry, setPreviewEntry] = useState<RemoteEntry | null>(null);
  const [previewText, setPreviewText] = useState<string | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);

  const [editorState, setEditorState] = useState<{ open: boolean; path: string | null; name: string }>({
    open: false,
    path: null,
    name: '',
  });
  const [editorContent, setEditorContent] = useState('');
  const [editorLoading, setEditorLoading] = useState(false);
  const [editorSaving, setEditorSaving] = useState(false);

  useEffect(() => {
    setCurPath(initialPath);
    setFilter('');
    setPreviewEntry(null);
    setEditorState({ open: false, path: null, name: '' });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [protocol, mount.id]);

  // Synchronise le chemin interne quand l'URL change (Précédent / Suivant du navigateur)
  useEffect(() => {
    setCurPath((prev) => (prev === initialPath ? prev : initialPath));
  }, [initialPath]);

  const loadReqIdRef = useRef(0);
  const previewReqIdRef = useRef(0);
  const editorReqIdRef = useRef(0);

  const load = useCallback(
    async (targetPath: string) => {
      const reqId = ++loadReqIdRef.current;
      setLoading(true);
      try {
        const list = await PROTOCOLS[protocol].list(mount.id, targetPath);
        if (reqId !== loadReqIdRef.current) return;
        setEntries(list);
      } catch (err) {
        if (reqId !== loadReqIdRef.current) return;
        onApiError(err, `Lecture ${PROTOCOLS[protocol].label} impossible.`);
      } finally {
        if (reqId === loadReqIdRef.current) setLoading(false);
      }
    },
    [protocol, mount.id, onApiError],
  );

  useEffect(() => {
    void load(curPath);
  }, [load, curPath]);

  const breadcrumbs = useMemo(() => {
    if (!curPath) return [];
    const parts = curPath.split('/').filter(Boolean);
    return parts.map((name, idx) => {
      const joined = parts.slice(0, idx + 1).join('/');
      return {
        name,
        path: proto.trailingSlashBreadcrumb ? `${joined}/` : joined,
      };
    });
  }, [curPath, proto.trailingSlashBreadcrumb]);

  const filteredFolders = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return entries.filter((e) => e.isDir && (!q || e.name.toLowerCase().includes(q)));
  }, [entries, filter]);

  const filteredFiles = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return entries.filter((e) => !e.isDir && (!q || e.name.toLowerCase().includes(q)));
  }, [entries, filter]);

  const folderStyle = getFolderIconStyle(null, prefs.folderColor);

  async function uploadFiles(fileList: FileList | File[]) {
    if (mount.readOnly) {
      onNotify('err', `Ce montage ${proto.label} est en lecture seule.`);
      return;
    }
    const arr = Array.from(fileList);
    if (arr.length === 0) return;
    let okCount = 0;
    for (const file of arr) {
      setUploadProgress({ name: file.name, pct: 0 });
      try {
        await proto.upload(mount.id, curPath, file, (pct) => {
          setUploadProgress({ name: file.name, pct });
        });
        okCount++;
      } catch (err) {
        onApiError(err, `Échec de l'envoi ${proto.label} de « ${file.name} ».`);
      }
    }
    setUploadProgress(null);
    if (okCount > 0) {
      onNotify(
        'ok',
        `${okCount} fichier${okCount > 1 ? 's' : ''} envoyé${okCount > 1 ? 's' : ''} ${proto.shortTarget}.`,
      );
      await load(curPath);
    }
  }

  async function handleCreateFolder(e: FormEvent) {
    e.preventDefault();
    const name = newFolderName.trim();
    if (!name) return;
    setCreatingFolder(true);
    try {
      await proto.createFolder(mount.id, curPath, name);
      setShowNewFolder(false);
      setNewFolderName('');
      onNotify('ok', `Dossier « ${name} » créé ${proto.shortTarget}.`);
      await load(curPath);
    } catch (err) {
      onApiError(err, `Création du dossier ${proto.label} impossible.`);
    } finally {
      setCreatingFolder(false);
    }
  }

  async function handleRename(e: FormEvent) {
    e.preventDefault();
    if (!renameTarget) return;
    const next = renameVal.trim();
    if (!next || next === renameTarget.name) {
      setRenameTarget(null);
      return;
    }
    setRenaming(true);
    try {
      await proto.rename(mount.id, renameTarget.path, next, renameTarget.isDir);
      setRenameTarget(null);
      onNotify('ok', `Renommé en « ${next} ».`);
      await load(curPath);
    } catch (err) {
      onApiError(err, `Renommage ${proto.label} impossible.`);
    } finally {
      setRenaming(false);
    }
  }

  async function handleConfirmDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await proto.remove(mount.id, deleteTarget.path, deleteTarget.isDir);
      onNotify('ok', `« ${deleteTarget.name} » supprimé ${proto.shortTarget}.`);
      setDeleteTarget(null);
      await load(curPath);
    } catch (err) {
      onApiError(err, `Suppression ${proto.label} impossible.`);
    } finally {
      setDeleting(false);
    }
  }

  async function openPreview(entry: RemoteEntry) {
    setPreviewEntry(entry);
    setPreviewText(null);
    if (remotePreviewKind(entry.name) === 'text') {
      setPreviewLoading(true);
      const reqId = ++previewReqIdRef.current;
      try {
        const txt = await proto.fetchText(mount.id, entry.path);
        if (reqId !== previewReqIdRef.current) return;
        setPreviewText(txt);
      } catch (err) {
        if (reqId !== previewReqIdRef.current) return;
        onApiError(err, 'Lecture du fichier texte impossible.');
      } finally {
        if (reqId === previewReqIdRef.current) setPreviewLoading(false);
      }
    }
  }

  async function openEditor(entry: RemoteEntry | null) {
    if (mount.readOnly) return;
    const reqId = ++editorReqIdRef.current;
    if (!entry) {
      setEditorState({ open: true, path: null, name: 'note.md' });
      setEditorContent('');
      setEditorLoading(false);
      return;
    }
    setEditorState({ open: true, path: entry.path, name: entry.name });
    setEditorContent('');
    setEditorLoading(true);
    try {
      const txt = await proto.fetchText(mount.id, entry.path);
      if (reqId !== editorReqIdRef.current) return;
      setEditorContent(txt);
    } catch (err) {
      if (reqId !== editorReqIdRef.current) return;
      onApiError(err, `Chargement du fichier ${proto.label} impossible.`);
      setEditorState({ open: false, path: null, name: '' });
    } finally {
      if (reqId === editorReqIdRef.current) setEditorLoading(false);
    }
  }

  async function handleSaveEditor(e: FormEvent) {
    e.preventDefault();
    setEditorSaving(true);
    try {
      const savedName = await proto.putText(mount.id, {
        existingPath: editorState.path,
        dir: curPath,
        name: editorState.name.trim() || 'note.md',
        content: editorContent,
      });
      onNotify(
        'ok',
        editorState.path
          ? `« ${savedName} » enregistré ${proto.shortTarget}.`
          : `Fichier « ${savedName} » créé ${proto.shortTarget}.`,
      );
      setEditorState({ open: false, path: null, name: '' });
      await load(curPath);
    } catch (err) {
      if (err instanceof ApiError) onNotify('err', err.message);
      else onApiError(err, `Enregistrement ${proto.label} impossible.`);
    } finally {
      setEditorSaving(false);
    }
  }

  function onDrop(e: DragEvent) {
    e.preventDefault();
    setDragging(false);
    if (e.dataTransfer.files && e.dataTransfer.files.length > 0) {
      void uploadFiles(e.dataTransfer.files);
    }
  }

  return (
    <div
      className="space-y-4"
      onDragOver={(e) => {
        if (!mount.readOnly && e.dataTransfer.types.includes('Files')) {
          e.preventDefault();
          setDragging(true);
        }
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={onDrop}
    >
      <input
        ref={fileInputRef}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files) {
            void uploadFiles(e.target.files);
            e.target.value = '';
          }
        }}
      />

      {dragging && (
        <div className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-black/80 backdrop-blur-sm">
          <div
            className={`cloud-panel flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed px-12 py-10 text-center ${proto.dropBorder}`}
          >
            <Upload className={`h-10 w-10 ${proto.iconColor}`} />
            <p className="text-base font-medium text-white">
              Déposez vos fichiers dans « {mount.name} »
            </p>
            <p className="text-xs text-slate-400">{proto.dropSubtitle}</p>
          </div>
        </div>
      )}

      {/* Outils + Fil d'Ariane */}
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative flex-1 sm:w-60 sm:flex-none">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
            <input
              type="search"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Filtrer ici…"
              className="cloud-panel w-full rounded-xl border py-2 pr-3 pl-8 text-xs text-slate-200 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div className="cloud-panel flex items-center rounded-xl border p-0.5">
            <button
              type="button"
              title="Vue liste"
              onClick={() => setViewMode('list')}
              className={`rounded-lg p-1.5 transition ${
                viewMode === 'list' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <List className="h-4 w-4" />
            </button>
            <button
              type="button"
              title="Vue grille"
              onClick={() => setViewMode('grid')}
              className={`rounded-lg p-1.5 transition ${
                viewMode === 'grid' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <LayoutGrid className="h-4 w-4" />
            </button>
          </div>

          <button
            type="button"
            title="Actualiser"
            onClick={() => void load(curPath)}
            className="cloud-panel rounded-xl border p-2 text-slate-400 transition hover:text-white"
          >
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
          </button>

          {!mount.readOnly && (
            <div className="flex flex-wrap items-center gap-2 sm:ml-auto">
              <button
                type="button"
                onClick={() => fileInputRef.current?.click()}
                className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
              >
                <Upload className="h-3.5 w-3.5" />
                <span>Importer</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  setNewFolderName('');
                  setShowNewFolder(true);
                }}
                className="cloud-panel flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FolderPlus className="h-3.5 w-3.5 text-sky-400" />
                <span>Dossier</span>
              </button>
              <button
                type="button"
                onClick={() => void openEditor(null)}
                className="cloud-panel flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800/70"
              >
                <FilePlus2 className="h-3.5 w-3.5 text-amber-400" />
                <span>Note</span>
              </button>
            </div>
          )}
        </div>

        <nav
          aria-label={`Fil d'Ariane ${proto.label}`}
          className="cloud-panel flex items-center gap-1 overflow-x-auto rounded-xl border px-2.5 py-1.5 text-xs"
        >
          <button
            type="button"
            onClick={() => navigateTo('')}
            className={`flex shrink-0 items-center gap-1.5 rounded-lg px-2 py-1 transition ${
              breadcrumbs.length === 0
                ? 'bg-slate-800/80 font-semibold text-white'
                : 'text-slate-300 hover:bg-slate-800/50 hover:text-white'
            }`}
          >
            <ProtoIcon className={`h-3.5 w-3.5 ${proto.iconColor}`} />
            <span>{mount.name}</span>
          </button>
          {mount.readOnly && (
            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-medium text-amber-300">
              <Lock className="h-3 w-3" /> Lecture seule
            </span>
          )}
          {breadcrumbs.map((b, idx) => {
            const isLast = idx === breadcrumbs.length - 1;
            return (
              <div key={b.path} className="flex shrink-0 items-center gap-1">
                <ChevronRight className="h-3.5 w-3.5 text-slate-600" />
                <button
                  type="button"
                  onClick={() => navigateTo(b.path)}
                  title={b.name}
                  className={`max-w-[200px] truncate rounded-lg px-2 py-1 transition ${
                    isLast
                      ? 'bg-slate-800/80 font-semibold text-white'
                      : 'text-slate-400 hover:bg-slate-800/50 hover:text-slate-200'
                  }`}
                >
                  {b.name}
                </button>
              </div>
            );
          })}
        </nav>
      </div>

      {uploadProgress && (
        <div className={`cloud-panel rounded-xl border px-4 py-2.5 text-xs ${proto.progressBorder}`}>
          <div className="mb-1 flex items-center justify-between">
            <span className="truncate font-medium text-slate-200">
              Envoi {proto.label} : {uploadProgress.name}
            </span>
            <span className={`font-mono ${proto.progressText}`}>{uploadProgress.pct}%</span>
          </div>
          <div className="cloud-progress h-1.5 w-full">
            <i
              className="cloud-progress-fill"
              style={{ width: `${uploadProgress.pct}%` }}
            />
          </div>
        </div>
      )}

      {loading ? (
        <div className="cloud-panel divide-y divide-slate-800/60 overflow-hidden rounded-2xl border">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="flex items-center gap-3.5 px-4 py-3.5">
              <div className="h-9 w-9 animate-pulse rounded-xl bg-slate-800/70" />
              <div className="flex-1 space-y-2">
                <div className="h-3 w-44 animate-pulse rounded bg-slate-800/70" />
                <div className="h-2.5 w-24 animate-pulse rounded bg-slate-800/50" />
              </div>
            </div>
          ))}
        </div>
      ) : filteredFolders.length === 0 && filteredFiles.length === 0 ? (
        <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
          <div className={`flex h-12 w-12 items-center justify-center rounded-2xl ${proto.emptyBg}`}>
            <ProtoIcon className="h-6 w-6" />
          </div>
          <div className="text-sm font-medium text-slate-200">
            {filter ? 'Aucun élément ne correspond au filtre' : proto.emptyFolderText}
          </div>
          {!mount.readOnly && !filter && (
            <p className="max-w-sm text-xs text-slate-400">
              Glissez-déposez des fichiers ici ou utilisez les boutons ci-dessus pour transférer{' '}
              {proto.shortTarget}.
            </p>
          )}
        </div>
      ) : viewMode === 'list' ? (
        <div className="cloud-panel overflow-hidden rounded-2xl border">
          <div className="divide-y divide-slate-800/60">
            {filteredFolders.map((folder) => (
              <div
                key={folder.path}
                className="cloud-row group flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/35"
              >
                <button
                  type="button"
                  onClick={() => navigateTo(folder.path)}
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
                    <div className="text-[11px] text-slate-500">
                      {proto.folderLabel}
                      {folder.modTime > 0 ? ` · ${formatDate(folder.modTime)}` : ''}
                    </div>
                  </div>
                </button>
                {!mount.readOnly && (
                  <div className="flex items-center gap-0.5 opacity-0 transition group-hover:opacity-100">
                    {proto.canRenameDir && (
                      <button
                        type="button"
                        title="Renommer"
                        onClick={() => {
                          setRenameTarget(folder);
                          setRenameVal(folder.name);
                        }}
                        className="rounded-lg p-2 text-slate-400 transition hover:bg-slate-700/60 hover:text-white"
                      >
                        <Pencil className="h-4 w-4" />
                      </button>
                    )}
                    <button
                      type="button"
                      title={`Supprimer le ${proto.folderLabel.toLowerCase()}`}
                      onClick={() => setDeleteTarget(folder)}
                      className="rounded-lg p-2 text-slate-400 transition hover:bg-rose-500/12 hover:text-rose-400"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                )}
              </div>
            ))}

            {filteredFiles.map((entry) => {
              const { Icon, color, bg } = remoteIconForName(entry.name);
              const canPreview = remotePreviewKind(entry.name) !== null;
              const canEdit = !mount.readOnly && remoteIsEditable(entry);
              return (
                <div
                  key={entry.path}
                  className="cloud-row group flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/35"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <div className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${bg}`}>
                      <Icon className={`h-4 w-4 ${color}`} />
                    </div>
                    <div className="min-w-0">
                      {canPreview ? (
                        <button
                          type="button"
                          onClick={() => void openPreview(entry)}
                          className="block max-w-full truncate text-left text-sm font-medium text-slate-100 transition hover:text-sky-300"
                        >
                          {entry.name}
                        </button>
                      ) : (
                        <div className="truncate text-sm font-medium text-slate-100">
                          {entry.name}
                        </div>
                      )}
                      <div className="flex items-center gap-2 text-[11px] text-slate-500">
                        <span>{formatBytes(entry.size)}</span>
                        {entry.modTime > 0 && (
                          <>
                            <span>·</span>
                            <span>{formatDate(entry.modTime)}</span>
                          </>
                        )}
                      </div>
                    </div>
                  </div>

                  <div className="flex items-center gap-0.5">
                    {canPreview && (
                      <button
                        type="button"
                        title="Aperçu"
                        onClick={() => void openPreview(entry)}
                        className="rounded-lg p-2 text-slate-400 transition hover:bg-sky-500/12 hover:text-sky-400"
                      >
                        <Eye className="h-4 w-4" />
                      </button>
                    )}
                    {canEdit && (
                      <button
                        type="button"
                        title="Éditer le texte"
                        onClick={() => void openEditor(entry)}
                        className="rounded-lg p-2 text-slate-400 transition hover:bg-amber-500/15 hover:text-amber-300"
                      >
                        <FilePenLine className="h-4 w-4" />
                      </button>
                    )}
                    <a
                      href={proto.downloadUrl(mount.id, entry.path)}
                      download={entry.name}
                      title="Télécharger"
                      className="rounded-lg p-2 text-slate-400 transition hover:bg-sky-500/12 hover:text-sky-400"
                    >
                      <Download className="h-4 w-4" />
                    </a>
                    {!mount.readOnly && (
                      <>
                        <button
                          type="button"
                          title="Renommer"
                          onClick={() => {
                            setRenameTarget(entry);
                            setRenameVal(entry.name);
                          }}
                          className="rounded-lg p-2 text-slate-400 transition hover:bg-slate-700/60 hover:text-white"
                        >
                          <Pencil className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          title={`Supprimer ${proto.shortTarget}`}
                          onClick={() => setDeleteTarget(entry)}
                          className="rounded-lg p-2 text-slate-400 transition hover:bg-rose-500/12 hover:text-rose-400"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5">
          {filteredFolders.map((folder) => (
            <div
              key={folder.path}
              className="cloud-panel group relative flex flex-col overflow-hidden rounded-2xl border transition hover:-translate-y-0.5 hover:border-slate-600/80"
            >
              {!mount.readOnly && (
                <button
                  type="button"
                  title="Supprimer"
                  onClick={() => setDeleteTarget(folder)}
                  className="absolute top-2 right-2 z-10 rounded-lg bg-slate-950/75 p-1 text-slate-300 opacity-0 backdrop-blur-xs transition group-hover:opacity-100 hover:text-rose-400"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              )}
              <button
                type="button"
                onClick={() => navigateTo(folder.path)}
                className="flex aspect-4/3 w-full items-center justify-center bg-slate-950/45"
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
                onClick={() => navigateTo(folder.path)}
                className="px-3 py-2.5 text-left"
              >
                <div className="truncate text-xs font-medium text-slate-100" title={folder.name}>
                  {folder.name}
                </div>
                <div className="text-[10px] text-slate-500">{proto.folderLabel}</div>
              </button>
            </div>
          ))}

          {filteredFiles.map((entry) => {
            const { Icon, color, bg } = remoteIconForName(entry.name);
            const kind = remotePreviewKind(entry.name);
            const isImg = kind === 'image';
            return (
              <div
                key={entry.path}
                className="cloud-panel group relative flex flex-col overflow-hidden rounded-2xl border transition hover:-translate-y-0.5 hover:border-slate-600/80"
              >
                <div className="absolute top-2 right-2 z-10 flex items-center gap-1 opacity-0 transition group-hover:opacity-100">
                  <a
                    href={proto.downloadUrl(mount.id, entry.path)}
                    download={entry.name}
                    title="Télécharger"
                    className="rounded-lg bg-slate-950/80 p-1 text-slate-200 hover:text-sky-400"
                  >
                    <Download className="h-3.5 w-3.5" />
                  </a>
                  {!mount.readOnly && (
                    <button
                      type="button"
                      title="Supprimer"
                      onClick={() => setDeleteTarget(entry)}
                      className="rounded-lg bg-slate-950/80 p-1 text-slate-200 hover:text-rose-400"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
                <button
                  type="button"
                  onClick={() => {
                    if (kind) void openPreview(entry);
                  }}
                  className={`flex aspect-4/3 w-full items-center justify-center overflow-hidden bg-slate-950/45 ${
                    kind ? 'cursor-pointer' : 'cursor-default'
                  }`}
                >
                  {isImg ? (
                    <img
                      src={proto.previewUrl(mount.id, entry.path)}
                      alt={entry.name}
                      loading="lazy"
                      className="h-full w-full object-cover transition duration-300 group-hover:scale-105"
                    />
                  ) : (
                    <div className={`flex h-16 w-16 items-center justify-center rounded-2xl ${bg}`}>
                      <Icon className={`h-8 w-8 ${color}`} />
                    </div>
                  )}
                </button>
                <div className="px-3 py-2.5">
                  <div className="truncate text-xs font-medium text-slate-100" title={entry.name}>
                    {entry.name}
                  </div>
                  <div className="text-[10px] text-slate-500">{formatBytes(entry.size)}</div>
                </div>
              </div>
            );
          })}
        </div>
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
            <h2 className="mb-3 text-base font-semibold text-white">Nouveau {proto.folderLabel.toLowerCase()}</h2>
            <input
              type="text"
              required
              autoFocus
              placeholder="Nom du dossier"
              value={newFolderName}
              onChange={(e) => setNewFolderName(e.target.value)}
              className="mb-4 w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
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
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {creatingFolder ? 'Création…' : 'Créer'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modale Renommer */}
      {renameTarget && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setRenameTarget(null);
          }}
        >
          <form
            onSubmit={handleRename}
            className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl"
          >
            <h2 className="mb-3 text-base font-semibold text-white">
              Renommer {proto.shortTarget}
            </h2>
            <input
              type="text"
              required
              autoFocus
              value={renameVal}
              onChange={(e) => setRenameVal(e.target.value)}
              className="mb-4 w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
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
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {renaming ? 'Renommage…' : 'Renommer'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modale Suppression définitive */}
      {deleteTarget && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setDeleteTarget(null);
          }}
        >
          <div className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl">
            <h2 className="mb-1.5 text-base font-semibold text-white">{proto.deleteTitle}</h2>
            <p className="mb-5 text-xs leading-relaxed text-slate-400">
              {deleteTarget.isDir
                ? `Le dossier « ${deleteTarget.name} » et tout son contenu seront supprimés immédiatement du stockage distant (sans corbeille).`
                : `Le fichier « ${deleteTarget.name} » sera supprimé immédiatement du stockage distant (sans corbeille).`}
            </p>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="button"
                disabled={deleting}
                onClick={() => void handleConfirmDelete()}
                className="rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-400 disabled:opacity-60"
              >
                {deleting ? 'Suppression…' : 'Supprimer'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Modale Aperçu */}
      {previewEntry && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm"
          onClick={(e) => {
            if (e.target === e.currentTarget) setPreviewEntry(null);
          }}
        >
          <div className="cloud-panel cloud-modal-in flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border shadow-2xl">
            <div className="flex items-center justify-between gap-3 border-b border-slate-800 px-4 py-3">
              <div className="min-w-0">
                <div className="truncate text-sm font-semibold text-white">{previewEntry.name}</div>
                <div className="text-[11px] text-slate-400">{formatBytes(previewEntry.size)}</div>
              </div>
              <div className="flex items-center gap-2">
                {!mount.readOnly && remoteIsEditable(previewEntry) && (
                  <button
                    type="button"
                    onClick={() => {
                      const e = previewEntry;
                      setPreviewEntry(null);
                      void openEditor(e);
                    }}
                    className="flex items-center gap-1.5 rounded-xl border border-amber-500/35 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-200 hover:bg-amber-500/20"
                  >
                    <FilePenLine className="h-3.5 w-3.5" />
                    <span>Éditer</span>
                  </button>
                )}
                <a
                  href={proto.downloadUrl(mount.id, previewEntry.path)}
                  download={previewEntry.name}
                  className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400"
                >
                  <Download className="h-3.5 w-3.5" />
                  <span>Télécharger</span>
                </a>
                <button
                  type="button"
                  onClick={() => setPreviewEntry(null)}
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>
            <div className="flex min-h-[300px] flex-1 items-center justify-center overflow-auto bg-slate-950/60 p-4">
              {remotePreviewKind(previewEntry.name) === 'image' && (
                <img
                  src={proto.previewUrl(mount.id, previewEntry.path)}
                  alt={previewEntry.name}
                  className="max-h-[75vh] max-w-full rounded-lg object-contain"
                />
              )}
              {remotePreviewKind(previewEntry.name) === 'video' && (
                <video
                  src={proto.previewUrl(mount.id, previewEntry.path)}
                  controls
                  className="max-h-[75vh] max-w-full rounded-lg"
                />
              )}
              {remotePreviewKind(previewEntry.name) === 'audio' && (
                <audio
                  src={proto.previewUrl(mount.id, previewEntry.path)}
                  controls
                  className="w-full max-w-md"
                />
              )}
              {remotePreviewKind(previewEntry.name) === 'pdf' && (
                <iframe
                  src={proto.previewUrl(mount.id, previewEntry.path)}
                  title={previewEntry.name}
                  className="h-[75vh] w-full rounded-lg bg-white"
                />
              )}
              {remotePreviewKind(previewEntry.name) === 'text' &&
                (previewLoading ? (
                  <div className="text-xs text-slate-400">Chargement…</div>
                ) : (
                  <pre className="h-[72vh] w-full overflow-auto rounded-xl border border-slate-800 bg-slate-950 p-4 font-mono text-xs leading-relaxed text-slate-200">
                    {previewText ?? ''}
                  </pre>
                ))}
            </div>
          </div>
        </div>
      )}

      {/* Modale Éditeur texte */}
      {editorState.open && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm"
          onClick={(e) => {
            if (e.target === e.currentTarget) setEditorState({ open: false, path: null, name: '' });
          }}
        >
          <form
            onSubmit={handleSaveEditor}
            className="cloud-panel cloud-modal-in flex h-[80vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border shadow-2xl"
          >
            <div className="flex items-center justify-between gap-3 border-b border-slate-800 px-4 py-3">
              {editorState.path ? (
                <div className="truncate text-sm font-semibold text-white">{editorState.name}</div>
              ) : (
                <input
                  type="text"
                  required
                  value={editorState.name}
                  onChange={(e) => setEditorState((s) => ({ ...s, name: e.target.value }))}
                  placeholder="Nom du fichier (ex. note.md)"
                  className="w-64 rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs font-medium text-white focus:border-sky-500 focus:outline-none"
                />
              )}
              <div className="flex items-center gap-2">
                <button
                  type="submit"
                  disabled={editorSaving || editorLoading}
                  className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60"
                >
                  <Save className="h-3.5 w-3.5" />
                  <span>{editorSaving ? 'Enregistrement…' : `Enregistrer ${proto.shortTarget}`}</span>
                </button>
                <button
                  type="button"
                  onClick={() => setEditorState({ open: false, path: null, name: '' })}
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>
            {editorLoading ? (
              <div className="flex flex-1 items-center justify-center text-xs text-slate-400">
                Chargement du contenu…
              </div>
            ) : (
              <textarea
                value={editorContent}
                onChange={(e) => setEditorContent(e.target.value)}
                spellCheck={false}
                placeholder="Saisissez votre texte ou Markdown…"
                className="flex-1 resize-none bg-slate-950/70 p-4 font-mono text-xs leading-relaxed text-slate-100 focus:outline-none"
              />
            )}
          </form>
        </div>
      )}
    </div>
  );
}
