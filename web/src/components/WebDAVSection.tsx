import { FormEvent, useCallback, useEffect, useState } from 'react';
import { Check, Copy, HardDrive, Key, Plus, ShieldAlert, Trash2 } from 'lucide-react';
import { api, AppPassword, User } from '../api/client';
import { formatDate } from '../utils/format';

interface WebDAVSectionProps {
  user: User;
  onOpenServices?: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

interface WebDAVServiceCardProps {
  onOpenSecurity?: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function WebDAVServiceCard({ onOpenSecurity, onNotify, onApiError }: WebDAVServiceCardProps) {
  const [webdavEnabled, setWebdavEnabled] = useState(false);
  const [loading, setLoading] = useState(true);
  const [toggling, setToggling] = useState(false);
  const [copiedUrl, setCopiedUrl] = useState(false);

  const davUrl = `${window.location.origin}/dav/`;

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listAppPasswords();
      setWebdavEnabled(res.webdavEnabled);
    } catch (err) {
      onApiError(err, 'Chargement du statut WebDAV impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleToggle() {
    if (toggling) return;
    setToggling(true);
    try {
      const res = await api.adminToggleWebDAV(!webdavEnabled);
      setWebdavEnabled(res.webdavEnabled);
      onNotify(
        'ok',
        res.webdavEnabled
          ? 'Service WebDAV activé sur /dav/.'
          : 'Service WebDAV désactivé (tous les accès /dav/ sont coupés).',
      );
    } catch (err) {
      onApiError(err, 'Changement de statut WebDAV impossible.');
    } finally {
      setToggling(false);
    }
  }

  return (
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div className="flex items-center gap-2.5">
          <div
            className={`flex h-8 w-8 items-center justify-center rounded-lg ${
              webdavEnabled ? 'bg-emerald-500/15 text-emerald-400' : 'bg-slate-800 text-slate-400'
            }`}
          >
            <HardDrive className="h-4 w-4" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold text-white">Service WebDAV</h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  webdavEnabled
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                {webdavEnabled ? 'Actif' : 'Désactivé'}
              </span>
            </div>
            <p className="text-[11px] text-slate-400">
              Expose le cloud en lecteur réseau (<code className="font-mono">/dav/</code>) pour Windows, macOS, Linux et rclone — désactivé par défaut
            </p>
          </div>
        </div>

        <button
          type="button"
          disabled={toggling || loading}
          onClick={handleToggle}
          className={`inline-flex items-center gap-2 self-start rounded-xl border px-3.5 py-2 text-xs font-medium transition sm:self-auto ${
            webdavEnabled
              ? 'border-rose-500/35 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20'
              : 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
          } disabled:opacity-50`}
        >
          <span
            className={`h-2 w-2 rounded-full ${webdavEnabled ? 'bg-emerald-400' : 'bg-slate-500'}`}
          />
          <span>{webdavEnabled ? 'Désactiver WebDAV' : 'Activer WebDAV'}</span>
        </button>
      </div>

      {webdavEnabled ? (
        <div className="mt-4 flex flex-col justify-between gap-2.5 rounded-xl border border-emerald-500/25 bg-emerald-500/5 p-3.5 sm:flex-row sm:items-center">
          <div className="min-w-0">
            <div className="text-[11px] font-medium text-emerald-300">Adresse WebDAV</div>
            <code className="block truncate font-mono text-xs text-white">{davUrl}</code>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                void navigator.clipboard.writeText(davUrl).then(() => {
                  setCopiedUrl(true);
                  window.setTimeout(() => setCopiedUrl(false), 1800);
                });
              }}
              className="flex items-center gap-1.5 rounded-lg border border-emerald-500/30 bg-slate-950/70 px-2.5 py-1.5 text-[11px] font-medium text-emerald-200 hover:bg-slate-900"
            >
              {copiedUrl ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copiedUrl ? 'Copié' : 'Copier'}</span>
            </button>
            {onOpenSecurity && (
              <button
                type="button"
                onClick={onOpenSecurity}
                className="rounded-lg border border-slate-700 bg-slate-950/70 px-2.5 py-1.5 text-[11px] font-medium text-slate-200 hover:bg-slate-900"
              >
                Gérer mes mots de passe d&apos;app →
              </button>
            )}
          </div>
        </div>
      ) : (
        <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3.5 text-xs text-slate-400">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-slate-500" />
          <p className="leading-relaxed">
            Service WebDAV coupé (toute requête sur <code className="font-mono text-slate-300">/dav/</code> renvoie 404). Activez-le uniquement si vous montez le cloud comme lecteur réseau.
          </p>
        </div>
      )}
    </section>
  );
}

