import { FormEvent, useCallback, useEffect, useState } from 'react';
import { Check, Download, History, Plus, RotateCcw, Tag, Trash2, X } from 'lucide-react';
import { api, FileRecord, FileTag, FileVersion, TagColor } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';

export const TAG_COLORS: Array<{ id: TagColor; label: string; bg: string; text: string; ring: string; dot: string }> = [
  { id: 'sky', label: 'Bleu', bg: 'bg-sky-500/15', text: 'text-sky-300', ring: 'ring-sky-400/30', dot: 'bg-sky-400' },
  { id: 'emerald', label: 'Vert', bg: 'bg-emerald-500/15', text: 'text-emerald-300', ring: 'ring-emerald-400/30', dot: 'bg-emerald-400' },
  { id: 'amber', label: 'Ambre', bg: 'bg-amber-500/15', text: 'text-amber-300', ring: 'ring-amber-400/30', dot: 'bg-amber-400' },
  { id: 'rose', label: 'Corail', bg: 'bg-rose-500/15', text: 'text-rose-300', ring: 'ring-rose-400/30', dot: 'bg-rose-400' },
  { id: 'violet', label: 'Violet', bg: 'bg-violet-500/15', text: 'text-violet-300', ring: 'ring-violet-400/30', dot: 'bg-violet-400' },
  { id: 'cyan', label: 'Cyan', bg: 'bg-cyan-500/15', text: 'text-cyan-300', ring: 'ring-cyan-400/30', dot: 'bg-cyan-400' },
  { id: 'indigo', label: 'Indigo', bg: 'bg-indigo-500/15', text: 'text-indigo-300', ring: 'ring-indigo-400/30', dot: 'bg-indigo-400' },
  { id: 'slate', label: 'Gris', bg: 'bg-slate-500/20', text: 'text-slate-300', ring: 'ring-slate-400/30', dot: 'bg-slate-400' },
];

export function tagColorStyle(color: TagColor) {
  return TAG_COLORS.find((c) => c.id === color) || TAG_COLORS[0];
}

/* ---------- Modale Historique des versions ---------- */

interface FileVersionsModalProps {
  file: FileRecord;
  onRestored: (updated: FileRecord) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
  onClose: () => void;
}

