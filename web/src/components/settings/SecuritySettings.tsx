import { FormEvent, useCallback, useEffect, useState } from 'react';
import QRCode from 'qrcode';
import { Check, Copy, KeyRound, Laptop, ShieldCheck, ShieldOff } from 'lucide-react';
import { api, SessionView, User } from '../../api/client';
import { formatDate } from '../../utils/format';
import { WebDAVSection } from '../WebDAVSection';
import { PasskeysCard } from './PasskeysCard';
import { ConfirmDialog, SectionHeader, SettingsCard } from './SettingsPrimitives';

interface SecuritySettingsProps {
  user: User;
  onUserUpdated: (patch: Partial<User>) => void;
  onOpenStorage?: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

function shortUA(ua: string): string {
  if (!ua) return 'Navigateur inconnu';
  if (ua.includes('Firefox')) return 'Firefox';
  if (ua.includes('Edg/')) return 'Microsoft Edge';
  if (ua.includes('Chrome')) return 'Chrome / Chromium';
  if (ua.includes('Safari')) return 'Safari';
  return ua.slice(0, 48);
}

export function SecuritySettings({
  user,
  onUserUpdated,
  onOpenStorage,
  onNotify,
  onApiError,
}: SecuritySettingsProps) {
  // Mot de passe
  const [curPass, setCurPass] = useState('');
  const [newPass, setNewPass] = useState('');
  const [confirmPass, setConfirmPass] = useState('');
  const [savingPass, setSavingPass] = useState(false);

  // 2FA TOTP
  const [totpPass, setTotpPass] = useState('');
  const [totpSecret, setTotpSecret] = useState<string | null>(null);
  const [totpQR, setTotpQR] = useState<string | null>(null);
  const [totpCode, setTotpCode] = useState('');
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePass, setDisablePass] = useState('');
  const [disableCode, setDisableCode] = useState('');
  const [totpBusy, setTotpBusy] = useState(false);
  const [copiedRecovery, setCopiedRecovery] = useState(false);

  // Sessions
  const [sessions, setSessions] = useState<SessionView[]>([]);
  const [loadingSessions, setLoadingSessions] = useState(true);
  const [confirmRevokeAll, setConfirmRevokeAll] = useState(false);
  const [revokingAll, setRevokingAll] = useState(false);

