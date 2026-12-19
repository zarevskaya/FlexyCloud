import { Folder as FolderIcon, RotateCcw, Trash2 } from 'lucide-react';
import { FileRecord, Folder } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';
import { FileIconBadge } from './FileIconBadge';

interface TrashViewProps {
  loading: boolean;
  trashCount: number;
  trashBytes: number;
  folders: Folder[];
  files: FileRecord[];
  onEmptyTrash: () => void;
  onRestore: (kind: 'file' | 'folder', id: string, name: string) => void;
  onPurge: (kind: 'file' | 'folder', id: string, name: string) => void;
}

export function TrashView({
  loading,
  trashCount,
  trashBytes,
  folders,
  files,
  onEmptyTrash,
  onRestore,
  onPurge,
}: TrashViewProps) {
  return (
    <>
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div>
          <h1 className="text-base font-semibold text-white">Corbeille</h1>
          <p className="text-xs text-slate-400">
            {trashCount === 0
              ? 'Aucun élément dans la corbeille.'
              : `${trashCount} élément${trashCount > 1 ? 's' : ''} · ${formatBytes(trashBytes)} récupérables`}
          </p>
        </div>
        {trashCount > 0 && (
          <button
            type="button"
            onClick={onEmptyTrash}
            className="flex items-center gap-1.5 self-start rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2 text-xs font-medium text-rose-300 transition hover:bg-rose-500/20 sm:self-auto"
          >
            <Trash2 className="h-4 w-4" />
            <span>Vider la corbeille</span>
          </button>
        )}
      </div>

      <div className="cloud-panel overflow-hidden rounded-2xl border">
        {loading ? (
          <div className="divide-y divide-slate-800/60">
            {Array.from({ length: 3 }).map((_, i) => (
              <div key={i} className="flex items-center gap-3.5 px-4 py-3.5">
                <div className="h-9 w-9 animate-pulse rounded-xl bg-slate-800/70" />
                <div className="flex-1 space-y-2">
                  <div className="h-3 w-40 animate-pulse rounded bg-slate-800/70" />
                  <div className="h-2.5 w-24 animate-pulse rounded bg-slate-800/50" />
                </div>
              </div>
            ))}
          </div>
        ) : folders.length === 0 && files.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
              <Trash2 className="h-6 w-6" />
            </div>
            <div className="text-sm font-medium text-slate-200">La corbeille est vide</div>
            <p className="max-w-sm text-xs text-slate-400">
              Les fichiers et dossiers supprimés restent ici jusqu&apos;à leur suppression
              définitive.
            </p>
          </div>
        ) : (
          <div className="divide-y divide-slate-800/60">
            {folders.map((folder) => (
              <div
                key={folder.id}
                className="cloud-row flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/35"
              >
                <div className="flex min-w-0 flex-1 items-center gap-3">
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-slate-800/60 text-slate-500">
                    <FolderIcon className="h-4 w-4" />
                  </div>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-slate-200">{folder.name}</div>
                    <div className="text-[11px] text-slate-500">
                      Dossier · Supprimé le {formatDate(folder.deletedAt ?? folder.createdAt)}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => onRestore('folder', folder.id, folder.name)}
                    className="flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900/80 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800"
                  >
                    <RotateCcw className="h-3.5 w-3.5 text-sky-400" />
                    <span>Restaurer</span>
                  </button>
                  <button
                    type="button"
                    title="Supprimer définitivement"
                    onClick={() => onPurge('folder', folder.id, folder.name)}
                    className="rounded-lg p-2 text-slate-500 transition hover:bg-rose-500/10 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            ))}

            {files.map((file) => (
              <div
                key={file.id}
                className="cloud-row flex items-center justify-between gap-3 px-4 py-3 transition hover:bg-slate-800/35"
              >
                <div className="flex min-w-0 flex-1 items-center gap-3">
                  <FileIconBadge mimeType={file.mimeType} />
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-slate-200">{file.name}</div>
                    <div className="text-[11px] text-slate-500">
                      {formatBytes(file.size)} · Supprimé le{' '}
                      {formatDate(file.deletedAt ?? file.createdAt)}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => onRestore('file', file.id, file.name)}
                    className="flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900/80 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800"
                  >
                    <RotateCcw className="h-3.5 w-3.5 text-sky-400" />
                    <span>Restaurer</span>
                  </button>
                  <button
                    type="button"
                    title="Supprimer définitivement"
                    onClick={() => onPurge('file', file.id, file.name)}
                    className="rounded-lg p-2 text-slate-500 transition hover:bg-rose-500/10 hover:text-rose-400"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </>
  );
}