export function WebDAVSection({ user, onOpenServices, onNotify, onApiError }: WebDAVSectionProps) {
  const [webdavEnabled, setWebdavEnabled] = useState(false);
  const [canToggle, setCanToggle] = useState(user.role === 'admin');
  const [passwords, setPasswords] = useState<AppPassword[]>([]);
  const [loading, setLoading] = useState(true);

  const [newName, setNewName] = useState('');
  const [accountPass, setAccountPass] = useState('');
  const [creating, setCreating] = useState(false);
  const [createdSecret, setCreatedSecret] = useState<{ name: string; secret: string } | null>(null);
  const [copiedUrl, setCopiedUrl] = useState(false);
  const [copiedSecret, setCopiedSecret] = useState(false);

  const davUrl = `${window.location.origin}/dav/`;

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listAppPasswords();
      setWebdavEnabled(res.webdavEnabled);
      setCanToggle(res.canToggleWebDAV);
      setPasswords(res.passwords ?? []);
    } catch (err) {
      onApiError(err, 'Chargement WebDAV impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    const trimmed = newName.trim();
    if (!trimmed) return;
    setCreating(true);
    try {
      const res = await api.createAppPassword(trimmed, accountPass);
      setCreatedSecret({ name: res.item.name, secret: res.secret });
      setNewName('');
      setAccountPass('');
      onNotify('ok', `Mot de passe d'application « ${res.item.name} » créé.`);
      await load();
    } catch (err) {
      onApiError(err, "Création du mot de passe d'application impossible.");
    } finally {
      setCreating(false);
    }
  }

  async function handleRevoke(item: AppPassword) {
    try {
      await api.deleteAppPassword(item.id);
      onNotify('ok', `Accès « ${item.name} » révoqué.`);
      await load();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

  function copyText(text: string, which: 'url' | 'secret') {
    void navigator.clipboard.writeText(text).then(() => {
      if (which === 'url') {
        setCopiedUrl(true);
        window.setTimeout(() => setCopiedUrl(false), 1800);
      } else {
        setCopiedSecret(true);
        window.setTimeout(() => setCopiedSecret(false), 1800);
      }
    });
  }

  return (
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      {/* En-tête + interrupteur Opt-in */}
      <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-3.5 sm:flex-row sm:items-center">
        <div className="flex items-center gap-2.5">
          <div
            className={`flex h-8 w-8 items-center justify-center rounded-lg ${
              webdavEnabled ? 'bg-emerald-500/15 text-emerald-400' : 'bg-slate-800 text-slate-400'
            }`}
          >
            <HardDrive className="h-4 w-4" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold text-white">
                Mots de passe d&apos;application (WebDAV)
              </h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  webdavEnabled
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                {webdavEnabled ? 'WebDAV actif' : 'WebDAV inactif'}
              </span>
            </div>
            <p className="text-[11px] text-slate-400">
              Identifiants dédiés par appareil pour monter votre Cloud en lecteur réseau, compatibles 2FA
            </p>
          </div>
        </div>

        {canToggle && onOpenServices && (
          <button
            type="button"
            onClick={onOpenServices}
            className="self-start rounded-xl border border-slate-700 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 sm:self-auto"
          >
            {webdavEnabled ? 'Gérer WebDAV →' : 'Activer dans Stockages & Services →'}
          </button>
        )}
      </div>

      {/* Statut WebDAV / URL */}
      {!webdavEnabled ? (
        <div className="mb-5 flex items-start gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3.5 text-xs text-slate-400">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-slate-500" />
          <p className="leading-relaxed">
            Le service WebDAV est actuellement <strong className="text-slate-200">inactif</strong>{' '}
            (toute requête sur <code className="font-mono text-slate-300">/dav/</code> est rejetée).
            {canToggle
              ? ' Activez-le dans l’onglet « Stockages & Services » lorsque vous souhaitez monter le Cloud comme lecteur réseau.'
              : " Demandez à l'administrateur de l'activer si vous en avez besoin."}
          </p>
        </div>
      ) : (
        <div className="mb-5 space-y-2.5 rounded-xl border border-emerald-500/25 bg-emerald-500/5 p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="text-[11px] font-medium text-emerald-300">Adresse WebDAV</div>
              <code className="block truncate font-mono text-xs text-white">{davUrl}</code>
            </div>
            <button
              type="button"
              onClick={() => copyText(davUrl, 'url')}
              className="flex items-center gap-1.5 rounded-lg border border-emerald-500/30 bg-slate-950/70 px-2.5 py-1.5 text-[11px] font-medium text-emerald-200 hover:bg-slate-900"
            >
              {copiedUrl ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copiedUrl ? 'Copié' : 'Copier'}</span>
            </button>
          </div>
          <p className="text-[11px] leading-relaxed text-slate-400">
            Identifiant : <strong className="font-mono text-slate-200">{user.username}</strong> ·
            Mot de passe : <strong className="text-slate-200">un mot de passe d&apos;application</strong>{' '}
            ci-dessous (votre mot de passe principal est refusé sur WebDAV, compatible avec la 2FA).
          </p>
        </div>
      )}

      {/* Secret affiché une seule fois après création */}
      {createdSecret && (
        <div className="mb-5 space-y-2 rounded-xl border border-amber-500/40 bg-amber-500/10 p-3.5">
          <div className="flex items-center justify-between gap-2">
            <p className="text-xs font-semibold text-amber-200">
              Mot de passe généré pour « {createdSecret.name} » — copiez-le maintenant (affiché une
              seule fois) :
            </p>
            <button
              type="button"
              onClick={() => copyText(createdSecret.secret, 'secret')}
              className="flex shrink-0 items-center gap-1 rounded-lg bg-slate-950/80 px-2.5 py-1 text-[11px] font-medium text-amber-200 hover:bg-slate-900"
            >
              {copiedSecret ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copiedSecret ? 'Copié' : 'Copier'}</span>
            </button>
          </div>
          <code className="block break-all rounded-lg bg-slate-950/80 px-3 py-2 font-mono text-xs text-amber-100 select-all">
            {createdSecret.secret}
          </code>
          <button
            type="button"
            onClick={() => setCreatedSecret(null)}
            className="text-[11px] text-amber-300/80 underline hover:text-amber-200"
          >
            J&apos;ai bien enregistré ce mot de passe, masquer
          </button>
        </div>
      )}

      {/* Formulaire de création d'un mot de passe d'application */}
      <form
        onSubmit={handleCreate}
        className="mb-5 grid gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/40 p-3.5 sm:grid-cols-[1fr_1fr_auto]"
      >
        <input
          type="text"
          required
          maxLength={80}
          placeholder="Nom de l'appareil (ex. PC Bureau, Finder, rclone)"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
        />
        <input
          type="password"
          required
          placeholder="Mot de passe actuel du compte"
          value={accountPass}
          onChange={(e) => setAccountPass(e.target.value)}
          className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
        />
        <button
          type="submit"
          disabled={creating}
          className="flex items-center justify-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-60"
        >
          <Plus className="h-3.5 w-3.5" />
          <span>{creating ? 'Création…' : 'Générer'}</span>
        </button>
      </form>

      {/* Liste des mots de passe d'application existants */}
      {loading ? (
        <div className="py-4 text-center text-xs text-slate-400">Chargement…</div>
      ) : passwords.length === 0 ? (
        <div className="py-3 text-center text-xs text-slate-500">
          Aucun mot de passe d&apos;application créé pour le moment.
        </div>
      ) : (
        <div className="divide-y divide-slate-800/70">
          {passwords.map((p) => (
            <div
              key={p.id}
              className="flex flex-col justify-between gap-2 py-2.5 sm:flex-row sm:items-center"
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <Key className="h-3.5 w-3.5 shrink-0 text-amber-400" />
                  <span className="truncate text-xs font-medium text-slate-100">{p.name}</span>
                  <code className="rounded bg-slate-950/80 px-1.5 py-0.5 font-mono text-[10px] text-slate-400">
                    {p.prefix}…
                  </code>
                </div>
                <div className="mt-0.5 text-[11px] text-slate-500">
                  Créé le {formatDate(p.createdAt)} ·{' '}
                  {p.lastUsedAt ? `Dernier accès ${formatDate(p.lastUsedAt)}` : 'Jamais utilisé'}
                </div>
              </div>
              <button
                type="button"
                onClick={() => handleRevoke(p)}
                className="flex items-center gap-1 self-start rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-300 transition hover:border-rose-500/40 hover:bg-rose-500/10 hover:text-rose-300 sm:self-auto"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>Révoquer</span>
              </button>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
