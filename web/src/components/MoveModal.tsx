import { useEffect, useMemo, useState } from 'react';
import { Folder as FolderIcon, Home } from 'lucide-react';
import { api, Folder } from '../api/client';

interface MoveModalProps {
  itemKind: 'file' | 'folder' | 'batch';
  itemId: string;
  itemName: string;
  currentParentId: string | null;
  forbiddenFolderIds?: string[];
  onMove: (targetFolderId: string | null) => Promise<void>;
  onClose: () => void;
}

interface TreeRow {
  folder: Folder;
  depth: number;
  disabled: boolean;
}

export function MoveModal({
  itemKind,
  itemId,
  itemName,
  currentParentId,
  forbiddenFolderIds,
  onMove,
  onClose,
}: MoveModalProps) {
  const [folders, setFolders] = useState<Folder[]>([]);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<string | null>(currentParentId);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    api
      .listAllFolders()
      .then((res) => setFolders(res.folders ?? []))
      .finally(() => setLoading(false));
  }, []);

  const rows = useMemo<TreeRow[]>(() => {
    const childrenMap = new Map<string | null, Folder[]>();
    for (const f of folders) {
      const key = f.parentId ?? null;
      const arr = childrenMap.get(key) ?? [];
      arr.push(f);
      childrenMap.set(key, arr);
    }

    // Calcule l'ensemble des dossiers interdits (dossiers déplacés + tous leurs descendants)
    const forbidden = new Set<string>();
    const rootsToBlock: string[] = [];
    if (itemKind === 'folder' && itemId) rootsToBlock.push(itemId);
    if (forbiddenFolderIds) rootsToBlock.push(...forbiddenFolderIds);
    if (rootsToBlock.length > 0) {
      const stack = [...rootsToBlock];
      while (stack.length > 0) {
        const cur = stack.pop()!;
        forbidden.add(cur);
        for (const child of childrenMap.get(cur) ?? []) {
          stack.push(child.id);
        }
      }
    }

    const result: TreeRow[] = [];
    function walk(parentId: string | null, depth: number) {
      const children = (childrenMap.get(parentId) ?? []).sort((a, b) =>
        a.name.localeCompare(b.name, 'fr', { sensitivity: 'base' }),
      );
      for (const f of children) {
        result.push({ folder: f, depth, disabled: forbidden.has(f.id) });
        walk(f.id, depth + 1);
      }
    }
    walk(null, 0);
    return result;
  }, [folders, itemId, itemKind, forbiddenFolderIds]);

  async function handleConfirm() {
    setSubmitting(true);
    try {
      await onMove(selected);
      onClose();
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-slate-950/75 px-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="cloud-panel cloud-modal-in flex max-h-[80vh] w-full max-w-md flex-col rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
        <h2 className="mb-1 text-base font-semibold text-white">Déplacer</h2>
        <p className="mb-4 truncate text-xs text-slate-400">
          Destination pour <span className="font-medium text-slate-200">{itemName}</span>
        </p>

        <div className="mb-5 flex-1 space-y-1 overflow-auto rounded-xl border border-slate-800 bg-slate-950 p-2">
          <button
            type="button"
            onClick={() => setSelected(null)}
            className={`flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium transition ${
              selected === null
                ? 'bg-sky-500/20 text-sky-300 ring-1 ring-sky-500/40'
                : 'text-slate-300 hover:bg-slate-900'
            }`}
          >
            <Home className="h-4 w-4 shrink-0" />
            <span>Racine</span>
          </button>

          {loading ? (
            <div className="py-6 text-center text-xs text-slate-500">Chargement…</div>
          ) : (
            rows.map(({ folder, depth, disabled }) => (
              <button
                key={folder.id}
                type="button"
                disabled={disabled}
                onClick={() => setSelected(folder.id)}
                style={{ paddingLeft: `${12 + (depth + 1) * 16}px` }}
                className={`flex w-full items-center gap-2 rounded-lg py-2 pr-2.5 text-left text-xs transition ${
                  disabled
                    ? 'cursor-not-allowed text-slate-600'
                    : selected === folder.id
                      ? 'bg-sky-500/20 font-medium text-sky-300 ring-1 ring-sky-500/40'
                      : 'text-slate-300 hover:bg-slate-900'
                }`}
              >
                <FolderIcon className="h-4 w-4 shrink-0 text-sky-400/80" />
                <span className="truncate">{folder.name}</span>
              </button>
            ))
          )}
        </div>

        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
          >
            Annuler
          </button>
          <button
            type="button"
            disabled={submitting || selected === currentParentId}
            onClick={handleConfirm}
            className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:cursor-not-allowed disabled:opacity-50"
          >
            {submitting ? 'Déplacement…' : 'Déplacer ici'}
          </button>
        </div>
      </div>
    </div>
  );
}
