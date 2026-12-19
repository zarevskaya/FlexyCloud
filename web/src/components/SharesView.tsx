import { useCallback, useEffect, useState } from 'react';
import { Check, Copy, File as FileIcon, Folder as FolderIcon, Link2, Lock, Trash2 } from 'lucide-react';
import { api, ShareRecord } from '../api/client';
import { formatDate } from '../utils/format';

interface SharesViewProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function SharesView({ onNotify, onApiError }: SharesViewProps) {
  const [shares, setShares] = useState<ShareRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listShares();
      setShares(res.shares ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des partages impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  function copyShare(s: ShareRecord) {
    const url = `${window.location.origin}/s/${s.token}`;
    void navigator.clipboard.writeText(url).then(() => {
      setCopiedId(s.id);
      onNotify('ok', 'Lien copié dans le presse-papiers.');
      window.setTimeout(() => setCopiedId((cur) => (cur === s.id ? null : cur)), 2000);
    });
  }

  async function revoke(s: ShareRecord) {
    try {
      await api.deleteShare(s.id);
      onNotify('ok', `Lien de partage pour « ${s.itemName} » révoqué.`);
      await load();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

  const now = Math.floor(Date.now() / 1000);

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-base font-semibold text-white">Liens de partage</h1>
        <p className="text-xs text-slate-400">
          Gérez tous les liens publics actifs. Révoquer un lien coupe immédiatement l&apos;accès.
        </p>
      </div>

      <div className="cloud-panel overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/50">
        {loading ? (
          <div className="py-16 text-center text-sm text-slate-400">Chargement…</div>
        ) : shares.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
              <Link2 className="h-6 w-6" />
            </div>
            <div className="text-sm font-medium text-slate-200">Aucun lien de partage actif</div>
            <p className="max-w-sm text-xs text-slate-400">
              Cliquez sur l&apos;icône de partage sur n&apos;importe quel fichier ou dossier pour
              générer un lien public sécurisé.
            </p>
          </div>
        ) : (
          <div className="divide-y divide-slate-800/70">
            {shares.map((s) => {
              const expired = s.expiresAt !== null && now >= s.expiresAt;
              const exhausted = s.maxDownloads !== null && s.downloads >= s.maxDownloads;
              return (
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
                        {s.hasPassword && (
                          <span className="inline-flex items-center gap-1 rounded-md bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-300">
                            <Lock className="h-2.5 w-2.5" />
                            Mot de passe
                          </span>
                        )}
                        {(expired || exhausted) && (
                          <span className="rounded-md bg-rose-500/15 px-1.5 py-0.5 text-[10px] font-medium text-rose-300">
                            {expired ? 'Expiré' : 'Limite atteinte'}
                          </span>
                        )}
                      </div>
                      <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-slate-500">
                        <span>
                          {s.downloads}
                          {s.maxDownloads ? ` / ${s.maxDownloads}` : ''} téléchargement
                          {s.downloads > 1 ? 's' : ''}
                        </span>
                        <span>·</span>
                        <span>
                          {s.expiresAt ? `Expire le ${formatDate(s.expiresAt)}` : 'Sans expiration'}
                        </span>
                      </div>
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 self-end sm:self-auto">
                    <button
                      type="button"
                      onClick={() => copyShare(s)}
                      className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                    >
                      {copiedId === s.id ? (
                        <Check className="h-3.5 w-3.5 text-emerald-400" />
                      ) : (
                        <Copy className="h-3.5 w-3.5 text-sky-400" />
                      )}
                      <span>{copiedId === s.id ? 'Copié' : 'Copier le lien'}</span>
                    </button>
                    <button
                      type="button"
                      title="Révoquer le lien"
                      onClick={() => revoke(s)}
                      className="rounded-lg p-2 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