export function FileVersionsModal({
  file,
  onRestored,
  onNotify,
  onApiError,
  onClose,
}: FileVersionsModalProps) {
  const [versions, setVersions] = useState<FileVersion[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listFileVersions(file.id);
      setVersions(res.versions ?? []);
    } catch (err) {
      onApiError(err, "Chargement de l'historique impossible.");
    } finally {
      setLoading(false);
    }
  }, [file.id, onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleRestore(verId: string) {
    setBusyId(verId);
    try {
      const updated = await api.restoreFileVersion(file.id, verId);
      onNotify('ok', `Version précédente restaurée pour « ${file.name} ».`);
      onRestored(updated);
      await load();
    } catch (err) {
      onApiError(err, 'Restauration impossible.');
    } finally {
      setBusyId(null);
    }
  }

  async function handleDelete(verId: string) {
    setBusyId(verId);
    try {
      await api.deleteFileVersion(file.id, verId);
      setVersions((prev) => prev.filter((v) => v.id !== verId));
      onNotify('ok', 'Version supprimée.');
    } catch (err) {
      onApiError(err, 'Suppression impossible.');
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="cloud-panel w-full max-w-lg overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
              <History className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <h2 className="truncate text-sm font-semibold text-white">Historique des versions</h2>
              <p className="truncate text-[11px] text-slate-400">{file.name}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-[60vh] overflow-y-auto p-5">
          {loading ? (
            <div className="py-8 text-center text-xs text-slate-400">Chargement…</div>
          ) : versions.length === 0 ? (
            <div className="py-8 text-center">
              <p className="text-xs font-medium text-slate-300">Aucune version antérieure enregistrée</p>
              <p className="mt-1 text-[11px] text-slate-500">
                Les anciennes versions sont archivées automatiquement à chaque modification (jusqu&apos;à
                10 versions par fichier).
              </p>
            </div>
          ) : (
            <div className="space-y-2">
              {versions.map((v, idx) => (
                <div
                  key={v.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/60 px-3.5 py-2.5"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2 text-xs font-medium text-slate-200">
                      <span>Version #{versions.length - idx}</span>
                      <span className="text-[11px] text-slate-400">· {formatBytes(v.size)}</span>
                    </div>
                    <div className="text-[10px] text-slate-500">
                      {formatDate(v.createdAt)} · <span className="font-mono">{v.sha256.slice(0, 10)}</span>
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={busyId === v.id}
                      onClick={() => void handleRestore(v.id)}
                      className="flex items-center gap-1 rounded-lg bg-sky-500/15 px-2.5 py-1.5 text-[11px] font-medium text-sky-300 hover:bg-sky-500/25 disabled:opacity-50"
                    >
                      <RotateCcw className="h-3 w-3" />
                      <span>Restaurer</span>
                    </button>
                    <a
                      href={api.downloadFileVersionUrl(file.id, v.id)}
                      title="Télécharger cette version"
                      className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
                    >
                      <Download className="h-3.5 w-3.5" />
                    </a>
                    <button
                      type="button"
                      disabled={busyId === v.id}
                      onClick={() => void handleDelete(v.id)}
                      title="Supprimer cette version"
                      className="rounded-lg p-1.5 text-slate-500 hover:bg-rose-500/15 hover:text-rose-400 disabled:opacity-50"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

/* ---------- Modale Tags colorés ---------- */

interface FileTagsModalProps {
  file: FileRecord;
  allTags: FileTag[];
  assignedTagIds: string[];
  onUpdated: (tags: FileTag[], nextFileTagIds: string[]) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
  onClose: () => void;
}

export function FileTagsModal({
  file,
  allTags,
  assignedTagIds,
  onUpdated,
  onNotify,
  onApiError,
  onClose,
}: FileTagsModalProps) {
  const [tags, setTags] = useState<FileTag[]>(allTags);
  const [selected, setSelected] = useState<Set<string>>(() => new Set(assignedTagIds));
  const [newName, setNewName] = useState('');
  const [newColor, setNewColor] = useState<TagColor>('sky');
  const [busy, setBusy] = useState(false);

  async function toggleTag(tagId: string) {
    const next = new Set(selected);
    if (next.has(tagId)) next.delete(tagId);
    else next.add(tagId);
    setSelected(next);
    const arr = Array.from(next);
    try {
      await api.setFileTags(file.id, arr);
      onUpdated(tags, arr);
    } catch (err) {
      onApiError(err, 'Mise à jour des tags impossible.');
    }
  }

  async function handleCreateTag(e: FormEvent) {
    e.preventDefault();
    const trimmed = newName.trim();
    if (!trimmed) return;
    setBusy(true);
    try {
      const created = await api.createTag(trimmed, newColor);
      const nextTags = [...tags, created].sort((a, b) => a.name.localeCompare(b.name, 'fr'));
      const nextSel = new Set(selected);
      nextSel.add(created.id);
      const arr = Array.from(nextSel);
      await api.setFileTags(file.id, arr);
      setTags(nextTags);
      setSelected(nextSel);
      setNewName('');
      onUpdated(nextTags, arr);
      onNotify('ok', `Tag « ${created.name} » créé et appliqué.`);
    } catch (err) {
      onApiError(err, 'Création du tag impossible.');
    } finally {
      setBusy(false);
    }
  }

  async function handleDeleteTag(tag: FileTag) {
    try {
      await api.deleteTag(tag.id);
      const nextTags = tags.filter((t) => t.id !== tag.id);
      const nextSel = new Set(selected);
      nextSel.delete(tag.id);
      setTags(nextTags);
      setSelected(nextSel);
      onUpdated(nextTags, Array.from(nextSel));
      onNotify('ok', `Tag « ${tag.name} » supprimé.`);
    } catch (err) {
      onApiError(err, 'Suppression du tag impossible.');
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="cloud-panel w-full max-w-md overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-violet-500/15 text-violet-400">
              <Tag className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <h2 className="truncate text-sm font-semibold text-white">Tags du fichier</h2>
              <p className="truncate text-[11px] text-slate-400">{file.name}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          {tags.length > 0 ? (
            <div className="flex flex-wrap gap-2">
              {tags.map((t) => {
                const st = tagColorStyle(t.color);
                const active = selected.has(t.id);
                return (
                  <div
                    key={t.id}
                    className={`inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-medium ring-1 ring-inset transition ${
                      active
                        ? `${st.bg} ${st.text} ${st.ring}`
                        : 'bg-slate-950/60 text-slate-400 ring-slate-700/80 hover:text-slate-200'
                    }`}
                  >
                    <button
                      type="button"
                      onClick={() => void toggleTag(t.id)}
                      className="flex items-center gap-1.5"
                    >
                      <span className={`h-2 w-2 rounded-full ${st.dot}`} />
                      <span>{t.name}</span>
                      {active && <Check className="h-3 w-3" />}
                    </button>
                    <button
                      type="button"
                      title="Supprimer ce tag"
                      onClick={() => void handleDeleteTag(t)}
                      className="ml-0.5 rounded-full p-0.5 text-slate-500 hover:text-rose-400"
                    >
                      <X className="h-2.5 w-2.5" />
                    </button>
                  </div>
                );
              })}
            </div>
          ) : (
            <p className="text-xs text-slate-400">
              Créez votre premier tag coloré ci-dessous pour classer vos fichiers.
            </p>
          )}

          <form onSubmit={handleCreateTag} className="space-y-3 border-t border-slate-800 pt-4">
            <div className="flex gap-2">
              <input
                type="text"
                maxLength={32}
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="Nouveau tag (ex. Factures, Urgent…)"
                className="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              />
              <button
                type="submit"
                disabled={busy || !newName.trim()}
                className="flex items-center gap-1 rounded-xl bg-sky-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
              >
                <Plus className="h-3.5 w-3.5" />
                <span>Créer</span>
              </button>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {TAG_COLORS.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  title={c.label}
                  onClick={() => setNewColor(c.id)}
                  className={`flex h-6 w-6 items-center justify-center rounded-full ${c.dot} transition ${
                    newColor === c.id ? 'ring-2 ring-white ring-offset-2 ring-offset-slate-900' : 'opacity-70 hover:opacity-100'
                  }`}
                >
                  {newColor === c.id && <Check className="h-3 w-3 text-slate-950" />}
                </button>
              ))}
            </div>
          </form>
        </div>
      </div>
    </div>
  );
}
