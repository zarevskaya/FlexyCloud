import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ArrowLeft,
  ChevronRight,
  Download,
  File as FileIcon,
  Folder as FolderIcon,
  Upload,
  Users,
} from 'lucide-react';
import { api, FileRecord, Folder, UserShareRecord } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';

interface SharedWithMeViewProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function SharedWithMeView({ onNotify, onApiError }: SharedWithMeViewProps) {
  const [shares, setShares] = useState<UserShareRecord[]>([]);
  const [loading, setLoading] = useState(true);

  // Navigation à l'intérieur d'un dossier partagé
  const [activeShare, setActiveShare] = useState<UserShareRecord | null>(null);
  const [currentFolderId, setCurrentFolderId] = useState<string | null>(null);
  const [breadcrumbs, setBreadcrumbs] = useState<Folder[]>([]);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [files, setFiles] = useState<FileRecord[]>([]);
  const [folderLoading, setFolderLoading] = useState(false);
  const [uploading, setUploading] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const loadRoot = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listSharedWithMe();
      setShares(res.shares ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des partages reçus impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void loadRoot();
  }, [loadRoot]);

  const openFolder = useCallback(
    async (share: UserShareRecord, folderId?: string | null) => {
      setFolderLoading(true);
      try {
        const res = await api.listSharedFolder(share.id, folderId);
        setActiveShare(res.share);
        setCurrentFolderId(res.folderId);
        setBreadcrumbs(res.breadcrumbs ?? []);
        setFolders(res.folders ?? []);
        setFiles(res.files ?? []);
      } catch (err) {
        onApiError(err, 'Ouverture du dossier partagé impossible.');
      } finally {
        setFolderLoading(false);
      }
    },
    [onApiError],
  );

  async function handleUpload(fileList: FileList | null) {
    if (!fileList?.length || !activeShare) return;
    setUploading(true);
    try {
      for (const f of Array.from(fileList)) {
        await api.uploadToSharedFolder(activeShare.id, f, currentFolderId);
      }
      onNotify('ok', `${fileList.length} fichier(s) déposé(s) dans le dossier partagé.`);
      await openFolder(activeShare, currentFolderId);
    } catch (err) {
      onApiError(err, "Échec de l'envoi dans le dossier partagé.");
    } finally {
      setUploading(false);
    }
  }

  if (activeShare) {
    return (
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={() => setActiveShare(null)}
              className="rounded-xl border border-slate-800 bg-slate-900/70 p-2 text-slate-300 hover:bg-slate-800"
            >
              <ArrowLeft className="h-4 w-4" />
            </button>
            <div>
              <div className="flex flex-wrap items-center gap-1 text-sm font-semibold text-white">
                {breadcrumbs.map((b, idx) => (
                  <span key={b.id} className="inline-flex items-center gap-1">
                    {idx > 0 && <ChevronRight className="h-3.5 w-3.5 text-slate-500" />}
                    <button
                      type="button"
                      onClick={() => void openFolder(activeShare, b.id)}
                      className="hover:text-sky-300"
                    >
                      {b.name}
                    </button>
                  </span>
                ))}
              </div>
              <p className="text-xs text-slate-400">
                Partagé par <strong className="text-slate-200">{activeShare.ownerUsername}</strong> ·{' '}
                {activeShare.permission === 'write' ? 'Lecture & écriture' : 'Lecture seule'}
              </p>
            </div>
          </div>

          {activeShare.permission === 'write' && (
            <div>
              <input
                ref={fileInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  void handleUpload(e.target.files);
                  e.target.value = '';
                }}
              />
              <button
                type="button"
                disabled={uploading}
                onClick={() => fileInputRef.current?.click()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-50"
              >
                <Upload className="h-3.5 w-3.5" />
                <span>{uploading ? 'Envoi…' : 'Déposer des fichiers'}</span>
              </button>
            </div>
          )}
        </div>

        <div className="cloud-panel overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/50">
          {folderLoading ? (
            <div className="py-16 text-center text-sm text-slate-400">Chargement…</div>
          ) : folders.length === 0 && files.length === 0 ? (
            <div className="py-16 text-center text-sm text-slate-400">Ce dossier est vide.</div>
          ) : (
            <div className="divide-y divide-slate-800/70">
              {folders.map((fo) => (
                <button
                  key={fo.id}
                  type="button"
                  onClick={() => void openFolder(activeShare, fo.id)}
                  className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition hover:bg-slate-800/40"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <FolderIcon className="h-5 w-5 shrink-0 fill-sky-500/20 text-sky-400" />
                    <span className="truncate text-sm font-medium text-slate-100">{fo.name}</span>
                  </div>
                  <ChevronRight className="h-4 w-4 text-slate-500" />
                </button>
              ))}
              {files.map((fi) => (
                <div
                  key={fi.id}
                  className="flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/40"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <FileIcon className="h-5 w-5 shrink-0 text-sky-400" />
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium text-slate-100">{fi.name}</div>
                      <div className="text-[11px] text-slate-500">
                        {formatBytes(fi.size)} · {formatDate(fi.createdAt)}
                      </div>
                    </div>
                  </div>
                  <a
                    href={api.sharedDownloadUrl(activeShare.id, fi.id)}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                  >
                    <Download className="h-3.5 w-3.5 text-sky-400" />
                    <span>Télécharger</span>
                  </a>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-base font-semibold text-white">Partagés avec moi</h1>
        <p className="text-xs text-slate-400">
          Dossiers et fichiers partagés avec vous par d&apos;autres utilisateurs FlexyCloud.
        </p>
      </div>

      <div className="cloud-panel overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/50">
        {loading ? (
          <div className="py-16 text-center text-sm text-slate-400">Chargement…</div>
        ) : shares.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
              <Users className="h-6 w-6" />
            </div>
            <div className="text-sm font-medium text-slate-200">Aucun partage reçu</div>
            <p className="max-w-sm text-xs text-slate-400">
              Lorsqu&apos;un autre utilisateur partagera un fichier ou un dossier avec vous, il
              apparaîtra ici automatiquement.
            </p>
          </div>
        ) : (
          <div className="divide-y divide-slate-800/70">
            {shares.map((s) => (
              <div
                key={s.id}
                className="flex flex-col justify-between gap-3 px-4 py-3.5 transition hover:bg-slate-800/40 sm:flex-row sm:items-center"
              >
                <div className="flex min-w-0 items-center gap-3">
                  {s.kind === 'folder' ? (
                    <FolderIcon className="h-5 w-5 shrink-0 fill-sky-500/20 text-sky-400" />
                  ) : (
                    <FileIcon className="h-5 w-5 shrink-0 text-sky-400" />
                  )}
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-sm font-medium text-slate-100">
                        {s.itemName}
                      </span>
                      <span
                        className={`rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                          s.permission === 'write'
                            ? 'bg-emerald-500/15 text-emerald-300'
                            : 'bg-slate-800 text-slate-300'
                        }`}
                      >
                        {s.permission === 'write' ? 'Lecture & écriture' : 'Lecture seule'}
                      </span>
                    </div>
                    <div className="text-[11px] text-slate-500">
                      Par <strong className="text-slate-300">{s.ownerUsername}</strong> ·{' '}
                      {formatDate(s.createdAt)}
                    </div>
                  </div>
                </div>

                <div className="self-end sm:self-auto">
                  {s.kind === 'folder' ? (
                    <button
                      type="button"
                      onClick={() => void openFolder(s)}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                    >
                      <span>Ouvrir</span>
                      <ChevronRight className="h-3.5 w-3.5 text-sky-400" />
                    </button>
                  ) : (
                    <a
                      href={api.sharedDownloadUrl(s.id)}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                    >
                      <Download className="h-3.5 w-3.5 text-sky-400" />
                      <span>Télécharger</span>
                    </a>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
