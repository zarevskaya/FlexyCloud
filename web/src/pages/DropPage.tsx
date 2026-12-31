import { FormEvent, useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  CloudUpload,
  FileUp,
  Lock,
  ShieldCheck,
  Upload,
} from 'lucide-react';
import { api, ApiError, Branding, PublicDropInfo } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';

interface DropPageProps {
  token: string;
  branding: Branding;
}

interface UploadItem {
  id: string;
  name: string;
  size: number;
  status: 'pending' | 'uploading' | 'done' | 'error';
  progress: number;
  finalName?: string;
  error?: string;
}

export function DropPage({ token, branding }: DropPageProps) {
  const [info, setInfo] = useState<PublicDropInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [password, setPassword] = useState('');
  const [unlocking, setUnlocking] = useState(false);
  const [unlockError, setUnlockError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const [uploads, setUploads] = useState<UploadItem[]>([]);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const loadInfo = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.getPublicDrop(token);
      setInfo(res);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : 'Ce lien de dépôt est introuvable, expiré ou complet.',
      );
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    void loadInfo();
  }, [loadInfo]);

  async function handleUnlock(e: FormEvent) {
    e.preventDefault();
    if (!password.trim()) return;
    setUnlocking(true);
    setUnlockError(null);
    try {
      await api.unlockPublicDrop(token, password);
      setPassword('');
      await loadInfo();
    } catch (err) {
      setUnlockError(err instanceof ApiError ? err.message : 'Mot de passe incorrect.');
    } finally {
      setUnlocking(false);
    }
  }

  async function handleFiles(fileList: FileList | File[]) {
    const files = Array.from(fileList);
    if (files.length === 0) return;

    const batch: UploadItem[] = files.map((f, idx) => ({
      id: `${Date.now()}-${idx}-${f.name}`,
      name: f.name,
      size: f.size,
      status: 'pending',
      progress: 0,
    }));
    setUploads((prev) => [...batch, ...prev]);

    for (let i = 0; i < files.length; i++) {
      const f = files[i];
      const itemId = batch[i].id;
      setUploads((prev) =>
        prev.map((it) => (it.id === itemId ? { ...it, status: 'uploading', progress: 0 } : it)),
      );
      try {
        const res = await api.uploadPublicDrop(token, f, (pct) => {
          setUploads((prev) =>
            prev.map((it) => (it.id === itemId ? { ...it, progress: pct } : it)),
          );
        });
        setUploads((prev) =>
          prev.map((it) =>
            it.id === itemId
              ? { ...it, status: 'done', progress: 100, finalName: res.name }
              : it,
          ),
        );
      } catch (err) {
        const msg = err instanceof ApiError ? err.message : 'Échec du dépôt.';
        setUploads((prev) =>
          prev.map((it) => (it.id === itemId ? { ...it, status: 'error', error: msg } : it)),
        );
      }
    }

    // Rafraîchit les compteurs/limites restantes sans bloquer la liste des dépôts déjà faits
    try {
      const fresh = await api.getPublicDrop(token);
      setInfo(fresh);
    } catch {
      // Le lien vient peut-être d'atteindre sa limite — les résultats restent visibles
    }
  }

  const limitReached =
    info !== null &&
    ((info.remainingFiles !== null && info.remainingFiles <= 0) ||
      (info.remainingBytes !== null && info.remainingBytes <= 0));

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-slate-950 px-4 py-10 text-slate-100">
      <div className="w-full max-w-xl space-y-5">
        <div className="text-center">
          <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-sky-500/15 text-sky-400">
            <CloudUpload className="h-6 w-6" />
          </div>
          <div className="text-xs font-medium uppercase tracking-wider text-slate-400">
            {branding.appName || 'FlexyCloud'} · Dépôt de fichiers
          </div>
          <h1 className="mt-1 text-xl font-semibold text-white">
            {info ? info.title : 'Zone de dépôt sécurisée'}
          </h1>
        </div>

        <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-6 shadow-xl backdrop-blur">
          {loading ? (
            <div className="py-10 text-center text-sm text-slate-400">Chargement…</div>
          ) : error || !info ? (
            <div className="flex flex-col items-center gap-3 py-8 text-center">
              <AlertCircle className="h-8 w-8 text-rose-400" />
              <p className="text-sm text-rose-200">{error || 'Lien indisponible.'}</p>
            </div>
          ) : !info.unlocked ? (
            <form onSubmit={handleUnlock} className="space-y-4">
              <div className="flex items-center gap-2 text-sm text-slate-300">
                <Lock className="h-4 w-4 text-amber-400" />
                <span>Ce lien de dépôt est protégé par un mot de passe.</span>
              </div>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Mot de passe"
                autoFocus
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
              {unlockError && <p className="text-xs text-rose-400">{unlockError}</p>}
              <button
                type="submit"
                disabled={unlocking || !password.trim()}
                className="w-full rounded-xl bg-sky-500 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-sky-400 disabled:opacity-50"
              >
                {unlocking ? 'Vérification…' : 'Déverrouiller le dépôt'}
              </button>
            </form>
          ) : (
            <div className="space-y-5">
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-800/80 bg-slate-950/60 px-3.5 py-2.5 text-xs text-slate-400">
                <span className="inline-flex items-center gap-1.5 text-emerald-300">
                  <ShieldCheck className="h-4 w-4" />
                  Dépôt en aveugle : personne ne voit les fichiers déjà envoyés
                </span>
                {info.expiresAt && <span>Expire le {formatDate(info.expiresAt)}</span>}
              </div>

              {(info.maxFiles !== null || info.maxTotalBytes !== null || info.maxFileBytes !== null) && (
                <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-400">
                  {info.maxFiles !== null && (
                    <span>
                      Fichiers : {info.uploadedFiles} / {info.maxFiles}
                    </span>
                  )}
                  {info.maxTotalBytes !== null && (
                    <span>
                      Volume : {formatBytes(info.uploadedBytes)} / {formatBytes(info.maxTotalBytes)}
                    </span>
                  )}
                  {info.maxFileBytes !== null && (
                    <span>Max par fichier : {formatBytes(info.maxFileBytes)}</span>
                  )}
                </div>
              )}

              {limitReached ? (
                <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-4 text-center text-sm text-amber-200">
                  La limite de ce dépôt a été atteinte. Merci pour votre envoi !
                </div>
              ) : (
                <div
                  onDragOver={(e) => {
                    e.preventDefault();
                    setDragging(true);
                  }}
                  onDragLeave={() => setDragging(false)}
                  onDrop={(e) => {
                    e.preventDefault();
                    setDragging(false);
                    if (e.dataTransfer.files?.length) {
                      void handleFiles(e.dataTransfer.files);
                    }
                  }}
                  onClick={() => fileInputRef.current?.click()}
                  className={`flex cursor-pointer flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed px-6 py-10 text-center transition ${
                    dragging
                      ? 'border-sky-400 bg-sky-500/10'
                      : 'border-slate-700 bg-slate-950/40 hover:border-sky-500/60 hover:bg-slate-900/60'
                  }`}
                >
                  <Upload className="h-8 w-8 text-sky-400" />
                  <div className="text-sm font-medium text-slate-100">
                    Glissez vos fichiers ici ou cliquez pour parcourir
                  </div>
                  <div className="text-xs text-slate-400">
                    Plusieurs fichiers peuvent être envoyés d&apos;un coup
                  </div>
                  <input
                    ref={fileInputRef}
                    type="file"
                    multiple
                    className="hidden"
                    onChange={(e) => {
                      if (e.target.files?.length) {
                        void handleFiles(e.target.files);
                        e.target.value = '';
                      }
                    }}
                  />
                </div>
              )}

              {uploads.length > 0 && (
                <div className="space-y-2">
                  <div className="text-xs font-medium text-slate-400">Fichiers envoyés</div>
                  <div className="max-h-64 space-y-2 overflow-y-auto pr-1">
                    {uploads.map((u) => (
                      <div
                        key={u.id}
                        className="rounded-xl border border-slate-800 bg-slate-950/70 px-3 py-2.5 text-xs"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex min-w-0 items-center gap-2">
                            {u.status === 'done' ? (
                              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-400" />
                            ) : u.status === 'error' ? (
                              <AlertCircle className="h-4 w-4 shrink-0 text-rose-400" />
                            ) : (
                              <FileUp className="h-4 w-4 shrink-0 text-sky-400" />
                            )}
                            <span className="truncate font-medium text-slate-200">
                              {u.finalName || u.name}
                            </span>
                          </div>
                          <span className="shrink-0 text-slate-500">{formatBytes(u.size)}</span>
                        </div>
                        {u.status === 'uploading' && (
                          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-slate-800">
                            <div
                              className="h-full bg-sky-400 transition-all"
                              style={{ width: `${u.progress}%` }}
                            />
                          </div>
                        )}
                        {u.status === 'error' && u.error && (
                          <p className="mt-1 text-[11px] text-rose-400">{u.error}</p>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
