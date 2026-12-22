import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  Download,
  FileAudio,
  FilePenLine,
  Images,
  Maximize2,
  Minimize2,
  Pause,
  Play,
  X,
} from 'lucide-react';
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
const SLIDESHOW_INTERVALS = [3, 5, 10] as const;

export function PreviewModal({ file, siblings, onSelect, onEdit, onClose }: PreviewModalProps) {
  const kind = getPreviewKind(file);
  const url = api.previewUrl(file.id);

  const [textContent, setTextContent] = useState<string | null>(null);
  const [textTruncated, setTextTruncated] = useState(false);
  const [textError, setTextError] = useState<string | null>(null);

  // Diaporama photo
  const [playing, setPlaying] = useState(false);
  const [intervalSec, setIntervalSec] = useState<(typeof SLIDESHOW_INTERVALS)[number]>(5);
  const [showFilmstrip, setShowFilmstrip] = useState(true);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [slideProgress, setSlideProgress] = useState(0);
  const [imgLoaded, setImgLoaded] = useState(false);

  const modalRef = useRef<HTMLDivElement | null>(null);
  const touchStartX = useRef<number | null>(null);
  const activeThumbRef = useRef<HTMLButtonElement | null>(null);

  const previewableSiblings = siblings.filter((s) => getPreviewKind(s) !== null);
  const imageSiblings = siblings.filter((s) => getPreviewKind(s) === 'image');
  const isImageSlideshow = kind === 'image' && imageSiblings.length > 1;

  const navList = isImageSlideshow ? imageSiblings : previewableSiblings;
  const currentIdx = navList.findIndex((s) => s.id === file.id);
  const prevFile =
    currentIdx > 0
      ? navList[currentIdx - 1]
      : isImageSlideshow
        ? navList[navList.length - 1]
        : null;
  const nextFile =
    currentIdx >= 0 && currentIdx < navList.length - 1
      ? navList[currentIdx + 1]
      : isImageSlideshow
        ? navList[0]
        : null;

  // Réinitialise l'état de fondu à chaque changement d'image
  useEffect(() => {
    setImgLoaded(false);
    setSlideProgress(0);
    activeThumbRef.current?.scrollIntoView({
      behavior: 'smooth',
      inline: 'center',
      block: 'nearest',
    });
  }, [file.id]);

  // Arrête le diaporama si l'on quitte les images
  useEffect(() => {
    if (!isImageSlideshow && playing) {
      setPlaying(false);
    }
  }, [isImageSlideshow, playing]);

  // Boucle de lecture du diaporama avec barre de progression douce
  useEffect(() => {
    if (!playing || !isImageSlideshow || !nextFile) {
      setSlideProgress(0);
      return;
    }
    const start = performance.now();
    const durationMs = intervalSec * 1000;
    const tick = window.setInterval(() => {
      const elapsed = performance.now() - start;
      const pct = Math.min(100, (elapsed / durationMs) * 100);
      setSlideProgress(pct);
      if (elapsed >= durationMs) {
        onSelect(nextFile);
      }
    }, 80);
    return () => window.clearInterval(tick);
  }, [playing, isImageSlideshow, intervalSec, nextFile, file.id, onSelect]);

  // Suivi de l'état plein écran
  useEffect(() => {
    function onFsChange() {
      setIsFullscreen(Boolean(document.fullscreenElement));
    }
    document.addEventListener('fullscreenchange', onFsChange);
    return () => document.removeEventListener('fullscreenchange', onFsChange);
  }, []);

  const toggleFullscreen = useCallback(async () => {
    try {
      if (!document.fullscreenElement && modalRef.current) {
        await modalRef.current.requestFullscreen();
      } else if (document.fullscreenElement) {
        await document.exitFullscreen();
      }
    } catch {
      // ignore fullscreen errors
    }
  }, []);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        if (document.fullscreenElement) {
          void document.exitFullscreen();
        } else {
          onClose();
        }
      }
      if (e.key === 'ArrowLeft' && prevFile) {
        setPlaying(false);
        onSelect(prevFile);
      }
      if (e.key === 'ArrowRight' && nextFile) {
        setPlaying(false);
        onSelect(nextFile);
      }
      if (e.key === ' ' && isImageSlideshow) {
        e.preventDefault();
        setPlaying((p) => !p);
      }
      if (e.key.toLowerCase() === 'f' && isImageSlideshow) {
        e.preventDefault();
        void toggleFullscreen();
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, onSelect, prevFile, nextFile, isImageSlideshow, toggleFullscreen]);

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
      headers:
        file.size > MAX_TEXT_PREVIEW_BYTES
          ? { Range: `bytes=0-${MAX_TEXT_PREVIEW_BYTES - 1}` }
          : undefined,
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
      ref={modalRef}
      className="fixed inset-0 z-50 flex select-none flex-col bg-slate-950/95 backdrop-blur-md"
      onDragStart={(e) => e.preventDefault()}
      onDragOver={(e) => {
        e.preventDefault();
        e.stopPropagation();
      }}
      onDrop={(e) => {
        e.preventDefault();
        e.stopPropagation();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      {/* Barre de progression subtile du diaporama */}
      {isImageSlideshow && playing && (
        <div className="h-0.5 w-full bg-slate-800/80">
          <div
            className="h-full bg-sky-400 transition-[width] duration-75 ease-linear"
            style={{ width: `${slideProgress}%` }}
          />
        </div>
      )}

      {/* Barre supérieure */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-800/80 bg-slate-950/85 px-4 py-3 sm:px-6">
        <div className="flex min-w-0 items-center gap-3">
          <div className="min-w-0">
            <div className="truncate text-sm font-semibold text-white">{file.name}</div>
            <div className="flex items-center gap-2 text-[11px] text-slate-400">
              <span>{formatBytes(file.size)}</span>
              <span>·</span>
              <span>{file.mimeType}</span>
              {isImageSlideshow && currentIdx >= 0 && (
                <>
                  <span>·</span>
                  <span className="rounded-md bg-sky-500/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-sky-300">
                    {currentIdx + 1} / {imageSiblings.length}
                  </span>
                </>
              )}
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5 sm:gap-2">
          {/* Contrôles du diaporama quand plusieurs photos sont présentes */}
          {isImageSlideshow && (
            <div className="flex items-center gap-1 rounded-xl border border-slate-800 bg-slate-900/90 p-1">
              <button
                type="button"
                onClick={() => setPlaying((p) => !p)}
                title={playing ? 'Mettre en pause (Espace)' : 'Lancer le diaporama (Espace)'}
                className={`flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                  playing
                    ? 'bg-sky-500 text-slate-950 shadow-xs'
                    : 'text-slate-200 hover:bg-slate-800'
                }`}
              >
                {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                <span className="hidden sm:inline">{playing ? 'Pause' : 'Diaporama'}</span>
              </button>

              <div className="hidden items-center gap-0.5 border-l border-slate-800 pl-1 sm:flex">
                {SLIDESHOW_INTERVALS.map((sec) => (
                  <button
                    key={sec}
                    type="button"
                    onClick={() => setIntervalSec(sec)}
                    title={`Intervalle ${sec} secondes`}
                    className={`rounded-md px-1.5 py-0.5 font-mono text-[10px] transition ${
                      intervalSec === sec
                        ? 'bg-slate-800 font-semibold text-sky-300'
                        : 'text-slate-500 hover:text-slate-200'
                    }`}
                  >
                    {sec}s
                  </button>
                ))}
              </div>

              <button
                type="button"
                onClick={() => setShowFilmstrip((v) => !v)}
                title={showFilmstrip ? 'Masquer la pellicule' : 'Afficher la pellicule'}
                className={`rounded-lg p-1.5 transition ${
                  showFilmstrip
                    ? 'bg-slate-800 text-sky-300'
                    : 'text-slate-400 hover:bg-slate-800 hover:text-white'
                }`}
              >
                <Images className="h-3.5 w-3.5" />
              </button>

              <button
                type="button"
                onClick={() => void toggleFullscreen()}
                title={isFullscreen ? 'Quitter le plein écran (F)' : 'Plein écran (F)'}
                className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-800 hover:text-white"
              >
                {isFullscreen ? (
                  <Minimize2 className="h-3.5 w-3.5" />
                ) : (
                  <Maximize2 className="h-3.5 w-3.5" />
                )}
              </button>
            </div>
          )}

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
        className="relative flex flex-1 items-center justify-center overflow-hidden p-4 sm:p-8"
        onClick={(e) => {
          if (e.target === e.currentTarget) onClose();
        }}
        onTouchStart={(e) => {
          touchStartX.current = e.touches[0]?.clientX ?? null;
        }}
        onTouchEnd={(e) => {
          if (touchStartX.current === null) return;
          const endX = e.changedTouches[0]?.clientX ?? touchStartX.current;
          const dx = endX - touchStartX.current;
          touchStartX.current = null;
          if (Math.abs(dx) > 48) {
            setPlaying(false);
            if (dx > 0 && prevFile) onSelect(prevFile);
            if (dx < 0 && nextFile) onSelect(nextFile);
          }
        }}
      >
        {prevFile && (
          <button
            type="button"
            onClick={() => {
              setPlaying(false);
              onSelect(prevFile);
            }}
            title={`Précédent : ${prevFile.name}`}
            className="absolute top-1/2 left-3 z-10 -translate-y-1/2 rounded-full border border-slate-700/80 bg-slate-900/85 p-2.5 text-slate-200 shadow-lg backdrop-blur-sm transition hover:scale-105 hover:bg-slate-800 hover:text-white sm:left-5"
          >
            <ChevronLeft className="h-5 w-5" />
          </button>
        )}

        {nextFile && (
          <button
            type="button"
            onClick={() => {
              setPlaying(false);
              onSelect(nextFile);
            }}
            title={`Suivant : ${nextFile.name}`}
            className="absolute top-1/2 right-3 z-10 -translate-y-1/2 rounded-full border border-slate-700/80 bg-slate-900/85 p-2.5 text-slate-200 shadow-lg backdrop-blur-sm transition hover:scale-105 hover:bg-slate-800 hover:text-white sm:right-5"
          >
            <ChevronRight className="h-5 w-5" />
          </button>
        )}

        {kind === 'image' && (
          <img
            key={file.id}
            src={url}
            alt={file.name}
            draggable={false}
            onDragStart={(e) => e.preventDefault()}
            onLoad={() => setImgLoaded(true)}
            className={`max-w-[90vw] select-none rounded-xl object-contain shadow-2xl transition-opacity duration-300 ${
              isImageSlideshow && showFilmstrip ? 'max-h-[70vh]' : 'max-h-[82vh]'
            } ${imgLoaded ? 'opacity-100' : 'opacity-0'}`}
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

      {/* Pellicule de miniatures (Filmstrip) pour le diaporama */}
      {isImageSlideshow && showFilmstrip && (
        <div className="border-t border-slate-800/80 bg-slate-950/90 px-4 py-2.5">
          <div className="mx-auto flex max-w-5xl items-center gap-2 overflow-x-auto pb-1">
            {imageSiblings.map((img) => {
              const active = img.id === file.id;
              return (
                <button
                  key={img.id}
                  ref={active ? activeThumbRef : undefined}
                  type="button"
                  onClick={() => {
                    setPlaying(false);
                    onSelect(img);
                  }}
                  title={img.name}
                  className={`relative h-14 w-20 shrink-0 overflow-hidden rounded-lg border transition ${
                    active
                      ? 'scale-105 border-sky-400 ring-2 ring-sky-400/50'
                      : 'border-slate-800 opacity-55 hover:opacity-100'
                  }`}
                >
                  <img
                    src={api.thumbUrl(img.id)}
                    alt={img.name}
                    draggable={false}
                    loading="lazy"
                    className="h-full w-full select-none object-cover"
                  />
                </button>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}
