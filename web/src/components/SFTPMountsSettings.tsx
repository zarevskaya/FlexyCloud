import { FormEvent, useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  Fingerprint,
  Globe,
  Lock,
  Pause,
  Pencil,
  Play,
  PlugZap,
  Plus,
  Server,
  ShieldAlert,
  Trash2,
  User as UserIcon,
  X,
} from 'lucide-react';
import {
  AdminUserSummary,
  api,
  S3Visibility,
  SFTPMountAdmin,
  SFTPMountPayload,
} from '../api/client';

interface SFTPMountsSettingsProps {
  users: AdminUserSummary[];
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const emptyForm = (): SFTPMountPayload => ({
  name: '',
  host: '',
  port: 22,
  username: '',
  basePath: '/',
  authType: 'key',
  secret: '',
  passphrase: '',
  hostFingerprint: '',
  readOnly: false,
  enabled: true,
  visibility: 'private',
  targetUserId: null,
});

export function SFTPMountsSettings({
  users,
  onMountsChanged,
  onNotify,
  onApiError,
}: SFTPMountsSettingsProps) {
  const [sftpEnabled, setSftpEnabled] = useState(false);
  const [togglingGlobal, setTogglingGlobal] = useState(false);
  const [mounts, setMounts] = useState<SFTPMountAdmin[]>([]);
  const [loading, setLoading] = useState(true);

  const [editing, setEditing] = useState<SFTPMountAdmin | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState<SFTPMountPayload>(emptyForm);
  const [probing, setProbing] = useState(false);
  const [probedKeyType, setProbedKeyType] = useState<string>('');
  const [fpConfirmed, setFpConfirmed] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testOk, setTestOk] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.adminListSFTPMounts();
      setSftpEnabled(Boolean(res.sftpEnabled));
      setMounts(res.mounts ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des montages SFTP impossible.');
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
      const res = await api.adminToggleSFTPGlobal(!sftpEnabled);
      setSftpEnabled(res.sftpEnabled);
      if (!res.sftpEnabled) setShowForm(false);
      onNotify(
        'ok',
        res.sftpEnabled
          ? 'Stockages externes SFTP activés.'
          : 'Stockages externes SFTP désactivés (tous les montages SFTP sont coupés).',
      );
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Changement de statut SFTP impossible.');
    } finally {
      setTogglingGlobal(false);
    }
  }

  async function handleToggleMount(m: SFTPMountAdmin) {
    try {
      const updated = await api.adminToggleSFTPMount(m.id, !m.enabled);
      setMounts((prev) => prev.map((x) => (x.id === m.id ? updated : x)));
      onNotify(
        'ok',
        updated.enabled
          ? `Montage SFTP « ${m.name} » réactivé.`
          : `Montage SFTP « ${m.name} » mis en pause.`,
      );
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Modification du montage SFTP impossible.');
    }
  }

  function openNew() {
    setEditing(null);
    setForm(emptyForm());
    setProbedKeyType('');
    setFpConfirmed(false);
    setTestOk(false);
    setShowForm(true);
  }

  function openEdit(m: SFTPMountAdmin) {
    setEditing(m);
    setForm({
      mountId: m.id,
      name: m.name,
      host: m.host,
      port: m.port || 22,
      username: m.username,
      basePath: m.basePath || '/',
      authType: m.authType,
      secret: '',
      passphrase: '',
      hostFingerprint: m.hostFingerprint,
      readOnly: m.readOnly,
      enabled: m.enabled,
      visibility: m.visibility,
      targetUserId: m.targetUserId ?? null,
    });
    setProbedKeyType('');
    setFpConfirmed(true);
    setTestOk(false);
    setShowForm(true);
  }

  async function handleProbe() {
    if (!form.host.trim()) {
      onNotify('err', "Saisissez d'abord l'hôte et le port SSH.");
      return;
    }
    setProbing(true);
    setTestOk(false);
    try {
      const res = await api.adminProbeSFTP(form.host.trim(), Number(form.port) || 22);
      setForm((f) => ({ ...f, hostFingerprint: res.fingerprint }));
      setProbedKeyType(res.keyType);
      setFpConfirmed(false);
      onNotify('ok', 'Empreinte SSH récupérée — vérifiez-la puis cochez la confirmation.');
    } catch (err) {
      onApiError(err, "Impossible de récupérer l'empreinte SSH.");
    } finally {
      setProbing(false);
    }
  }

  async function handleTest() {
    if (!form.hostFingerprint.trim() || !fpConfirmed) {
      onNotify('err', "Récupérez et confirmez d'abord l'empreinte SSH du serveur.");
      return;
    }
    setTesting(true);
    setTestOk(false);
    try {
      await api.adminTestSFTPMount({
        ...form,
        mountId: editing?.id,
      });
      setTestOk(true);
      onNotify('ok', 'Connexion SFTP réussie et dossier racine accessible !');
    } catch (err) {
      onApiError(err, 'Test de connexion SFTP échoué.');
    } finally {
      setTesting(false);
    }
  }

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (!form.hostFingerprint.trim() || !fpConfirmed) {
      onNotify('err', "Confirmez explicitement l'empreinte SSH avant d'enregistrer.");
      return;
    }
    setSaving(true);
    try {
      const payload: SFTPMountPayload = {
        ...form,
        port: Number(form.port) || 22,
        targetUserId: form.visibility === 'user' ? form.targetUserId : null,
      };
      if (editing) {
        await api.adminUpdateSFTPMount(editing.id, payload);
        onNotify('ok', `Montage SFTP « ${form.name} » mis à jour.`);
      } else {
        await api.adminCreateSFTPMount(payload);
        onNotify('ok', `Montage SFTP « ${form.name} » ajouté.`);
      }
      setShowForm(false);
      setEditing(null);
      await load();
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Enregistrement du montage SFTP impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(m: SFTPMountAdmin) {
    if (!window.confirm(`Retirer le montage SFTP « ${m.name} » ? (Les fichiers distants ne seront pas supprimés.)`)) {
      return;
    }
    try {
      await api.adminDeleteSFTPMount(m.id);
      onNotify('ok', `Montage SFTP « ${m.name} » retiré.`);
      await load();
      onMountsChanged();
    } catch (err) {
      onApiError(err, 'Suppression du montage SFTP impossible.');
    }
  }

  function visibilityBadge(m: SFTPMountAdmin) {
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
              sftpEnabled ? 'bg-indigo-500/15 text-indigo-400' : 'bg-slate-800 text-slate-400'
            }`}
          >
            <Server className="h-4 w-4" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold text-white">Stockages externes SFTP (SSH)</h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  sftpEnabled
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                {sftpEnabled ? 'Actif' : 'Désactivé'}
              </span>
            </div>
            <p className="text-[11px] text-slate-400">
              Montez un serveur SSH/SFTP dans la barre latérale — empreinte SHA-256 épinglée,
              désactivé par défaut
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 self-start sm:self-auto">
          <button
            type="button"
            disabled={togglingGlobal || loading}
            onClick={handleToggleGlobal}
            className={`inline-flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
              sftpEnabled
                ? 'border-rose-500/35 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20'
                : 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
            } disabled:opacity-50`}
          >
            <span
              className={`h-2 w-2 rounded-full ${sftpEnabled ? 'bg-emerald-400' : 'bg-slate-500'}`}
            />
            <span>{sftpEnabled ? 'Désactiver SFTP' : 'Activer SFTP'}</span>
          </button>
          {sftpEnabled && (
            <button
              type="button"
              onClick={openNew}
              className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Monter un SFTP</span>
            </button>
          )}
        </div>
      </div>

      {!sftpEnabled && !loading && (
        <div className="mb-4 flex items-start gap-2.5 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3.5 text-xs text-slate-400">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-slate-500" />
          <p className="leading-relaxed">
            Les stockages externes SFTP sont actuellement{' '}
            <strong className="text-slate-200">désactivés</strong> (aucune connexion SSH sortante ni
            accès utilisateur). Activez l&apos;option ci-dessus si vous souhaitez monter un dossier
            distant par SFTP.
          </p>
        </div>
      )}

      {showForm && (
        <form
          onSubmit={handleSave}
          className="mb-5 space-y-3.5 rounded-xl border border-slate-700/80 bg-slate-950/60 p-4"
        >
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold text-white">
              {editing ? `Modifier « ${editing.name} »` : 'Nouveau montage SFTP'}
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
                placeholder="ex. NAS Médias"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div className="grid grid-cols-[1fr_90px] gap-2">
              <div>
                <label className="mb-1 block text-[11px] font-medium text-slate-300">
                  Hôte / IP SSH *
                </label>
                <input
                  type="text"
                  required
                  placeholder="192.168.1.50"
                  value={form.host}
                  onChange={(e) => {
                    setForm((f) => ({ ...f, host: e.target.value }));
                    setFpConfirmed(false);
                  }}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11px] font-medium text-slate-300">Port</label>
                <input
                  type="number"
                  min={1}
                  max={65535}
                  value={form.port}
                  onChange={(e) => {
                    setForm((f) => ({ ...f, port: Number(e.target.value) || 22 }));
                    setFpConfirmed(false);
                  }}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Utilisateur SSH *
              </label>
              <input
                type="text"
                required
                placeholder="ex. backup"
                value={form.username}
                onChange={(e) => setForm((f) => ({ ...f, username: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-300">
                Dossier racine confiné
              </label>
              <input
                type="text"
                placeholder="/srv/partage"
                value={form.basePath}
                onChange={(e) => setForm((f) => ({ ...f, basePath: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
          </div>

          {/* Empreinte SSH explicite */}
          <div className="space-y-2 rounded-xl border border-indigo-500/25 bg-indigo-500/5 p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label className="flex items-center gap-1.5 text-[11px] font-semibold text-indigo-200">
                <Fingerprint className="h-3.5 w-3.5 text-indigo-400" />
                <span>Empreinte d&apos;hôte SSH (SHA-256) *</span>
              </label>
              <button
                type="button"
                disabled={probing}
                onClick={handleProbe}
                className="rounded-lg border border-indigo-500/40 bg-indigo-500/15 px-2.5 py-1 text-[11px] font-medium text-indigo-200 hover:bg-indigo-500/25 disabled:opacity-60"
              >
                {probing ? 'Récupération…' : "Récupérer l'empreinte SSH"}
              </button>
            </div>
            <input
              type="text"
              required
              placeholder="SHA256:..."
              value={form.hostFingerprint}
              onChange={(e) => {
                setForm((f) => ({ ...f, hostFingerprint: e.target.value }));
                setFpConfirmed(false);
              }}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-indigo-500 focus:outline-none"
            />
            {form.hostFingerprint && (
              <label className="flex cursor-pointer items-center gap-2 text-[11px] text-slate-300">
                <input
                  type="checkbox"
                  checked={fpConfirmed}
                  onChange={(e) => setFpConfirmed(e.target.checked)}
                  className="rounded border-slate-600 bg-slate-900 accent-indigo-500"
                />
                <span>
                  Je confirme cette empreinte SSH
                  {probedKeyType ? ` (${probedKeyType})` : ''} — toute autre clé sera refusée.
                </span>
              </label>
            )}
          </div>

          {/* Authentification SSH */}
          <div className="space-y-2.5">
            <div className="flex gap-2">
              <button
                type="button"
                onClick={() => setForm((f) => ({ ...f, authType: 'key', secret: '' }))}
                className={`rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                  form.authType === 'key'
                    ? 'border-sky-500 bg-sky-500/15 text-white'
                    : 'border-slate-700 text-slate-400 hover:text-slate-200'
                }`}
              >
                Clé privée SSH (recommandé)
              </button>
              <button
                type="button"
                onClick={() => setForm((f) => ({ ...f, authType: 'password', secret: '', passphrase: '' }))}
                className={`rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                  form.authType === 'password'
                    ? 'border-sky-500 bg-sky-500/15 text-white'
                    : 'border-slate-700 text-slate-400 hover:text-slate-200'
                }`}
              >
                Mot de passe
              </button>
            </div>

            {form.authType === 'key' ? (
              <div className="space-y-2">
                <textarea
                  rows={4}
                  required={!editing}
                  placeholder={
                    editing
                      ? 'Laisser vide pour conserver la clé privée chiffrée actuelle'
                      : '-----BEGIN OPENSSH PRIVATE KEY-----\n...'
                  }
                  value={form.secret}
                  onChange={(e) => setForm((f) => ({ ...f, secret: e.target.value }))}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-[11px] text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <input
                  type="password"
                  placeholder="Passphrase de la clé (optionnel)"
                  value={form.passphrase}
                  onChange={(e) => setForm((f) => ({ ...f, passphrase: e.target.value }))}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
            ) : (
              <input
                type="password"
                required={!editing}
                placeholder={
                  editing
                    ? '•••••••• (laisser vide pour conserver le mot de passe actuel)'
                    : 'Mot de passe SSH'
                }
                value={form.secret}
                onChange={(e) => setForm((f) => ({ ...f, secret: e.target.value }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            )}
          </div>

          {/* Visibilité + lecture seule */}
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

          <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-300">
            <input
              type="checkbox"
              checked={form.readOnly}
              onChange={(e) => setForm((f) => ({ ...f, readOnly: e.target.checked }))}
              className="rounded border-slate-600 bg-slate-900 accent-sky-500"
            />
            <span>Lecture seule</span>
          </label>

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
                <PlugZap className="h-3.5 w-3.5 text-indigo-400" />
              )}
              <span>
                {testing ? 'Test en cours…' : testOk ? 'Connexion validée' : 'Tester la connexion'}
              </span>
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

      {loading ? (
        <div className="py-5 text-center text-xs text-slate-400">Chargement…</div>
      ) : mounts.length === 0 ? (
        <div className="py-4 text-center text-xs text-slate-500">
          Aucun stockage SFTP configuré.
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
                  {m.username}@{m.host}:{m.port}
                  {m.basePath}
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
