import { FormEvent, useState } from 'react';
import { Check, Copy, Link2 } from 'lucide-react';
import { api, ApiError, ShareRecord } from '../api/client';

interface ShareModalProps {
  kind: 'file' | 'folder';
  id: string;
  name: string;
  onCreated: (share: ShareRecord) => void;
  onClose: () => void;
}

export function ShareModal({ kind, id, name, onCreated, onClose }: ShareModalProps) {
  const [expiresHours, setExpiresHours] = useState<string>('168'); // 7 jours par défaut
  const [password, setPassword] = useState('');
  const [maxDownloads, setMaxDownloads] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<ShareRecord | null>(null);
  const [copied, setCopied] = useState(false);

  const shareUrl = created ? `${window.location.origin}/s/${created.token}` : '';

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      const exp = expiresHours ? Number(expiresHours) : null;
      const maxD = maxDownloads.trim() ? Number(maxDownloads) : null;
      const sh = await api.createShare({
        kind,
        id,
        password: password || undefined,
        expiresInHours: exp && exp > 0 ? exp : null,
        maxDownloads: maxD && maxD > 0 ? maxD : null,
      });
      setCreated(sh);
      onCreated(sh);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Création du lien impossible.');
    } finally {
      setLoading(false);
    }
  }

  function copyLink() {
    if (!shareUrl) return;
    void navigator.clipboard.writeText(shareUrl).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    });
  }

  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-slate-950/75 px-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="cloud-panel cloud-modal-in w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl">
        <div className="mb-4 flex items-center gap-2.5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
            <Link2 className="h-5 w-5" />
          </div>
          <div className="min-w-0">
            <h2 className="text-base font-semibold text-white">Créer un lien de partage</h2>
            <p className="truncate text-xs text-slate-400">{name}</p>
          </div>
        </div>

        {created ? (
          <div className="space-y-4">
            <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs text-emerald-200">
              Lien prêt ! Vous pourrez le retrouver ou le révoquer à tout moment dans l&apos;onglet
              <strong> Partages</strong>.
            </div>
            <div className="flex items-center gap-2">
              <input
                type="text"
                readOnly
                value={shareUrl}
                onFocus={(e) => e.currentTarget.select()}
                className="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-sky-300 focus:outline-none"
              />
              <button
                type="button"
                onClick={copyLink}
                className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400"
              >
                {copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
                <span>{copied ? 'Copié' : 'Copier'}</span>
              </button>
            </div>
            <div className="flex justify-end">
              <button
                type="button"
                onClick={onClose}
                className="rounded-xl border border-slate-700 px-4 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
              >
                Fermer
              </button>
            </div>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">Expiration</label>
              <select
                value={expiresHours}
                onChange={(e) => setExpiresHours(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="24">24 heures</option>
                <option value="168">7 jours</option>
                <option value="720">30 jours</option>
                <option value="">Sans expiration</option>
              </select>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Mot de passe (optionnel)
              </label>
              <input
                type="password"
                minLength={4}
                placeholder="Laisser vide pour accès libre par lien"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Limite de téléchargements (optionnel)
              </label>
              <input
                type="number"
                min={1}
                max={100000}
                placeholder="Illimité"
                value={maxDownloads}
                onChange={(e) => setMaxDownloads(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>

            {error && (
              <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2 text-xs text-rose-200">
                {error}
              </div>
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
                disabled={loading}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {loading ? 'Création…' : 'Générer le lien'}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}
