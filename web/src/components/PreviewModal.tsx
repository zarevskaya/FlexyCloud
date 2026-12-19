import { useEffect, useState } from 'react';
import { ChevronLeft, ChevronRight, Download, FileAudio, FilePenLine, X } from 'lucide-react';
import { api, FileRecord, getPreviewKind, isEditableText } from '../api/client';
import { formatBytes } from '../utils/format';

interface PreviewModalProps {
  file: FileRecord;
  siblings: FileRecord[];
  onSelect: (file: FileRecord) => void;
  onEdit?: (file: FileRecord) => void;
  onClose: () => void;
}

const MAX_TEXT_PREVIEW_BYTES = 512 * 1024;

export function PreviewModal({ file, siblings, onSelect, onEdit, onClose }: PreviewModalProps) {
  const kind = getPreviewKind(file);
  const url = api.previewUrl(file.id);

  const [textContent, setTextContent] = useState<string | null>(null);
  const [textTruncated, setTextTruncated] = useState(false);
  const [textError, setTextError] = useState<string | null>(null);

  const previewableSiblings = siblings.filter((s) => getPreviewKind(s) !== null);
  const currentIdx = previewableSiblings.findIndex((s) => s.id === file.id);
  const prevFile = currentIdx > 0 ? previewableSiblings[currentIdx - 1] : null;
  const nextFile =
    currentIdx >= 0 && currentIdx < previewableSiblings.length - 1
      ? previewableSiblings[currentIdx + 1]
      : null;

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose();
      if (e.key === 'ArrowLeft' && prevFile) onSelect(prevFile);
      if (e.key === 'ArrowRight' && nextFile) onSelect(nextFile);
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, onSelect, prevFile, nextFile]);

  useEffect(() => {
    if (kind !== 'text') {
      setTextContent(null);
      setTextTruncated(false);
      setTextError(null);
      return;
    }
    const ctrl = new AbortController();
    setTextContent(null);
    setTextError(null);
    setTextTruncated(file.size > MAX_TEXT_PREVIEW_BYTES);

    fetch(url, {
      credentials: 'same-origin',
      headers: file.size > MAX_TEXT_PREVIEW_BYTES ? { Range: `bytes=0-${MAX_TEXT_PREVIEW_BYTES - 1}` } : undefined,
      signal: ctrl.signal,
    })
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.text();
      })
      .then((txt) => setTextContent(txt))
      .catch((err) => {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        setTextError('Impossible de charger l’aperçu texte.');
      });

    return () => ctrl.abort();
  }, [file.id, file.size, kind, url]);

  return (
    <div
      className="fixed inset-0 z-50 flex flex-col bg-slate-950/90 backdrop-blur-sm"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      {/* Barre supérieure */}
      <div className="flex items-center justify-between gap-3 border-b border-slate-800/80 bg-slate-950/90 px-4 py-3 sm:px-6">
        <div className="min-w-0">
          <div className="truncate text-sm font-semibold text-white">{file.name}</div>
          <div className="text-[11px] text-slate-400">
            {formatBytes(file.size)} · {file.mimeType}
          </div>
        </div>

        <div className="flex items-center gap-2">
          {onEdit && isEditableText(file) && (
            <button
              type="button"
              onClick={() => onEdit(file)}
              className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
            >
              <FilePenLine className="h-3.5 w-3.5" />
              <span>Éditer</span>
            </button>
          )}
          <a
            href={api.downloadUrl(file.id)}
            download={file.name}
            className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800"
          >
            <Download className="h-3.5 w-3.5 text-sky-400" />
            <span className="hidden sm:inline">Télécharger</span>
          </a>
          <button
            type="button"
            onClick={onClose}
            title="Fermer (Échap)"
            className="rounded-xl border border-slate-800 bg-slate-900 p-2 text-slate-300 transition hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      {/* Zone de visualisation */}
      <div
        className="relative flex flex-1 items-center justify-center overflow-auto p-4 sm:p-8"
        onClick={(e) => {
          if (e.target === e.currentTarget) onClose();
        }}
      >
        {prevFile && (
          <button
            type="button"
            onClick={() => onSelect(prevFile)}
            title={`Précédent : ${prevFile.name}`}
            className="fixed top-1/2 left-3 z-10 -translate-y-1/2 rounded-full border border-slate-700/80 bg-slate-900/90 p-2.5 text-slate-200 shadow-lg transition hover:bg-slate-800 hover:text-white"
          >
            <ChevronLeft className="h-5 w-5" />
          </button>
        )}

        {nextFile && (
          <button
            type="button"
            onClick={() => onSelect(nextFile)}
            title={`Suivant : ${nextFile.name}`}
            className="fixed top-1/2 right-3 z-10 -translate-y-1/2 rounded-full border border-slate-700/80 bg-slate-900/90 p-2.5 text-slate-200 shadow-lg transition hover:bg-slate-800 hover:text-white"
          >
            <ChevronRight className="h-5 w-5" />
          </button>
        )}

        {kind === 'image' && (
          <img
            src={url}
            alt={file.name}
            className="max-h-[82vh] max-w-[90vw] rounded-xl object-contain shadow-2xl"
          />
        )}

        {kind === 'video' && (
          <video
            key={file.id}
            src={url}
            controls
            autoPlay
            playsInline
            className="max-h-[82vh] max-w-[90vw] rounded-xl bg-black shadow-2xl"
          />
        )}

        {kind === 'audio' && (
          <div className="flex w-full max-w-md flex-col items-center gap-5 rounded-2xl border border-slate-800 bg-slate-900 p-8 shadow-2xl">
            <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-amber-500/15 text-amber-400">
              <FileAudio className="h-8 w-8" />
            </div>
            <div className="w-full truncate text-center text-sm font-medium text-white">
              {file.name}
            </div>
            <audio key={file.id} src={url} controls autoPlay className="w-full" />
          </div>
        )}

        {kind === 'pdf' && (
          <iframe
            key={file.id}
            src={url}
            title={file.name}
            className="h-[82vh] w-full max-w-5xl rounded-xl border border-slate-800 bg-white shadow-2xl"
          />
        )}

        {kind === 'text' && (
          <div className="flex max-h-[82vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 shadow-2xl">
            {textTruncated && (
              <div className="border-b border-amber-500/20 bg-amber-500/10 px-4 py-2 text-xs text-amber-200">
                Fichier volumineux : seuls les 512 premiers Ko sont affichés.
              </div>
            )}
            <div className="overflow-auto p-5">
              {textError ? (
                <p className="text-sm text-rose-300">{textError}</p>
              ) : textContent === null ? (
                <p className="text-sm text-slate-400">Chargement de l&apos;aperçu…</p>
              ) : (
                <pre className="font-mono text-xs leading-relaxed whitespace-pre-wrap break-words text-slate-200">
                  {textContent}
                </pre>
              )}
            </div>
          </div>
        )}

        {kind === null && (
          <div className="rounded-2xl border border-slate-800 bg-slate-900 p-8 text-center">
            <p className="mb-4 text-sm text-slate-300">
              Aucun aperçu intégré n&apos;est disponible pour ce format.
            </p>
            <a
              href={api.downloadUrl(file.id)}
              download={file.name}
              className="inline-flex items-center gap-2 rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400"
            >
              <Download className="h-4 w-4" />
              Télécharger le fichier
            </a>
          </div>
        )}
      </div>
    </div>
  );
}
