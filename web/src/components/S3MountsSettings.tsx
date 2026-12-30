import { FormEvent, useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  Database,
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
  S3MountAdmin,
  S3MountPayload,
  S3Visibility,
} from '../api/client';

interface S3MountsSettingsProps {
  users: AdminUserSummary[];
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const emptyForm = (): S3MountPayload => ({
  name: '',
  endpoint: '',
  bucket: '',
  region: 'us-east-1',
  prefix: '',
  accessKey: '',
  secretKey: '',
  pathStyle: true,
  skipTlsVerify: false,
  readOnly: false,
  enabled: true,
  visibility: 'private',
  targetUserId: null,
});

export function S3MountsSettings({
  users,
  onMountsChanged,
  onNotify,
  onApiError,
}: S3MountsSettingsProps) {
  const [s3Enabled, setS3Enabled] = useState(false);
  const [togglingGlobal, setTogglingGlobal] = useState(false);
  const [mounts, setMounts] = useState<S3MountAdmin[]>([]);
  const [loading, setLoading] = useState(true);

  const [editing, setEditing] = useState<S3MountAdmin | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState<S3MountPayload>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testOk, setTestOk] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.adminListS3Mounts();
      setS3Enabled(Boolean(res.s3Enabled));
      setMounts(res.mounts ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des montages S3 impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  async function handleToggleGlobal() {
    if (togglingGlobal) return;
    setTogglingGlobal(true);
    try {
      const res = await api.adminToggleS3Global(!s3Enabled);
      setS3Enabled(res.s3Enabled);
      if (!res.s3Enabled) setShowForm(false);
      onNotify(
        'ok',
        res.s3Enabled
          ? 'Stockages externes S3 activés.'
          : 'Stockages externes S3 désactivés (tous les montages sont coupés).',
      );
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Changement de statut S3 impossible.');
    } finally {
      setTogglingGlobal(false);
    }
  }

  async function handleToggleMount(m: S3MountAdmin) {
    try {
      const updated = await api.adminToggleS3Mount(m.id, !m.enabled);
      setMounts((prev) => prev.map((x) => (x.id === m.id ? updated : x)));
      onNotify(
        'ok',
        updated.enabled
          ? `Montage « ${m.name} » réactivé.`
          : `Montage « ${m.name} » mis en pause (config conservée).`,
      );
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Modification du montage impossible.');
    }
  }

  useEffect(() => {
    void load();
  }, [load]);

  function openNew() {
    setEditing(null);
    setForm(emptyForm());
    setTestOk(false);
    setShowForm(true);
  }

  function openEdit(m: S3MountAdmin) {
    setEditing(m);
    setForm({
      mountId: m.id,
      name: m.name,
      endpoint: m.endpoint,
      bucket: m.bucket,
      region: m.region || 'us-east-1',
      prefix: m.prefix || '',
      accessKey: m.accessKey,
      secretKey: '',
      pathStyle: m.pathStyle,
      skipTlsVerify: m.skipTlsVerify,
      readOnly: m.readOnly,
      enabled: m.enabled,
      visibility: m.visibility,
      targetUserId: m.targetUserId ?? null,
    });
    setTestOk(false);
    setShowForm(true);
  }

  async function handleTest() {
    setTesting(true);
    setTestOk(false);
    try {
      await api.adminTestS3Mount({
        ...form,
        mountId: editing?.id,
      });
      setTestOk(true);
      onNotify('ok', 'Connexion S3 réussie !');
    } catch (err) {
      onApiError(err, 'Test de connexion S3 échoué.');
    } finally {
      setTesting(false);
    }
  }

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      const payload: S3MountPayload = {
        ...form,
        targetUserId: form.visibility === 'user' ? form.targetUserId : null,
      };
      if (editing) {
        await api.adminUpdateS3Mount(editing.id, payload);
        onNotify('ok', `Montage S3 « ${form.name} » mis à jour.`);
      } else {
        await api.adminCreateS3Mount(payload);
        onNotify('ok', `Montage S3 « ${form.name} » ajouté.`);
      }
      setShowForm(false);
      setEditing(null);
      await load();
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Enregistrement du montage S3 impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(m: S3MountAdmin) {
    if (!window.confirm(`Retirer le montage S3 « ${m.name} » ? (Les fichiers du bucket ne seront pas supprimés.)`)) {
      return;
    }
    try {
      await api.adminDeleteS3Mount(m.id);
      onNotify('ok', `Montage « ${m.name} » retiré (les fichiers du bucket S3 ne sont pas supprimés).`);
      await load();
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Suppression du montage impossible.');
    }
  }

  function visibilityBadge(m: S3MountAdmin) {
    if (m.visibility === 'all') {
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300">
          <Globe className="h-3 w-3" /> Tous
        </span>
      );
    }
    if (m.visibility === 'user') {
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-medium text-sky-300">
          <UserIcon className="h-3 w-3" /> {m.targetUsername || 'Utilisateur'}
        </span>
      );
    }
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-300">
        <Lock className="h-3 w-3" /> Privé
      </span>
    );
  }

  return (
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-3.5 sm:flex-row sm:items-center">
        <div className="flex items-center gap-2.5">
          <div
            className={`flex h-8 w-8 items-center justify-center rounded-lg ${
              s3Enabled ? 'bg-cyan-500/15 text-cyan-400' : 'bg-slate-800 text-slate-400'
            }`}
          >
            <Database className="h-4 w-4" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold text-white">
                Stockages externes S3 (RustFS, MinIO, Garage, R2…)
              </h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  s3Enabled
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                {s3Enabled ? 'Actif' : 'Désactivé'}
              </span>
            </div>
            <p className="text-[11px] text-slate-400">
              Montez des buckets S3 compatibles dans la barre latérale — désactivé par défaut, clés
              chiffrées en AES-256-GCM
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2 self-start sm:self-auto">
          <button
            type="button"
            disabled={togglingGlobal || loading}
            onClick={handleToggleGlobal}
            className={`inline-flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
              s3Enabled
                ? 'border-rose-500/35 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20'
                : 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
            } disabled:opacity-50`}
          >
            <span
              className={`h-2 w-2 rounded-full ${s3Enabled ? 'bg-emerald-400' : 'bg-slate-500'}`}
            />
            <span>{s3Enabled ? 'Désactiver S3' : 'Activer S3'}</span>
          </button>
          {s3Enabled && (
            <button
              type="button"
              onClick={openNew}
              className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Monter un bucket S3</span>
            </button>
          )}
        </div>
      </div>

      {!s3Enabled && !loading && (
        <div className="mb-4 flex items-start gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3.5 text-xs text-slate-400">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-slate-500" />
          <p className="leading-relaxed">
            Les stockages externes S3 sont actuellement{' '}
            <strong className="text-slate-200">désactivés</strong> (aucune requête S3 sortante ni
            accès utilisateur). Activez l&apos;option ci-dessus lorsque vous souhaitez connecter un
            bucket RustFS / MinIO / S3.
          </p>
        </div>
      )}

      {/* Formulaire création / modification */}
      {showForm && (
        <form
          onSubmit={handleSave}
          className="mb-5 space-y-3.5 rounded-xl border border-slate-700/80 bg-slate-950/60 p-4"
        >
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold text-white">
              {editing ? `Modifier « ${editing.name} »` : 'Nouveau montage S3 compatible'}
            </h3>
            <button
              type="button"
              onClick={() => setShowForm(false)}
              className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Nom affiché *
              </label>
              <input
                type="text"
                required
                placeholder="ex. RustFS Photos"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Endpoint S3 *
              </label>
              <input
                type="url"
                required
                placeholder="http://rustfs:9000 ou https://s3.exemple.fr"
                value={form.endpoint}
                onChange={(e) => setForm((f) => ({ ...f, endpoint: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">Bucket *</label>
              <input
                type="text"
                required
                placeholder="mon-bucket"
                value={form.bucket}
                onChange={(e) => setForm((f) => ({ ...f, bucket: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="mb-1 block text-[11px] font-medium text-slate-300">Région</label>
                <input
                  type="text"
                  placeholder="us-east-1"
                  value={form.region}
                  onChange={(e) => setForm((f) => ({ ...f, region: e.target.value }))}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11px] font-medium text-slate-300">
                  Préfixe (optionnel)
                </label>
                <input
                  type="text"
                  placeholder="photos/"
                  value={form.prefix}
                  onChange={(e) => setForm((f) => ({ ...f, prefix: e.target.value }))}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Access Key *
              </label>
              <input
                type="text"
                required
                placeholder="Clé d'accès S3"
                value={form.accessKey}
                onChange={(e) => setForm((f) => ({ ...f, accessKey: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Secret Key {editing ? '(laisser vide pour conserver)' : '*'}
              </label>
              <input
                type="password"
                required={!editing}
                placeholder={editing ? '•••••••• (inchangée si vide)' : 'Clé secrète S3'}
                value={form.secretKey}
                onChange={(e) => setForm((f) => ({ ...f, secretKey: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
          </div>

          {/* Visibilité (Privé / Tous / Utilisateur spécifique) */}
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Visibilité &amp; accès
              </label>
              <select
                value={form.visibility}
                onChange={(e) => {
                  const v = e.target.value as S3Visibility;
                  setForm((f) => ({
                    ...f,
                    visibility: v,
                    targetUserId: v === 'user' ? f.targetUserId || users[0]?.id || null : null,
                  }));
                }}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="private">Privé (administrateur uniquement)</option>
                <option value="all">Tous les utilisateurs</option>
                <option value="user">Un utilisateur en particulier</option>
              </select>
            </div>
            {form.visibility === 'user' && (
              <div>
                <label className="mb-1 block text-[11px] font-medium text-slate-300">
                  Utilisateur autorisé
                </label>
                <select
                  required
                  value={form.targetUserId ?? ''}
                  onChange={(e) => setForm((f) => ({ ...f, targetUserId: e.target.value || null }))}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  {users.map((u) => (
                    <option key={u.id} value={u.id}>
                      {u.username} ({u.role === 'admin' ? 'Admin' : 'Utilisateur'})
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>

          {/* Options */}
          <div className="flex flex-wrap gap-x-5 gap-y-2 pt-1 text-xs text-slate-300">
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.pathStyle}
                onChange={(e) => setForm((f) => ({ ...f, pathStyle: e.target.checked }))}
                className="rounded border-slate-600 bg-slate-900 accent-sky-500"
              />
              <span>Path-style (recommandé pour RustFS / MinIO / Garage)</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.readOnly}
                onChange={(e) => setForm((f) => ({ ...f, readOnly: e.target.checked }))}
                className="rounded border-slate-600 bg-slate-900 accent-sky-500"
              />
              <span>Lecture seule</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.skipTlsVerify}
                onChange={(e) => setForm((f) => ({ ...f, skipTlsVerify: e.target.checked }))}
                className="rounded border-slate-600 bg-slate-900 accent-amber-500"
              />
              <span className="text-slate-400">Ignorer certificat TLS (LAN auto-signé)</span>
            </label>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-800/80 pt-3">
            <button
              type="button"
              disabled={testing}
              onClick={handleTest}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
            >
              {testOk ? (
                <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400" />
              ) : (
                <PlugZap className="h-3.5 w-3.5 text-cyan-400" />
              )}
              <span>{testing ? 'Test en cours…' : testOk ? 'Connexion validée' : 'Tester la connexion'}</span>
            </button>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setShowForm(false)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={saving}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-60"
              >
                {saving ? 'Enregistrement…' : editing ? 'Mettre à jour' : 'Ajouter le montage'}
              </button>
            </div>
          </div>
        </form>
      )}

      {/* Liste des montages configurés */}
      {loading ? (
        <div className="py-5 text-center text-xs text-slate-400">Chargement…</div>
      ) : mounts.length === 0 ? (
        <div className="py-4 text-center text-xs text-slate-500">
          Aucun stockage S3 externe configuré. Cliquez sur « Monter un bucket S3 » pour connecter
          RustFS, MinIO, Garage ou un autre service S3 compatible.
        </div>
      ) : (
        <div className="divide-y divide-slate-800/70">
          {mounts.map((m) => (
            <div
              key={m.id}
              className="flex flex-col justify-between gap-2.5 py-3 sm:flex-row sm:items-center"
            >
              <div className={`min-w-0 ${!m.enabled ? 'opacity-60' : ''}`}>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-xs font-semibold text-white">{m.name}</span>
                  {!m.enabled && (
                    <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-400">
                      En pause
                    </span>
                  )}
                  {visibilityBadge(m)}
                  {m.readOnly && (
                    <span className="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-medium text-amber-300">
                      Lecture seule
                    </span>
                  )}
                </div>
                <div className="mt-0.5 truncate font-mono text-[11px] text-slate-400">
                  {m.endpoint}/{m.bucket}
                  {m.prefix ? `/${m.prefix}` : ''}
                </div>
              </div>
              <div className="flex items-center gap-1 self-end sm:self-auto">
                <button
                  type="button"
                  title={m.enabled ? 'Mettre en pause ce montage' : 'Réactiver ce montage'}
                  onClick={() => void handleToggleMount(m)}
                  className={`rounded-lg p-2 transition ${
                    m.enabled
                      ? 'text-slate-400 hover:bg-amber-500/12 hover:text-amber-300'
                      : 'text-emerald-400 hover:bg-emerald-500/12'
                  }`}
                >
                  {m.enabled ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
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
                  title="Retirer ce montage"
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
