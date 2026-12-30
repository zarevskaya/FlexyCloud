import { FormEvent, useCallback, useEffect, useState } from 'react';
import {
  Archive,
  Cloud,
  Download,
  Eye,
  File as FileIcon,
  Folder as FolderIcon,
  Lock,
  X,
} from 'lucide-react';
import { api, ApiError, Branding, getPreviewKind, PublicShareFile, PublicShareInfo } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';

interface SharePageProps {
  token: string;
  branding?: Branding;
}

export function SharePage({ token, branding }: SharePageProps) {
  const [info, setInfo] = useState<PublicShareInfo | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [password, setPassword] = useState('');
  const [unlocking, setUnlocking] = useState(false);
  const [unlockErr, setUnlockErr] = useState<string | null>(null);

  const [previewItem, setPreviewItem] = useState<{
    name: string;
    mimeType: string;
    url: string;
    downloadUrl: string;
  } | null>(null);
  const [previewText, setPreviewText] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.publicShareInfo(token);
      setInfo(res);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Lien de partage indisponible.');
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!previewItem) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setPreviewItem(null);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [previewItem]);

  useEffect(() => {
    if (!previewItem) {
      setPreviewText(null);
      return;
    }
    const kind = getPreviewKind(previewItem);
    if (kind !== 'text') {
      setPreviewText(null);
      return;
    }
    const ctrl = new AbortController();
    fetch(previewItem.url, { credentials: 'same-origin', signal: ctrl.signal })
      .then((r) => (r.ok ? r.text() : Promise.reject()))
      .then((t) => {
        if (!ctrl.signal.aborted) setPreviewText(t.slice(0, 512 * 1024));
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setPreviewText('Aperçu indisponible.');
      });
    return () => ctrl.abort();
  }, [previewItem]);

  async function handleUnlock(e: FormEvent) {
    e.preventDefault();
    setUnlockErr(null);
    setUnlocking(true);
    try {
      await api.publicShareUnlock(token, password);
      setPassword('');
      await load();
    } catch (err) {
      setUnlockErr(err instanceof ApiError ? err.message : 'Mot de passe incorrect.');
    } finally {
      setUnlocking(false);
    }
  }

  function openFolderFilePreview(f: PublicShareFile) {
    setPreviewItem({
      name: f.name,
      mimeType: f.mimeType,
      url: api.publicSharePreviewUrl(token, f.id),
      downloadUrl: api.publicShareDownloadUrl(token, f.id),
    });
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center px-4 py-10">
      <div className="w-full max-w-2xl rounded-2xl border border-slate-800 bg-slate-900/90 p-6 shadow-2xl sm:p-8">
        <div className="mb-6 flex items-center gap-3 border-b border-slate-800/80 pb-5">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
            <Cloud className="h-5 w-5" />
          </div>
          <div>
            <div className="text-sm font-semibold text-white">
              Partage {branding?.appName || 'FlexyCloud'}
            </div>
            <div className="text-xs text-slate-400">Lien sécurisé en lecture seule</div>
          </div>
        </div>

        {loading ? (
          <div className="py-12 text-center text-sm text-slate-400">Chargement du partage…</div>
        ) : error || !info ? (
          <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-5 text-center text-sm text-rose-200">
            {error ?? 'Lien introuvable ou expiré.'}
          </div>
        ) : !info.unlocked ? (
          <form onSubmit={handleUnlock} className="mx-auto max-w-sm space-y-4 py-4">
            <div className="flex flex-col items-center gap-2 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-amber-500/15 text-amber-400">
                <Lock className="h-6 w-6" />
              </div>
              <h1 className="text-base font-semibold text-white">{info.name}</h1>
              <p className="text-xs text-slate-400">
                Ce partage est protégé par un mot de passe.
              </p>
            </div>
            <input
              type="password"
              required
              autoFocus
              placeholder="Mot de passe du partage"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
            {unlockErr && (
              <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2 text-xs text-rose-200">
                {unlockErr}
              </div>
            )}
            <button
              type="submit"
              disabled={unlocking}
              className="w-full rounded-xl bg-sky-500 px-4 py-2.5 text-sm font-medium text-slate-950 transition hover:bg-sky-400 disabled:opacity-60"
            >
              {unlocking ? 'Vérification…' : 'Déverrouiller'}
            </button>
          </form>
        ) : info.kind === 'file' ? (
          <div className="space-y-5">
            <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
              <div className="flex min-w-0 items-center gap-3">
                <FileIcon className="h-7 w-7 shrink-0 text-sky-400" />
                <div className="min-w-0">
                  <h1 className="truncate text-base font-semibold text-white">{info.name}</h1>
                  <div className="flex flex-wrap gap-x-2 text-xs text-slate-400">
                    {info.size !== undefined && <span>{formatBytes(info.size)}</span>}
                    {info.expiresAt && (
                      <>
                        <span>·</span>
                        <span>Expire le {formatDate(info.expiresAt)}</span>
                      </>
                    )}
                    {info.maxDownloads && (
                      <>
                        <span>·</span>
                        <span>
                          {info.downloads}/{info.maxDownloads} téléchargements
                        </span>
                      </>
                    )}
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-2">
                {info.canPreview && info.mimeType && (
                  <button
                    type="button"
                    onClick={() =>
                      setPreviewItem({
                        name: info.name,
                        mimeType: info.mimeType!,
                        url: api.publicSharePreviewUrl(token),
                        downloadUrl: api.publicShareDownloadUrl(token),
                      })
                    }
                    className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800 px-3.5 py-2 text-xs font-medium text-slate-200 hover:bg-slate-700"
                  >
                    <Eye className="h-4 w-4 text-sky-400" />
                    <span>Aperçu</span>
                  </button>
                )}
                <a
                  href={api.publicShareDownloadUrl(token)}
                  download={info.name}
                  className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400"
                >
                  <Download className="h-4 w-4" />
                  <span>Télécharger</span>
                </a>
              </div>
            </div>

            {info.canPreview && info.mimeType && getPreviewKind({ name: info.name, mimeType: info.mimeType }) === 'image' && (
              <div className="flex justify-center overflow-hidden rounded-xl border border-slate-800 bg-slate-950 p-3">
                <img
                  src={api.publicSharePreviewUrl(token)}
                  alt={info.name}
                  className="max-h-[60vh] rounded-lg object-contain"
                />
              </div>
            )}
          </div>
        ) : (
          <div className="space-y-5">
            <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
              <div className="flex min-w-0 items-center gap-3">
                <FolderIcon className="h-7 w-7 shrink-0 fill-sky-500/20 text-sky-400" />
                <div className="min-w-0">
                  <h1 className="truncate text-base font-semibold text-white">{info.name}</h1>
                  <div className="flex flex-wrap gap-x-2 text-xs text-slate-400">
                    <span>{info.files?.length ?? 0} fichier(s)</span>
                    {info.size !== undefined && (
                      <>
                        <span>·</span>
                        <span>{formatBytes(info.size)}</span>
                      </>
                    )}
                    {info.expiresAt && (
                      <>
                        <span>·</span>
                        <span>Expire le {formatDate(info.expiresAt)}</span>
                      </>
                    )}
                  </div>
                </div>
              </div>
              <a
                href={api.publicShareDownloadUrl(token)}
                className="flex items-center gap-1.5 self-start rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 sm:self-auto"
              >
                <Archive className="h-4 w-4" />
                <span>Tout télécharger (ZIP)</span>
              </a>
            </div>

            <div className="divide-y divide-slate-800/70 overflow-hidden rounded-xl border border-slate-800 bg-slate-950/60">
              {(info.files ?? []).length === 0 ? (
                <div className="py-10 text-center text-xs text-slate-500">Ce dossier est vide.</div>
              ) : (
                (info.files ?? []).map((f) => (
                  <div key={f.id} className="flex items-center justify-between gap-3 px-4 py-3">
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium text-slate-200">{f.name}</div>
                      <div className="flex gap-2 text-[11px] text-slate-500">
                        <span>{formatBytes(f.size)}</span>
                        {f.relPath && (
                          <>
                            <span>·</span>
                            <span className="truncate text-sky-400/80">{f.relPath}</span>
                          </>
                        )}
                      </div>
                    </div>
                    <div className="flex items-center gap-1">
                      {f.canPreview && (
                        <button
                          type="button"
                          onClick={() => openFolderFilePreview(f)}
                          title="Aperçu"
                          className="rounded-lg p-2 text-slate-400 hover:bg-sky-500/10 hover:text-sky-400"
                        >
                          <Eye className="h-4 w-4" />
                        </button>
                      )}
                      <a
                        href={api.publicShareDownloadUrl(token, f.id)}
                        download={f.name}
                        title="Télécharger"
                        className="rounded-lg p-2 text-slate-400 hover:bg-sky-500/10 hover:text-sky-400"
                      >
                        <Download className="h-4 w-4" />
                      </a>
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>

      {/* Lightbox aperçu public */}
      {previewItem && (
        <div
          className="fixed inset-0 z-50 flex flex-col bg-black/90 backdrop-blur-sm"
          onClick={(e) => {
            if (e.target === e.currentTarget) setPreviewItem(null);
          }}
        >
          <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3">
            <span className="truncate text-sm font-semibold text-white">{previewItem.name}</span>
            <div className="flex items-center gap-2">
              <a
                href={previewItem.downloadUrl}
                download={previewItem.name}
                className="rounded-xl border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
              >
                Télécharger
              </a>
              <button
                type="button"
                onClick={() => setPreviewItem(null)}
                className="rounded-xl border border-slate-800 bg-slate-900 p-2 text-slate-300 hover:bg-slate-800"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          </div>
          <div className="flex flex-1 items-center justify-center overflow-auto p-6">
            {(() => {
              const k = getPreviewKind(previewItem);
              if (k === 'image') {
                return <img src={previewItem.url} alt={previewItem.name} className="max-h-[80vh] max-w-[90vw] rounded-xl" />;
              }
              if (k === 'video') {
                return <video src={previewItem.url} controls autoPlay className="max-h-[80vh] max-w-[90vw] rounded-xl bg-black" />;
              }
              if (k === 'audio') {
                return <audio src={previewItem.url} controls autoPlay className="w-full max-w-md" />;
              }
              if (k === 'pdf') {
                return <iframe src={previewItem.url} title={previewItem.name} className="h-[80vh] w-full max-w-5xl rounded-xl bg-white" />;
              }
              if (k === 'text') {
                return (
                  <pre className="max-h-[80vh] w-full max-w-4xl overflow-auto rounded-2xl border border-slate-800 bg-slate-900 p-5 font-mono text-xs whitespace-pre-wrap text-slate-200">
                    {previewText ?? 'Chargement…'}
                  </pre>
                );
              }
              return null;
            })()}
          </div>
        </div>
      )}
    </div>
  );
}
