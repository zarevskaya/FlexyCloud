import { FormEvent, useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  Cloud,
  Globe,
  Lock,
  Pause,
  Pencil,
  Play,
  PlugZap,
  Plus,
  ShieldAlert,
  Trash2,
  User as UserIcon,
  X,
} from 'lucide-react';
import {
  AdminUserSummary,
  api,
  S3Visibility,
  WebDAVMountAdmin,
  WebDAVMountPayload,
} from '../api/client';

interface WebDAVMountsSettingsProps {
  users: AdminUserSummary[];
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const emptyForm = (): WebDAVMountPayload => ({
  name: '',
  endpoint: '',
  basePath: '',
  username: '',
  password: '',
  skipTlsVerify: false,
  readOnly: false,
  enabled: true,
  visibility: 'private',
  targetUserId: null,
});

export function WebDAVMountsSettings({
  users,
  onMountsChanged,
  onNotify,
  onApiError,
}: WebDAVMountsSettingsProps) {
  const [webdavMountsEnabled, setWebdavMountsEnabled] = useState(false);
  const [togglingGlobal, setTogglingGlobal] = useState(false);
  const [mounts, setMounts] = useState<WebDAVMountAdmin[]>([]);
  const [loading, setLoading] = useState(true);

  const [editing, setEditing] = useState<WebDAVMountAdmin | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState<WebDAVMountPayload>(emptyForm);
  const [testing, setTesting] = useState(false);
  const [testOk, setTestOk] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.adminListWebDAVMounts();
      setWebdavMountsEnabled(Boolean(res.webdavMountsEnabled));
      setMounts(res.mounts ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des montages WebDAV externes impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleToggleGlobal() {
    if (togglingGlobal) return;
    setTogglingGlobal(true);
    try {
      const res = await api.adminToggleWebDAVMountsGlobal(!webdavMountsEnabled);
      setWebdavMountsEnabled(res.webdavMountsEnabled);
      if (!res.webdavMountsEnabled) setShowForm(false);
      onNotify(
        'ok',
        res.webdavMountsEnabled
          ? 'Montages WebDAV externes activés.'
          : 'Montages WebDAV externes désactivés (tous les montages WebDAV externes sont coupés).',
      );
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Changement de statut WebDAV externe impossible.');
    } finally {
      setTogglingGlobal(false);
    }
  }

  async function handleToggleMount(m: WebDAVMountAdmin) {
    try {
      const updated = await api.adminToggleWebDAVMount(m.id, !m.enabled);
      setMounts((prev) => prev.map((x) => (x.id === m.id ? updated : x)));
      onNotify(
        'ok',
        updated.enabled
          ? `Montage WebDAV « ${m.name} » réactivé.`
          : `Montage WebDAV « ${m.name} » mis en pause.`,
      );
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Modification du montage WebDAV impossible.');
    }
  }

  function openCreate() {
    setEditing(null);
    setForm(emptyForm());
    setTestOk(false);
    setShowForm(true);
  }

  function openEdit(m: WebDAVMountAdmin) {
    setEditing(m);
    setForm({
      mountId: m.id,
      name: m.name,
      endpoint: m.endpoint,
      basePath: m.basePath,
      username: m.username,
      password: '',
      skipTlsVerify: m.skipTlsVerify,
      readOnly: m.readOnly,
      enabled: m.enabled,
      visibility: m.visibility,
      targetUserId: m.targetUserId ?? null,
    });
    setTestOk(false);
    setShowForm(true);
  }

  function closeForm() {
    setShowForm(false);
    setEditing(null);
    setTestOk(false);
  }

  async function handleTest() {
    if (!form.endpoint.trim()) {
      onNotify('err', 'Renseignez une URL WebDAV (http:// ou https://).');
      return;
    }
    setTesting(true);
    setTestOk(false);
    try {
      await api.adminTestWebDAVMount({
        ...form,
        mountId: editing?.id,
      });
      setTestOk(true);
      onNotify('ok', 'Connexion WebDAV réussie !');
    } catch (err) {
      onApiError(err, 'Test de connexion WebDAV échoué.');
    } finally {
      setTesting(false);
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (form.visibility === 'user' && !form.targetUserId) {
      onNotify('err', 'Choisissez un utilisateur destinataire.');
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        await api.adminUpdateWebDAVMount(editing.id, form);
        onNotify('ok', `Montage WebDAV « ${form.name} » mis à jour.`);
      } else {
        await api.adminCreateWebDAVMount(form);
        onNotify('ok', `Montage WebDAV « ${form.name} » ajouté.`);
      }
      closeForm();
      await load();
      onMountsChanged();
    } catch (err) {
      onApiError(err, "Enregistrement du montage WebDAV impossible.");
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(m: WebDAVMountAdmin) {
    if (!window.confirm(`Supprimer le montage WebDAV « ${m.name} » ? (Les fichiers distants ne sont pas touchés.)`)) {
      return;
    }
    try {
      await api.adminDeleteWebDAVMount(m.id);
      onNotify('ok', `Montage WebDAV « ${m.name} » supprimé.`);
      await load();
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Suppression du montage WebDAV impossible.');
    }
  }

  function visibilityBadge(m: WebDAVMountAdmin) {
    if (m.visibility === 'all') {
      return (
        <span className="inline-flex items-center gap-1 rounded-md bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300">
          <Globe className="h-3 w-3" />
          Tous
        </span>
      );
    }
    if (m.visibility === 'user') {
      return (
        <span className="inline-flex items-center gap-1 rounded-md bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300">
          <UserIcon className="h-3 w-3" />
          {m.targetUsername || 'Utilisateur'}
        </span>
      );
    }
    return (
      <span className="inline-flex items-center gap-1 rounded-md bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-slate-300">
        <Lock className="h-3 w-3" />
        Privé
      </span>
    );
  }

  return (
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-3.5 sm:flex-row sm:items-center">
        <div className="flex items-center gap-2.5">
          <div
            className={`flex h-8 w-8 items-center justify-center rounded-lg ${
              webdavMountsEnabled
                ? 'bg-cyan-500/15 text-cyan-400'
                : 'bg-slate-800 text-slate-400'
            }`}
          >
            <Cloud className="h-4 w-4" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold text-white">Stockages externes WebDAV</h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  webdavMountsEnabled
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                {webdavMountsEnabled ? 'Actif' : 'Désactivé'}
              </span>
            </div>
            <p className="text-[11px] text-slate-400">
              Montez un Nextcloud, kDrive, Hetzner Storage Box, Koofr ou une autre instance Cloud — mot de passe chiffré en AES-256-GCM
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 self-start sm:self-auto">
          <button
            type="button"
            disabled={togglingGlobal || loading}
            onClick={handleToggleGlobal}
            className={`inline-flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
              webdavMountsEnabled
                ? 'border-rose-500/35 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20'
                : 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
            } disabled:opacity-50`}
          >
            <span
              className={`h-2 w-2 rounded-full ${
                webdavMountsEnabled ? 'bg-emerald-400' : 'bg-slate-500'
              }`}
            />
            <span>{webdavMountsEnabled ? 'Désactiver' : 'Activer'}</span>
          </button>

          {webdavMountsEnabled && (
            <button
              type="button"
              onClick={openCreate}
              className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400"
            >
              <Plus className="h-4 w-4" />
              <span>Ajouter un WebDAV</span>
            </button>
          )}
        </div>
      </div>

      {!webdavMountsEnabled && (
        <div className="mb-4 flex items-start gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3.5 text-xs text-slate-400">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-slate-500" />
          <p className="leading-relaxed">
            Les montages WebDAV externes sont actuellement{' '}
            <strong className="text-slate-200">désactivés</strong> (aucune requête sortante).
            {mounts.length > 0
              ? ` Vos ${mounts.length} montage(s) enregistré(s) restent sauvegardés et réapparaîtront dès réactivation.`
              : ' Activez ce module uniquement si vous souhaitez monter un espace WebDAV distant.'}
          </p>
        </div>
      )}

      {showForm && webdavMountsEnabled && (
        <form
          onSubmit={handleSubmit}
          className="mb-5 space-y-3.5 rounded-2xl border border-slate-700/80 bg-slate-950/75 p-4"
        >
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold text-white">
              {editing ? `Modifier « ${editing.name} »` : 'Nouveau montage WebDAV externe'}
            </h3>
            <button
              type="button"
              onClick={closeForm}
              className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-[11px] text-slate-400">
              <span>Nom dans la barre latérale</span>
              <input
                type="text"
                required
                placeholder="ex. Nextcloud Maison, Hetzner Box"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </label>

            <label className="space-y-1 text-[11px] text-slate-400">
              <span>Sous-dossier racine (optionnel)</span>
              <input
                type="text"
                placeholder="ex. Documents/Partage"
                value={form.basePath}
                onChange={(e) => {
                  setForm({ ...form, basePath: e.target.value });
                  setTestOk(false);
                }}
                className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </label>
          </div>

          <label className="block space-y-1 text-[11px] text-slate-400">
            <span>URL WebDAV (http:// ou https://)</span>
            <input
              type="url"
              required
              placeholder="https://nextcloud.exemple.fr/remote.php/dav/files/alice"
              value={form.endpoint}
              onChange={(e) => {
                setForm({ ...form, endpoint: e.target.value });
                setTestOk(false);
              }}
              className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
          </label>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-[11px] text-slate-400">
              <span>Identifiant</span>
              <input
                type="text"
                autoComplete="off"
                placeholder="ex. alice"
                value={form.username}
                onChange={(e) => {
                  setForm({ ...form, username: e.target.value });
                  setTestOk(false);
                }}
                className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </label>

            <label className="space-y-1 text-[11px] text-slate-400">
              <span>
                Mot de passe / mot de passe d&apos;app{' '}
                {editing?.hasPassword ? '(laisser vide pour conserver)' : ''}
              </span>
              <input
                type="password"
                autoComplete="new-password"
                placeholder={editing?.hasPassword ? '••••••••••••' : 'Mot de passe WebDAV'}
                value={form.password}
                onChange={(e) => {
                  setForm({ ...form, password: e.target.value });
                  setTestOk(false);
                }}
                className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </label>
          </div>

          {/* Visibilité */}
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-[11px] text-slate-400">
              <span>Qui peut voir ce montage ?</span>
              <select
                value={form.visibility}
                onChange={(e) =>
                  setForm({
                    ...form,
                    visibility: e.target.value as S3Visibility,
                    targetUserId: e.target.value === 'user' ? form.targetUserId : null,
                  })
                }
                className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="private">Privé (administrateur uniquement)</option>
                <option value="all">Tous les utilisateurs</option>
                <option value="user">Un utilisateur en particulier</option>
              </select>
            </label>

            {form.visibility === 'user' && (
              <label className="space-y-1 text-[11px] text-slate-400">
                <span>Utilisateur autorisé</span>
                <select
                  required
                  value={form.targetUserId ?? ''}
                  onChange={(e) => setForm({ ...form, targetUserId: e.target.value || null })}
                  className="w-full rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  <option value="">— Choisir un utilisateur —</option>
                  {users.map((u) => (
                    <option key={u.id} value={u.id}>
                      {u.username} ({u.role})
                    </option>
                  ))}
                </select>
              </label>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-4 pt-1 text-xs text-slate-300">
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.readOnly}
                onChange={(e) => setForm({ ...form, readOnly: e.target.checked })}
                className="rounded border-slate-600 bg-slate-900 text-sky-500"
              />
              <span>Lecture seule (bloque upload, édition et suppression)</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.skipTlsVerify}
                onChange={(e) => {
                  setForm({ ...form, skipTlsVerify: e.target.checked });
                  setTestOk(false);
                }}
                className="rounded border-slate-600 bg-slate-900 text-sky-500"
              />
              <span>Ignorer certificat TLS auto-signé (LAN uniquement)</span>
            </label>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-800/80 pt-3">
            <button
              type="button"
              onClick={handleTest}
              disabled={testing}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
            >
              {testOk ? (
                <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400" />
              ) : (
                <PlugZap className="h-3.5 w-3.5 text-cyan-400" />
              )}
              <span>
                {testing ? 'Test en cours…' : testOk ? 'Connexion validée' : 'Tester la connexion'}
              </span>
            </button>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={closeForm}
                className="rounded-xl border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={saving}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
              >
                {saving ? 'Enregistrement…' : editing ? 'Mettre à jour' : 'Ajouter le montage'}
              </button>
            </div>
          </div>
        </form>
      )}

      {loading ? (
        <div className="py-5 text-center text-xs text-slate-400">Chargement…</div>
      ) : mounts.length === 0 ? (
        <div className="py-4 text-center text-xs text-slate-500">
          Aucun montage WebDAV externe configuré.
        </div>
      ) : (
        <div className="divide-y divide-slate-800/70">
          {mounts.map((m) => (
            <div
              key={m.id}
              className="flex flex-col justify-between gap-3 py-3 sm:flex-row sm:items-center"
            >
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span
                    className={`text-sm font-medium ${m.enabled ? 'text-white' : 'text-slate-400 line-through'}`}
                  >
                    {m.name}
                  </span>
                  {!m.enabled && (
                    <span className="rounded-md bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-300">
                      En pause
                    </span>
                  )}
                  {visibilityBadge(m)}
                  {m.readOnly && (
                    <span className="rounded-md bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-slate-300">
                      Lecture seule
                    </span>
                  )}
                </div>
                <div className="truncate font-mono text-[11px] text-slate-400">
                  {m.endpoint}
                  {m.basePath ? `/${m.basePath}` : ''}
                  {m.username ? ` · ${m.username}` : ''}
                </div>
              </div>

              <div className="flex items-center gap-1 self-end sm:self-auto">
                <button
                  type="button"
                  title={m.enabled ? 'Mettre en pause' : 'Réactiver'}
                  onClick={() => handleToggleMount(m)}
                  className="rounded-lg p-2 text-slate-400 hover:bg-slate-800 hover:text-white"
                >
                  {m.enabled ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4 text-emerald-400" />}
                </button>
                <button
                  type="button"
                  title="Modifier"
                  onClick={() => openEdit(m)}
                  className="rounded-lg p-2 text-slate-400 hover:bg-slate-800 hover:text-white"
                >
                  <Pencil className="h-4 w-4" />
                </button>
                <button
                  type="button"
                  title="Supprimer"
                  onClick={() => handleDelete(m)}
                  className="rounded-lg p-2 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
