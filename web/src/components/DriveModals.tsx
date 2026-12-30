import { FormEvent } from 'react';
import { Archive, CheckSquare, FolderInput, Square, Trash2, X } from 'lucide-react';
import { FOLDER_COLOR_OPTIONS } from '../utils/theme';

interface FolderColorPickerProps {
  label: string;
  value: string;
  onChange: (color: string) => void;
}

export function FolderColorPicker({ label, value, onChange }: FolderColorPickerProps) {
  return (
    <div className="mb-5">
      <div className="mb-2 text-[11px] font-medium text-slate-400">{label}</div>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={() => onChange('')}
          className={`rounded-lg border px-2 py-1 text-[11px] transition ${
            value === ''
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
            onClick={() => onChange(c.id)}
            className={`h-6 w-6 rounded-full transition ${
              value === c.id
                ? 'ring-2 ring-slate-100 ring-offset-2 ring-offset-slate-900'
                : 'opacity-80 hover:opacity-100'
            }`}
            style={{ backgroundColor: c.stroke }}
          />
        ))}
      </div>
    </div>
  );
}

interface NewFolderModalProps {
  name: string;
  color: string;
  creating: boolean;
  onNameChange: (v: string) => void;
  onColorChange: (v: string) => void;
  onSubmit: (e: FormEvent) => void;
  onClose: () => void;
}

export function NewFolderModal({
  name,
  color,
  creating,
  onNameChange,
  onColorChange,
  onSubmit,
  onClose,
}: NewFolderModalProps) {
  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <form
        onSubmit={onSubmit}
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
          value={name}
          onChange={(e) => onNameChange(e.target.value)}
          className="mb-4 w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
        />
        <FolderColorPicker label="Couleur (optionnelle)" value={color} onChange={onColorChange} />
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
          >
            Annuler
          </button>
          <button
            type="submit"
            disabled={creating}
            className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
          >
            {creating ? 'Création…' : 'Créer'}
          </button>
        </div>
      </form>
    </div>
  );
}

interface RenameItemModalProps {
  kind: 'folder' | 'file';
  originalName: string;
  value: string;
  color: string;
  saving: boolean;
  onValueChange: (v: string) => void;
  onColorChange: (v: string) => void;
  onSubmit: (e: FormEvent) => void;
  onClose: () => void;
}

export function RenameItemModal({
  kind,
  originalName,
  value,
  color,
  saving,
  onValueChange,
  onColorChange,
  onSubmit,
  onClose,
}: RenameItemModalProps) {
  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <form
        onSubmit={onSubmit}
        className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl"
      >
        <h2 className="mb-1 text-base font-semibold text-white">
          {kind === 'folder' ? 'Modifier le dossier' : 'Renommer le fichier'}
        </h2>
        <p className="mb-4 truncate text-xs text-slate-400">{originalName}</p>
        <input
          type="text"
          required
          autoFocus
          maxLength={255}
          value={value}
          onChange={(e) => onValueChange(e.target.value)}
          className="mb-4 w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
        />
        {kind === 'folder' && (
          <FolderColorPicker label="Couleur du dossier" value={color} onChange={onColorChange} />
        )}
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
          >
            Annuler
          </button>
          <button
            type="submit"
            disabled={saving}
            className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
          >
            {saving ? 'Enregistrement…' : 'Enregistrer'}
          </button>
        </div>
      </form>
    </div>
  );
}

interface ConfirmActionModalProps {
  title: string;
  description: string;
  confirmLabel: string;
  onConfirm: () => void;
  onClose: () => void;
}

export function ConfirmActionModal({
  title,
  description,
  confirmLabel,
  onConfirm,
  onClose,
}: ConfirmActionModalProps) {
  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="cloud-panel cloud-modal-in w-full max-w-sm rounded-2xl border p-6 shadow-2xl">
        <h2 className="mb-1.5 text-base font-semibold text-white">{title}</h2>
        <p className="mb-5 text-xs leading-relaxed text-slate-400">{description}</p>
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
            onClick={onConfirm}
            className="rounded-xl bg-rose-500 px-4 py-2 text-xs font-medium text-white hover:bg-rose-400"
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}

interface DriveSelectionBarProps {
  selectedCount: number;
  allSelected: boolean;
  batchBusy: boolean;
  onToggleSelectAll: () => void;
  onBatchZip: () => void;
  onBatchMove: () => void;
  onBatchTrash: () => void;
  onClearSelection: () => void;
}

export function DriveSelectionBar({
  selectedCount,
  allSelected,
  batchBusy,
  onToggleSelectAll,
  onBatchZip,
  onBatchMove,
  onBatchTrash,
  onClearSelection,
}: DriveSelectionBarProps) {
  return (
    <div
      role="region"
      aria-label="Actions sur la sélection"
      className="cloud-panel cloud-modal-in fixed bottom-5 left-1/2 z-40 flex max-w-[calc(100vw-24px)] -translate-x-1/2 flex-wrap items-center justify-center gap-2 rounded-2xl border border-sky-500/40 bg-slate-900/95 px-3.5 py-2.5 shadow-2xl backdrop-blur-md lg:left-[calc(50%+7.5rem)]"
    >
      <button
        type="button"
        onClick={onToggleSelectAll}
        title={allSelected ? 'Tout désélectionner' : 'Tout sélectionner'}
        className="flex items-center gap-1.5 rounded-xl px-2 py-1 text-xs font-semibold text-sky-300 transition hover:bg-slate-800 hover:text-white"
      >
        {allSelected ? <CheckSquare className="h-4 w-4" /> : <Square className="h-4 w-4" />}
        <span>
          {selectedCount} sélectionné{selectedCount > 1 ? 's' : ''}
        </span>
      </button>

      <span className="h-4 w-px bg-slate-700/80" aria-hidden="true" />

      <button
        type="button"
        disabled={batchBusy}
        onClick={onBatchZip}
        className="flex items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-950/70 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
      >
        <Archive className="h-3.5 w-3.5 text-amber-400" />
        <span>ZIP</span>
      </button>
      <button
        type="button"
        disabled={batchBusy}
        onClick={onBatchMove}
        className="flex items-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-950/70 px-2.5 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
      >
        <FolderInput className="h-3.5 w-3.5 text-sky-400" />
        <span>Déplacer</span>
      </button>
      <button
        type="button"
        disabled={batchBusy}
        onClick={onBatchTrash}
        className="flex items-center gap-1.5 rounded-xl border border-rose-500/35 bg-rose-500/15 px-2.5 py-1.5 text-xs font-medium text-rose-200 transition hover:bg-rose-500/25 disabled:opacity-60"
      >
        <Trash2 className="h-3.5 w-3.5" />
        <span>Corbeille</span>
      </button>
      <button
        type="button"
        onClick={onClearSelection}
        title="Annuler la sélection"
        className="rounded-xl p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
      >
        <X className="h-4 w-4" />
      </button>
    </div>
  );
}

interface DriveToastProps {
  type: 'ok' | 'err';
  text: string;
  onUndo?: () => void;
}

export function DriveToast({ type, text, onUndo }: DriveToastProps) {
  return (
    <div
      role="status"
      className={`cloud-panel cloud-modal-in fixed right-3 bottom-4 left-3 z-50 flex items-center justify-between gap-3 rounded-xl border px-4 py-2.5 text-xs font-medium shadow-xl sm:right-5 sm:bottom-5 sm:left-auto sm:max-w-md ${
        type === 'ok' ? 'border-emerald-500/35 text-emerald-300' : 'border-rose-500/35 text-rose-300'
      }`}
    >
      <span>{text}</span>
      {onUndo && (
        <button
          type="button"
          onClick={onUndo}
          className="rounded-lg bg-slate-800 px-2 py-1 text-sky-300 transition hover:bg-slate-700 hover:text-white"
        >
          Annuler
        </button>
      )}
    </div>
  );
}
