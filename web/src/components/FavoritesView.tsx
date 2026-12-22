import { MouseEvent as ReactMouseEvent } from 'react';
import {
  Download,
  FilePenLine,
  Folder as FolderIcon,
  MoreHorizontal,
  Star,
} from 'lucide-react';
import {
  api,
  FileRecord,
  Folder,
  getPreviewKind,
  hasThumbnail,
  isEditableText,
  UserPreferences,
} from '../api/client';
import { formatBytes, formatDate } from '../utils/format';
import { getFolderIconStyle } from '../utils/theme';
import { FileIconBadge } from './FileIconBadge';

interface FavoritesViewProps {
  loading: boolean;
  starredCount: number;
  folders: Folder[];
  files: FileRecord[];
  paths: Record<string, string>;
  folderColorPref: UserPreferences['folderColor'];
  showPreviews: boolean;
  onOpenFolder: (folderId: string | null) => void;
  onPreviewFile: (file: FileRecord) => void;
  onEditFile: (file: FileRecord) => void;
  onToggleStar: (kind: 'file' | 'folder', id: string, currentlyStarred: boolean, name: string) => void;
  onOpenFolderMenu: (e: ReactMouseEvent, folder: Folder) => void;
  onOpenFileMenu: (e: ReactMouseEvent, file: FileRecord) => void;
}

export function FavoritesView({
  loading,
  starredCount,
  folders,
  files,
  paths,
  folderColorPref,
  showPreviews,
  onOpenFolder,
  onPreviewFile,
  onEditFile,
  onToggleStar,
  onOpenFolderMenu,
  onOpenFileMenu,
}: FavoritesViewProps) {
  return (
    <>
      <div className="flex flex-col justify-between gap-2 sm:flex-row sm:items-center">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400 ring-1 ring-inset ring-amber-400/20">
            <Star strokeWidth={1.8} className="h-4.5 w-4.5 fill-amber-400/25" />
          </div>
          <div>
            <h1 className="text-base font-semibold text-white">Favoris</h1>
            <p className="text-xs text-slate-400">
              {starredCount === 0
                ? 'Épinglez vos fichiers et dossiers importants pour les retrouver en un clic.'
                : `${starredCount} élément${starredCount > 1 ? 's' : ''} épinglé${starredCount > 1 ? 's' : ''}`}
            </p>
          </div>
        </div>
      </div>

      <div className="cloud-panel overflow-hidden rounded-2xl border">
        {loading ? (
          <div className="divide-y divide-slate-800/60">
            {Array.from({ length: 3 }).map((_, i) => (
              <div key={i} className="flex items-center gap-3.5 px-4 py-3.5">
                <div className="h-9 w-9 animate-pulse rounded-xl bg-slate-800/70" />
                <div className="flex-1 space-y-2">
                  <div className="h-3 w-44 animate-pulse rounded bg-slate-800/70" />
                  <div className="h-2.5 w-28 animate-pulse rounded bg-slate-800/50" />
                </div>
              </div>
            ))}
          </div>
        ) : folders.length === 0 && files.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-amber-500/12 text-amber-400">
              <Star className="h-6 w-6" />
            </div>
            <div className="text-sm font-medium text-slate-200">Aucun favori pour le moment</div>
            <p className="max-w-sm text-xs text-slate-400">
              Cliquez sur l&apos;étoile d&apos;un fichier ou d&apos;un dossier (ou via clic droit)
              pour l&apos;épingler ici.
            </p>
          </div>
        ) : (
          <div className="divide-y divide-slate-800/60">
            {folders.map((folder) => {
              const folderStyle = getFolderIconStyle(folder.color, folderColorPref);
              const parentPath = folder.parentId ? paths[folder.parentId] : null;
              return (
                <div
                  key={folder.id}
                  onContextMenu={(e) => onOpenFolderMenu(e, folder)}
                  className="cloud-row group flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/35"
                >
                  <button
                    type="button"
                    onClick={() => onOpenFolder(folder.id)}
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
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      title="Retirer des favoris"
                      onClick={() => onToggleStar('folder', folder.id, true, folder.name)}
                      className="rounded-lg bg-amber-500/12 p-2 text-amber-400 ring-1 ring-inset ring-amber-400/20 transition hover:bg-amber-500/20"
                    >
                      <Star strokeWidth={1.8} className="h-4 w-4 fill-amber-400/30" />
                    </button>
                    <button
                      type="button"
                      title="Plus d'actions"
                      onClick={(e) => onOpenFolderMenu(e, folder)}
                      className="rounded-lg p-2 text-slate-500 transition hover:bg-slate-800/80 hover:text-slate-200"
                    >
                      <MoreHorizontal className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              );
            })}

            {files.map((file) => {
              const canPreview = getPreviewKind(file) !== null;
              const canEdit = isEditableText(file);
              const locPath = file.folderId ? paths[file.folderId] : null;
              return (
                <div
                  key={file.id}
                  onContextMenu={(e) => onOpenFileMenu(e, file)}
                  className="cloud-row group flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/35"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    {showPreviews && hasThumbnail(file) ? (
                      <button
                        type="button"
                        onClick={() => onPreviewFile(file)}
                        className="h-9 w-9 shrink-0 overflow-hidden rounded-xl border border-slate-700/60 bg-slate-950 transition group-hover:scale-105"
                      >
                        <img
                          src={api.thumbUrl(file.id)}
                          alt=""
                          loading="lazy"
                          className="h-full w-full object-cover"
                        />
                      </button>
                    ) : (
                      <FileIconBadge mimeType={file.mimeType} />
                    )}
                    <div className="min-w-0">
                      {canPreview ? (
                        <button
                          type="button"
                          onClick={() => onPreviewFile(file)}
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
                              onClick={() => onOpenFolder(file.folderId)}
                              className="truncate text-sky-400/80 hover:underline"
                            >
                              {locPath}
                            </button>
                          </>
                        )}
                        <span>·</span>
                        <span>{formatDate(file.createdAt)}</span>
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-0.5">
                    <button
                      type="button"
                      title="Retirer des favoris"
                      onClick={() => onToggleStar('file', file.id, true, file.name)}
                      className="rounded-lg bg-amber-500/12 p-2 text-amber-400 ring-1 ring-inset ring-amber-400/20 transition hover:bg-amber-500/20"
                    >
                      <Star strokeWidth={1.8} className="h-4 w-4 fill-amber-400/30" />
                    </button>
                    {canEdit && (
                      <button
                        type="button"
                        title="Éditer le texte"
                        onClick={() => onEditFile(file)}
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
                      title="Plus d'actions"
                      onClick={(e) => onOpenFileMenu(e, file)}
                      className="rounded-lg p-2 text-slate-500 transition hover:bg-slate-800/80 hover:text-slate-200"
                    >
                      <MoreHorizontal className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </>
  );
}
