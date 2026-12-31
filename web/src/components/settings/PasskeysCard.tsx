import { FormEvent, useCallback, useEffect, useState } from 'react';
import { Fingerprint, Pencil, Plus, Trash2 } from 'lucide-react';
import { api, ApiError, PasskeyRecord, User } from '../../api/client';
import { formatDate } from '../../utils/format';
import { createPasskeyCredential, isWebAuthnSupported } from '../../utils/webauthn';
import { SettingsCard } from './SettingsPrimitives';

interface PasskeysCardProps {
  user: User;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function PasskeysCard({ user, onNotify, onApiError }: PasskeysCardProps) {
  const [keys, setKeys] = useState<PasskeyRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [adding, setAdding] = useState(false);
  const [newName, setNewName] = useState('');
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editName, setEditName] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<PasskeyRecord | null>(null);
  const [deletePass, setDeletePass] = useState('');
  const [deleting, setDeleting] = useState(false);

  const supported = isWebAuthnSupported();
  const isLocalUser = !user.authProvider || user.authProvider === 'local';

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listPasskeys();
      setKeys(res.passkeys ?? []);
    } catch (err) {
      onApiError(err, "Chargement des clés d'accès impossible.");
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleAdd(e: FormEvent) {
    e.preventDefault();
    if (!supported) {
      onNotify('err', 'WebAuthn / Passkeys non pris en charge par ce navigateur.');
      return;
    }
    setAdding(true);
    try {
      const begin = await api.beginPasskeyRegister();
      const credential = await createPasskeyCredential(begin.options as never);
      const label = newName.trim() || 'Passkey';
      await api.finishPasskeyRegister(begin.sessionId, label, credential);
      setNewName('');
      onNotify('ok', `Passkey « ${label} » enregistrée.`);
      await load();
    } catch (err) {
      if (err instanceof ApiError) {
        onNotify('err', err.message);
      } else if (err instanceof Error && err.name === 'NotAllowedError') {
        onNotify('err', 'Enregistrement annulé ou expiré.');
      } else if (err instanceof Error) {
        onNotify('err', err.message);
      } else {
        onNotify('err', "Impossible d'enregistrer la Passkey.");
      }
    } finally {
      setAdding(false);
    }
  }

  async function handleRename(id: string) {
    const trimmed = editName.trim();
    if (!trimmed) return;
    try {
      await api.renamePasskey(id, trimmed);
      setEditingId(null);
      onNotify('ok', 'Passkey renommée.');
      await load();
    } catch (err) {
      onApiError(err, 'Renommage impossible.');
    }
  }

  async function handleDelete(e: FormEvent) {
    e.preventDefault();
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.deletePasskey(deleteTarget.id, isLocalUser ? deletePass : undefined);
      onNotify('ok', `Passkey « ${deleteTarget.name} » supprimée.`);
      setDeleteTarget(null);
      setDeletePass('');
      await load();
    } catch (err) {
      onApiError(err, 'Suppression impossible.');
    } finally {
      setDeleting(false);
    }
  }

  return (
    <SettingsCard
      icon={<Fingerprint className="h-4 w-4 text-sky-400" />}
      title="Clés d'accès (Passkeys)"
      description="Connectez-vous sans mot de passe via Touch ID, Face ID, Windows Hello ou une clé matérielle FIDO2."
    >
      <div className="space-y-4">
        {!supported ? (
          <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 text-xs text-amber-200">
            Ce navigateur ou contexte (HTTP non-localhost) ne prend pas en charge les Passkeys.
            Utilisez HTTPS ou localhost.
          </div>
        ) : (
          <form onSubmit={handleAdd} className="flex flex-col gap-2 sm:flex-row">
            <input
              type="text"
              maxLength={64}
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="Nom de l'appareil (ex. MacBook, iPhone, YubiKey…)"
              className="flex-1 rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
            <button
              type="submit"
              disabled={adding}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-slate-950 transition hover:bg-sky-400 disabled:opacity-50"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>{adding ? 'En attente de la clé…' : 'Ajouter une Passkey'}</span>
            </button>
          </form>
        )}

        {loading ? (
          <div className="py-4 text-center text-xs text-slate-400">Chargement…</div>
        ) : keys.length === 0 ? (
          <div className="rounded-xl border border-slate-800/80 bg-slate-950/40 px-4 py-5 text-center text-xs text-slate-400">
            Aucune clé d&apos;accès enregistrée pour le moment.
          </div>
        ) : (
          <div className="divide-y divide-slate-800/70 rounded-xl border border-slate-800/80 bg-slate-950/40">
            {keys.map((k) => (
              <div
                key={k.id}
                className="flex flex-col justify-between gap-2 px-3.5 py-3 sm:flex-row sm:items-center"
              >
                <div className="min-w-0 flex-1">
                  {editingId === k.id ? (
                    <div className="flex items-center gap-2">
                      <input
                        type="text"
                        maxLength={64}
                        value={editName}
                        onChange={(e) => setEditName(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') void handleRename(k.id);
                          if (e.key === 'Escape') setEditingId(null);
                        }}
                        autoFocus
                        className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-xs text-white focus:border-sky-500 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={() => void handleRename(k.id)}
                        className="rounded-lg bg-sky-500 px-2.5 py-1 text-xs font-medium text-slate-950"
                      >
                        OK
                      </button>
                      <button
                        type="button"
                        onClick={() => setEditingId(null)}
                        className="rounded-lg border border-slate-700 px-2 py-1 text-xs text-slate-300"
                      >
                        Annuler
                      </button>
                    </div>
                  ) : (
                    <>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="truncate text-xs font-medium text-slate-100">
                          {k.name}
                        </span>
                        {k.backupState && (
                          <span className="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-medium text-sky-300">
                            Synchronisée
                          </span>
                        )}
                      </div>
                      <div className="text-[11px] text-slate-500">
                        Ajoutée le {formatDate(k.createdAt)}
                        {k.lastUsedAt ? ` · Utilisée le ${formatDate(k.lastUsedAt)}` : ' · Jamais utilisée'}
                      </div>
                    </>
                  )}
                </div>

                {editingId !== k.id && (
                  <div className="flex items-center gap-1 self-end sm:self-auto">
                    <button
                      type="button"
                      title="Renommer"
                      onClick={() => {
                        setEditingId(k.id);
                        setEditName(k.name);
                      }}
                      className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      title="Supprimer"
                      onClick={() => {
                        setDeleteTarget(k);
                        setDeletePass('');
                      }}
                      className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-500/10 hover:text-rose-400"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}

        {deleteTarget && (
          <form
            onSubmit={handleDelete}
            className="space-y-2.5 rounded-xl border border-rose-500/30 bg-rose-500/10 p-3.5"
          >
            <div className="text-xs font-medium text-rose-200">
              Supprimer la Passkey « {deleteTarget.name} » ?
            </div>
            {isLocalUser && (
              <input
                type="password"
                required
                value={deletePass}
                onChange={(e) => setDeletePass(e.target.value)}
                placeholder="Confirmez avec votre mot de passe"
                autoFocus
                className="w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-rose-400 focus:outline-none"
              />
            )}
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                className="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
              >
                Annuler
              </button>
              <button
                type="submit"
                disabled={deleting || (isLocalUser && !deletePass)}
                className="rounded-lg bg-rose-500 px-3 py-1.5 text-xs font-medium text-white hover:bg-rose-400 disabled:opacity-50"
              >
                {deleting ? 'Suppression…' : 'Supprimer'}
              </button>
            </div>
          </form>
        )}
      </div>
    </SettingsCard>
  );
}
