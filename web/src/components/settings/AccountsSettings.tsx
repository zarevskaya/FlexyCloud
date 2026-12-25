import { FormEvent, useState } from 'react';
import { Pencil, Trash2, UserPlus, Users } from 'lucide-react';
import { AdminUserSummary, api, User } from '../../api/client';
import { formatBytes } from '../../utils/format';
import { InstanceLimitsCard } from '../BackupAndLimitsSettings';
import { ConfirmDialog, SectionHeader, SettingsCard } from './SettingsPrimitives';

interface AccountsSettingsProps {
  currentUser: User;
  adminUsers: AdminUserSummary[];
  loadingUsers: boolean;
  onRefreshUsers: () => Promise<void>;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const GB = 1024 * 1024 * 1024;

export function AccountsSettings({
  currentUser,
  adminUsers,
  loadingUsers,
  onRefreshUsers,
  onNotify,
  onApiError,
}: AccountsSettingsProps) {
  const [showCreateUser, setShowCreateUser] = useState(false);
  const [newUsername, setNewUsername] = useState('');
  const [newUserPass, setNewUserPass] = useState('');
  const [newUserRole, setNewUserRole] = useState<'user' | 'admin'>('user');
  const [newUserQuotaGB, setNewUserQuotaGB] = useState('');
  const [creatingUser, setCreatingUser] = useState(false);

  const [editUser, setEditUser] = useState<AdminUserSummary | null>(null);
  const [editRole, setEditRole] = useState<'user' | 'admin'>('user');
  const [editQuotaGB, setEditQuotaGB] = useState('');
  const [editPass, setEditPass] = useState('');
  const [savingUser, setSavingUser] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<AdminUserSummary | null>(null);
  const [deletingUser, setDeletingUser] = useState(false);

  async function handleCreateUser(e: FormEvent) {
    e.preventDefault();
    setCreatingUser(true);
    try {
      const quotaVal = newUserQuotaGB.trim() ? Math.round(Number(newUserQuotaGB) * GB) : null;
      await api.adminCreateUser({
        username: newUsername.trim(),
        password: newUserPass,
        role: newUserRole,
        quotaBytes: quotaVal && quotaVal > 0 ? quotaVal : null,
      });
      setShowCreateUser(false);
      setNewUsername('');
      setNewUserPass('');
      setNewUserRole('user');
      setNewUserQuotaGB('');
      onNotify('ok', 'Compte utilisateur créé.');
      await onRefreshUsers();
    } catch (err) {
      onApiError(err, 'Création du compte impossible.');
    } finally {
      setCreatingUser(false);
    }
  }

  function openEditUser(u: AdminUserSummary) {
    setEditUser(u);
    setEditRole(u.role);
    setEditQuotaGB(u.quotaBytes ? String(Number((u.quotaBytes / GB).toFixed(2))) : '');
    setEditPass('');
  }

  async function handleSaveUser(e: FormEvent) {
    e.preventDefault();
    if (!editUser) return;
    setSavingUser(true);
    try {
      const quotaVal = editQuotaGB.trim() ? Math.round(Number(editQuotaGB) * GB) : null;
      await api.adminUpdateUser(editUser.id, {
        role: editRole,
        quotaBytes: quotaVal && quotaVal > 0 ? quotaVal : null,
        password: editPass.trim() ? editPass : undefined,
      });
      setEditUser(null);
      onNotify('ok', `Compte « ${editUser.username} » mis à jour.`);
      await onRefreshUsers();
    } catch (err) {
      onApiError(err, 'Mise à jour du compte impossible.');
    } finally {
      setSavingUser(false);
    }
  }

  async function handleConfirmDeleteUser() {
    if (!deleteTarget) return;
    setDeletingUser(true);
    try {
      await api.adminDeleteUser(deleteTarget.id);
      onNotify('ok', `Compte « ${deleteTarget.username} » supprimé.`);
      setDeleteTarget(null);
      await onRefreshUsers();
    } catch (err) {
      onApiError(err, 'Suppression du compte impossible.');
    } finally {
      setDeletingUser(false);
    }
  }

  return (
    <div className="space-y-5">
      <SectionHeader
        title="Comptes & Limites"
        description="Gérez les utilisateurs, leurs quotas de stockage et les limites globales d’envoi et de corbeille."
      />

      <InstanceLimitsCard onNotify={onNotify} onApiError={onApiError} />

      <SettingsCard
        icon={<Users className="h-4 w-4" />}
        iconBgClass="bg-violet-500/12 text-violet-400"
        title="Utilisateurs & Quotas"
        description="Créez des espaces isolés avec un quota de stockage dédié par personne."
        headerRight={
          <button
            type="button"
            onClick={() => setShowCreateUser(true)}
            className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400"
          >
            <UserPlus className="h-3.5 w-3.5" />
            <span>Nouvel utilisateur</span>
          </button>
        }
      >
        {loadingUsers ? (
          <div className="py-6 text-center text-xs text-slate-400">Chargement…</div>
        ) : (
          <div className="divide-y divide-slate-800/70">
            {adminUsers.map((u) => {
              const pct =
                u.quotaBytes && u.quotaBytes > 0
                  ? Math.min(100, Math.round((u.usedBytes / u.quotaBytes) * 100))
                  : null;
              return (
                <div
                  key={u.id}
                  className="flex flex-col justify-between gap-3 py-3 sm:flex-row sm:items-center"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-medium text-white">{u.username}</span>
                      <span
                        className={`rounded-md px-1.5 py-0.5 text-[10px] font-semibold ${
                          u.role === 'admin'
                            ? 'bg-violet-500/15 text-violet-300'
                            : 'bg-slate-800 text-slate-400'
                        }`}
                      >
                        {u.role === 'admin' ? 'Admin' : 'Utilisateur'}
                      </span>
                      {u.totpEnabled && (
                        <span className="rounded-md bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300">
                          2FA
                        </span>
                      )}
                    </div>
                    <div className="flex items-center gap-2 text-[11px] text-slate-400">
                      <span>
                        {formatBytes(u.usedBytes)} /{' '}
                        {u.quotaBytes ? formatBytes(u.quotaBytes) : 'Illimité'}
                      </span>
                      {pct !== null && (
                        <div className="cloud-progress h-1.5 w-24">
                          <i
                            className={`cloud-progress-fill ${pct > 90 ? 'is-danger' : ''}`}
                            style={{ width: `${pct}%` }}
                          />
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center gap-1 self-end sm:self-auto">
                    <button
                      type="button"
                      title="Modifier rôle / quota / mot de passe"
                      onClick={() => openEditUser(u)}
                      className="rounded-lg p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
                    >
                      <Pencil className="h-4 w-4" />
                    </button>
                    {u.id !== currentUser.id && (
                      <button
                        type="button"
                        title="Supprimer le compte"
                        onClick={() => setDeleteTarget(u)}
                        className="rounded-lg p-2 text-slate-500 transition hover:bg-rose-500/10 hover:text-rose-400"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </SettingsCard>

      {/* Modale Création utilisateur */}
      {showCreateUser && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-slate-950/75 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setShowCreateUser(false);
          }}
        >
          <form
            onSubmit={handleCreateUser}
            className="cloud-modal-in w-full max-w-sm space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl"
          >
            <h2 className="text-base font-semibold text-white">Nouvel utilisateur</h2>
            <input
              type="text"
              required
              autoFocus
              placeholder="Identifiant (ex. marie)"
              value={newUsername}
              onChange={(e) => setNewUsername(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
            <input
              type="password"
              required
              minLength={12}
              placeholder="Mot de passe initial (12 car. min.)"
              value={newUserPass}
              onChange={(e) => setNewUserPass(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">Rôle</label>
                <select
                  value={newUserRole}
                  onChange={(e) => setNewUserRole(e.target.value as 'user' | 'admin')}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  <option value="user">Utilisateur</option>
                  <option value="admin">Admin</option>
                </select>
              </div>
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">Quota (Go)</label>
                <input
                  type="number"
                  step="0.5"
                  min="0.1"
                  placeholder="Illimité"
                  value={newUserQuotaGB}
                  onChange={(e) => setNewUserQuotaGB(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setShowCreateUser(false)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={creatingUser}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {creatingUser ? 'Création…' : 'Créer'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modale Édition utilisateur */}
      {editUser && (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-slate-950/75 px-4 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setEditUser(null);
          }}
        >
          <form
            onSubmit={handleSaveUser}
            className="cloud-modal-in w-full max-w-sm space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl"
          >
            <h2 className="text-base font-semibold text-white">Modifier « {editUser.username} »</h2>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">Rôle</label>
                <select
                  value={editRole}
                  onChange={(e) => setEditRole(e.target.value as 'user' | 'admin')}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  <option value="user">Utilisateur</option>
                  <option value="admin">Admin</option>
                </select>
              </div>
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">Quota (Go)</label>
                <input
                  type="number"
                  step="0.5"
                  min="0.1"
                  placeholder="Illimité"
                  value={editQuotaGB}
                  onChange={(e) => setEditQuotaGB(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">
                Réinitialiser le mot de passe (optionnel)
              </label>
              <input
                type="password"
                minLength={12}
                placeholder="Laisser vide pour ne pas changer"
                value={editPass}
                onChange={(e) => setEditPass(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setEditUser(null)}
                className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={savingUser}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {savingUser ? 'Enregistrement…' : 'Enregistrer'}
              </button>
            </div>
          </form>
        </div>
      )}

      <ConfirmDialog
        open={deleteTarget !== null}
        title={`Supprimer « ${deleteTarget?.username ?? ''} » ?`}
        description="Cette action supprimera définitivement le compte ainsi que tous les fichiers et partages associés. Elle est irréversible."
        confirmLabel="Supprimer le compte"
        tone="danger"
        busy={deletingUser}
        onConfirm={() => void handleConfirmDeleteUser()}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  );
}