  const loadSessions = useCallback(async () => {
    setLoadingSessions(true);
    try {
      const res = await api.listSessions();
      setSessions(res.sessions ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des sessions impossible.');
    } finally {
      setLoadingSessions(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void loadSessions();
  }, [loadSessions]);

  const passTooShort = newPass.length > 0 && newPass.length < 12;
  const passMismatch = confirmPass.length > 0 && newPass !== confirmPass;

  async function handlePasswordSubmit(e: FormEvent) {
    e.preventDefault();
    if (newPass.length < 12) {
      onNotify('err', 'Le nouveau mot de passe doit contenir au moins 12 caractères.');
      return;
    }
    if (newPass !== confirmPass) {
      onNotify('err', 'Les deux mots de passe ne correspondent pas.');
      return;
    }
    setSavingPass(true);
    try {
      await api.changePassword(curPass, newPass);
      setCurPass('');
      setNewPass('');
      setConfirmPass('');
      onNotify('ok', 'Mot de passe mis à jour. Les autres appareils ont été déconnectés.');
      await loadSessions();
    } catch (err) {
      onApiError(err, 'Changement de mot de passe impossible.');
    } finally {
      setSavingPass(false);
    }
  }

  async function handleStartTOTP(e: FormEvent) {
    e.preventDefault();
    setTotpBusy(true);
    try {
      const res = await api.totpSetup(totpPass);
      const qrDataUrl = await QRCode.toDataURL(res.otpauthUrl, {
        width: 200,
        margin: 2,
        color: { dark: '#0f172a', light: '#ffffff' },
      });
      setTotpSecret(res.secret);
      setTotpQR(qrDataUrl);
      setTotpPass('');
    } catch (err) {
      onApiError(err, 'Impossible de démarrer la configuration 2FA.');
    } finally {
      setTotpBusy(false);
    }
  }

  async function handleEnableTOTP(e: FormEvent) {
    e.preventDefault();
    setTotpBusy(true);
    try {
      const res = await api.totpEnable(totpCode.trim());
      setRecoveryCodes(res.recoveryCodes);
      setTotpSecret(null);
      setTotpQR(null);
      setTotpCode('');
      onUserUpdated({ totpEnabled: true });
      onNotify('ok', 'Double authentification activée ! Enregistrez vos codes de secours.');
      await loadSessions();
    } catch (err) {
      onApiError(err, 'Code 2FA invalide.');
    } finally {
      setTotpBusy(false);
    }
  }

  async function handleDisableTOTP(e: FormEvent) {
    e.preventDefault();
    setTotpBusy(true);
    try {
      await api.totpDisable(disablePass, disableCode.trim());
      setDisablePass('');
      setDisableCode('');
      setRecoveryCodes(null);
      onUserUpdated({ totpEnabled: false });
      onNotify('ok', 'Double authentification désactivée.');
    } catch (err) {
      onApiError(err, 'Désactivation 2FA impossible.');
    } finally {
      setTotpBusy(false);
    }
  }

  async function handleRevokeSession(id: string) {
    try {
      await api.revokeSession(id);
      onNotify('ok', 'Session déconnectée.');
      await loadSessions();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

  async function handleRevokeOthers() {
    setRevokingAll(true);
    try {
      await api.revokeOtherSessions();
      setConfirmRevokeAll(false);
      onNotify('ok', 'Tous les autres appareils ont été déconnectés.');
      await loadSessions();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    } finally {
      setRevokingAll(false);
    }
  }

  return (
    <div className="space-y-5">
      <SectionHeader
        title="Sécurité & Accès"
        description="Protégez votre compte avec un mot de passe robuste, la double authentification et le suivi de vos sessions."
      />

      <div className="grid gap-5 lg:grid-cols-2">
        {/* Mot de passe */}
        <SettingsCard
          icon={<KeyRound className="h-4 w-4" />}
          title="Mot de passe"
          description="Déconnecte automatiquement vos autres appareils."
        >
          <form onSubmit={handlePasswordSubmit} className="space-y-3">
            <div>
              <input
                type="password"
                required
                autoComplete="current-password"
                placeholder="Mot de passe actuel"
                value={curPass}
                onChange={(e) => setCurPass(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <input
                type="password"
                required
                minLength={12}
                autoComplete="new-password"
                placeholder="Nouveau mot de passe (12 car. min.)"
                value={newPass}
                onChange={(e) => setNewPass(e.target.value)}
                className={`w-full rounded-xl border bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:outline-none ${
                  passTooShort
                    ? 'border-rose-500/70 focus:border-rose-400'
                    : 'border-slate-700/90 focus:border-sky-500'
                }`}
              />
              {passTooShort && (
                <p className="mt-1 text-[11px] text-rose-400">
                  Minimum 12 caractères ({newPass.length}/12).
                </p>
              )}
            </div>
            <div>
              <input
                type="password"
                required
                minLength={12}
                autoComplete="new-password"
                placeholder="Confirmer le nouveau mot de passe"
                value={confirmPass}
                onChange={(e) => setConfirmPass(e.target.value)}
                className={`w-full rounded-xl border bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:outline-none ${
                  passMismatch
                    ? 'border-rose-500/70 focus:border-rose-400'
                    : 'border-slate-700/90 focus:border-sky-500'
                }`}
              />
              {passMismatch && (
                <p className="mt-1 text-[11px] text-rose-400">
                  Les deux mots de passe ne correspondent pas.
                </p>
              )}
            </div>
            <button
              type="submit"
              disabled={savingPass || passTooShort || passMismatch}
              className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-50"
            >
              {savingPass ? 'Enregistrement…' : 'Changer le mot de passe'}
            </button>
          </form>
        </SettingsCard>

        {/* 2FA TOTP */}
        <SettingsCard
          icon={<ShieldCheck className="h-4 w-4" />}
          iconBgClass={
            user.totpEnabled
              ? 'bg-emerald-500/15 text-emerald-400'
              : 'bg-slate-800 text-slate-400'
          }
          title="Double authentification (2FA)"
          description="Application TOTP (Aegis, Google Authenticator, Bitwarden…)"
          badge={
            <span
              className={`rounded-full px-2.5 py-0.5 text-[10px] font-semibold ${
                user.totpEnabled
                  ? 'bg-emerald-500/15 text-emerald-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {user.totpEnabled ? 'Active' : 'Inactive'}
            </span>
          }
        >
          {recoveryCodes && (
            <div className="mb-4 space-y-2.5 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3.5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-amber-200">
                  Codes de secours (affichés une seule fois)
                </span>
                <button
                  type="button"
                  onClick={() => {
                    void navigator.clipboard.writeText(recoveryCodes.join('\n')).then(() => {
                      setCopiedRecovery(true);
                      window.setTimeout(() => setCopiedRecovery(false), 2000);
                    });
                  }}
                  className="flex items-center gap-1 rounded-lg bg-slate-900/80 px-2 py-1 text-[11px] text-amber-200 hover:bg-slate-900"
                >
                  {copiedRecovery ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                  {copiedRecovery ? 'Copié' : 'Copier'}
                </button>
              </div>
              <div className="grid grid-cols-2 gap-1.5 font-mono text-[11px] text-amber-100">
                {recoveryCodes.map((c) => (
                  <div key={c} className="rounded bg-slate-950/70 px-2 py-1 text-center">
                    {c}
                  </div>
                ))}
              </div>
            </div>
          )}

          {!user.totpEnabled ? (
            !totpSecret ? (
              <form onSubmit={handleStartTOTP} className="space-y-3">
                <p className="text-xs text-slate-400">
                  Saisissez votre mot de passe pour générer un QR code TOTP localement.
                </p>
                <input
                  type="password"
                  required
                  placeholder="Mot de passe actuel"
                  value={totpPass}
                  onChange={(e) => setTotpPass(e.target.value)}
                  className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <button
                  type="submit"
                  disabled={totpBusy}
                  className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-60"
                >
                  {totpBusy ? 'Préparation…' : 'Configurer la 2FA'}
                </button>
              </form>
            ) : (
              <form onSubmit={handleEnableTOTP} className="space-y-3.5">
                <div className="flex flex-col items-center gap-3 rounded-xl border border-slate-800 bg-slate-950 p-4 sm:flex-row">
                  {totpQR && (
                    <img
                      src={totpQR}
                      alt="QR Code 2FA"
                      className="h-32 w-32 rounded-lg bg-white p-1"
                    />
                  )}
                  <div className="min-w-0 space-y-1.5 text-xs">
                    <p className="text-slate-300">
                      Scannez ce QR code ou saisissez la clé manuellement :
                    </p>
                    <code className="block break-all rounded-lg bg-slate-900 px-2.5 py-1.5 font-mono text-[11px] text-sky-300">
                      {totpSecret}
                    </code>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <input
                    type="text"
                    required
                    inputMode="numeric"
                    maxLength={6}
                    placeholder="Code à 6 chiffres"
                    value={totpCode}
                    onChange={(e) => setTotpCode(e.target.value)}
                    className="flex-1 rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                  <button
                    type="submit"
                    disabled={totpBusy}
                    className="rounded-xl bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 transition hover:bg-emerald-400 disabled:opacity-60"
                  >
                    Activer
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setTotpSecret(null);
                      setTotpQR(null);
                    }}
                    className="rounded-xl border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800"
                  >
                    Annuler
                  </button>
                </div>
              </form>
            )
          ) : (
            <form onSubmit={handleDisableTOTP} className="space-y-3">
              <p className="text-xs text-slate-400">
                Pour désactiver la 2FA, confirmez votre mot de passe et un code TOTP (ou de
                secours).
              </p>
              <input
                type="password"
                required
                placeholder="Mot de passe actuel"
                value={disablePass}
                onChange={(e) => setDisablePass(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
              <input
                type="text"
                required
                placeholder="Code à 6 chiffres ou code de secours"
                value={disableCode}
                onChange={(e) => setDisableCode(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
              <button
                type="submit"
                disabled={totpBusy}
                className="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-2 text-xs font-medium text-rose-300 transition hover:bg-rose-500/20 disabled:opacity-60"
              >
                <ShieldOff className="h-3.5 w-3.5" />
                <span>Désactiver la 2FA</span>
              </button>
            </form>
          )}
        </SettingsCard>
      </div>

      {/* Sessions actives */}
      <SettingsCard
        icon={<Laptop className="h-4 w-4" />}
        title="Sessions actives"
        description="Appareils actuellement connectés à votre compte."
        headerRight={
          sessions.length > 1 ? (
            <button
              type="button"
              onClick={() => setConfirmRevokeAll(true)}
              className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-1.5 text-xs font-medium text-rose-300 transition hover:bg-rose-500/20"
            >
              Déconnecter les autres appareils
            </button>
          ) : undefined
        }
      >
        {loadingSessions ? (
          <div className="py-6 text-center text-xs text-slate-400">Chargement…</div>
        ) : (
          <div className="divide-y divide-slate-800/70">
            {sessions.map((s) => (
              <div
                key={s.id}
                className="flex flex-col justify-between gap-2 py-3 sm:flex-row sm:items-center"
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-xs font-medium text-slate-200">
                      {shortUA(s.userAgent)}
                    </span>
                    <span className="font-mono text-[11px] text-slate-500">
                      {s.ip || 'local'}
                    </span>
                    {s.current && (
                      <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300">
                        Cet appareil
                      </span>
                    )}
                  </div>
                  <div className="text-[11px] text-slate-500">
                    Connecté le {formatDate(s.createdAt)} · Dernière activité{' '}
                    {formatDate(s.lastSeenAt)}
                  </div>
                </div>
                {!s.current && (
                  <button
                    type="button"
                    onClick={() => void handleRevokeSession(s.id)}
                    className="self-start rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-300 transition hover:border-rose-500/40 hover:bg-rose-500/10 hover:text-rose-300 sm:self-auto"
                  >
                    Déconnecter
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </SettingsCard>

      {/* Clés d'accès WebAuthn / Passkeys */}
      <PasskeysCard user={user} onNotify={onNotify} onApiError={onApiError} />

      {/* Mots de passe d'application WebDAV */}
      <WebDAVSection
        user={user}
        onOpenServices={onOpenStorage}
        onNotify={onNotify}
        onApiError={onApiError}
      />

      <ConfirmDialog
        open={confirmRevokeAll}
        title="Déconnecter les autres appareils ?"
        description="Toutes les sessions actives en dehors de cet appareil seront immédiatement fermées."
        confirmLabel="Déconnecter"
        tone="danger"
        busy={revokingAll}
        onConfirm={() => void handleRevokeOthers()}
        onCancel={() => setConfirmRevokeAll(false)}
      />
    </div>
  );
}
