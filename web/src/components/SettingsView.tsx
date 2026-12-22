import { FormEvent, useCallback, useEffect, useState } from 'react';
import QRCode from 'qrcode';
import {
  Activity,
  Check,
  Copy,
  Database,
  Download,
  HardDrive,
  KeyRound,
  Laptop,
  LayoutDashboard,
  Palette,
  Pencil,
  RefreshCw,
  ShieldCheck,
  ShieldOff,
  Trash2,
  UserPlus,
  Users,
} from 'lucide-react';
import { AdminUserSummary, api, AuditEntry, Branding, SessionView, User, UserPreferences } from '../api/client';
import { AppearanceSection } from './AppearanceSection';
import { DashboardSettingsSection } from './DashboardSettingsSection';
import { WebDAVSection, WebDAVServiceCard } from './WebDAVSection';
import { S3MountsSettings } from './S3MountsSettings';
import { SFTPMountsSettings } from './SFTPMountsSettings';
import { WebDAVMountsSettings } from './WebDAVMountsSettings';
import { AntivirusSettingsCard, NotificationsSettingsCard } from './AntivirusAndNotifySettings';
import { EncryptedConfigBackupCard, InstanceLimitsCard } from './BackupAndLimitsSettings';
import { formatBytes, formatDate } from '../utils/format';

interface SettingsViewProps {
  user: User;
  prefs: UserPreferences;
  branding: Branding;
  appVersion: string;
  onPrefsChange: (next: UserPreferences) => void;
  onWallpaperChanged: () => void;
  onBrandingChange: (next: Branding) => void;
  onUserUpdated: (patch: Partial<User>) => void;
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

type SettingsTab = 'appearance' | 'dashboard' | 'security' | 'activity' | 'accounts' | 'services';
type ServiceFilter =
  | 'all'
  | 'webdav'
  | 's3'
  | 'sftp'
  | 'webdav-mounts'
  | 'antivirus'
  | 'notifications';

function loadInitialSettingsTab(isAdmin: boolean): SettingsTab {
  try {
    const saved = window.sessionStorage.getItem('cloud.settingsTab');
    if (saved === 'appearance' || saved === 'dashboard' || saved === 'security' || saved === 'activity') {
      return saved;
    }
    if (isAdmin && (saved === 'accounts' || saved === 'services')) return saved;
  } catch {
    // ignore storage errors
  }
  return 'appearance';
}

const GB = 1024 * 1024 * 1024;

function shortUA(ua: string): string {
  if (!ua) return 'Navigateur inconnu';
  if (ua.includes('Firefox')) return 'Firefox';
  if (ua.includes('Edg/')) return 'Microsoft Edge';
  if (ua.includes('Chrome')) return 'Chrome / Chromium';
  if (ua.includes('Safari')) return 'Safari';
  return ua.slice(0, 48);
}

const AUDIT_LABELS: Record<string, string> = {
  'auth.setup': 'Installation initiale',
  'auth.login': 'Connexion',
  'auth.logout': 'Déconnexion',
  'account.password': 'Mot de passe',
  'account.totp.enable': '2FA activée',
  'account.totp.disable': '2FA désactivée',
  'account.sessions.revoke': 'Session révoquée',
  'account.app_password.create': "Mot de passe d'app créé",
  'account.app_password.revoke': "Mot de passe d'app révoqué",
  'admin.branding': 'Apparence instance modifiée',
  'admin.backup.db': 'Sauvegarde base SQLite',
  'admin.backup.config': 'Sauvegarde chiffrée exportée',
  'admin.backup.restore': 'Configuration restaurée',
  'admin.limits.update': "Limites d'envoi / corbeille modifiées",
  'admin.antivirus.update': 'Configuration ClamAV modifiée',
  'admin.notifications.update': 'Notifications modifiées',
  'antivirus.threat': 'Menace bloquée (ClamAV)',
  'antivirus.scan': 'Scan antivirus effectué',
  'admin.webdav.toggle': 'Service WebDAV modifié',
  'webdav.auth': 'Authentification WebDAV',
  'file.create_text': 'Note texte créée',
  'file.edit_text': 'Fichier texte modifié',
  'share.create': 'Partage créé',
  'share.revoke': 'Partage révoqué',
  'share.unlock': 'Déverrouillage partage',
  'share.access': 'Téléchargement partage',
  'trash.purge': 'Purge corbeille',
  'trash.empty': 'Corbeille vidée',
  'trash.auto_purge': 'Purge auto corbeille',
  'admin.user.create': 'Compte créé',
  'admin.user.update': 'Compte modifié',
  'admin.user.delete': 'Compte supprimé',
  'admin.s3.create': 'Montage S3 ajouté',
  'admin.s3.update': 'Montage S3 modifié',
  'admin.s3.delete': 'Montage S3 supprimé',
  'admin.s3.toggle': 'Module S3 modifié',
  'admin.sftp.create': 'Montage SFTP ajouté',
  'admin.sftp.update': 'Montage SFTP modifié',
  'admin.sftp.delete': 'Montage SFTP supprimé',
  'admin.sftp.toggle': 'Module SFTP modifié',
  'admin.webdav_mount.create': 'Montage WebDAV ajouté',
  'admin.webdav_mount.update': 'Montage WebDAV modifié',
  'admin.webdav_mount.delete': 'Montage WebDAV supprimé',
  'admin.webdav_mount.toggle': 'Module WebDAV externe modifié',
};

export function SettingsView({
  user,
  prefs,
  branding,
  appVersion,
  onPrefsChange,
  onWallpaperChanged,
  onBrandingChange,
  onUserUpdated,
  onMountsChanged,
  onNotify,
  onApiError,
}: SettingsViewProps) {
  const [section, setSectionState] = useState<SettingsTab>(() =>
    loadInitialSettingsTab(user.role === 'admin'),
  );
  const [serviceFilter, setServiceFilter] = useState<ServiceFilter>('all');

  function setSection(next: SettingsTab) {
    setSectionState(next);
    try {
      window.sessionStorage.setItem('cloud.settingsTab', next);
    } catch {
      // ignore storage errors
    }
  }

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

  // Journal d'activité & sauvegarde
  const [auditScope, setAuditScope] = useState<'self' | 'all'>(user.role === 'admin' ? 'all' : 'self');
  const [auditEntries, setAuditEntries] = useState<AuditEntry[]>([]);
  const [trashRetentionDays, setTrashRetentionDays] = useState<number>(30);
  const [loadingAudit, setLoadingAudit] = useState(true);
  const [backingUpDB, setBackingUpDB] = useState(false);

  // Admin utilisateurs
  const [adminUsers, setAdminUsers] = useState<AdminUserSummary[]>([]);
  const [loadingUsers, setLoadingUsers] = useState(user.role === 'admin');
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

  const loadAdminUsers = useCallback(async () => {
    if (user.role !== 'admin') return;
    setLoadingUsers(true);
    try {
      const res = await api.adminListUsers();
      setAdminUsers(res.users ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des comptes impossible.');
    } finally {
      setLoadingUsers(false);
    }
  }, [onApiError, user.role]);

  const loadAudit = useCallback(
    async (scope: 'self' | 'all') => {
      setLoadingAudit(true);
      try {
        const res = await api.listAudit(scope, 80);
        setAuditEntries(res.entries ?? []);
        setTrashRetentionDays(res.trashRetentionDays ?? 0);
      } catch (err) {
        onApiError(err, 'Chargement du journal impossible.');
      } finally {
        setLoadingAudit(false);
      }
    },
    [onApiError],
  );

  useEffect(() => {
    void loadSessions();
    void loadAdminUsers();
  }, [loadSessions, loadAdminUsers]);

  useEffect(() => {
    void loadAudit(auditScope);
  }, [auditScope, loadAudit]);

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
    try {
      await api.revokeOtherSessions();
      onNotify('ok', 'Tous les autres appareils ont été déconnectés.');
      await loadSessions();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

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
      await loadAdminUsers();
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
      await loadAdminUsers();
    } catch (err) {
      onApiError(err, 'Mise à jour du compte impossible.');
    } finally {
      setSavingUser(false);
    }
  }

  async function handleDeleteUser(u: AdminUserSummary) {
    if (!window.confirm(`Supprimer définitivement le compte « ${u.username} » et tous ses fichiers ?`)) {
      return;
    }
    try {
      await api.adminDeleteUser(u.id);
      onNotify('ok', `Compte « ${u.username} » supprimé.`);
      await loadAdminUsers();
    } catch (err) {
      onApiError(err, 'Suppression du compte impossible.');
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-base font-semibold text-white">Paramètres</h1>
            <span className="rounded-md border border-slate-700/80 bg-slate-900/80 px-2 py-0.5 font-mono text-[10px] font-medium text-slate-400">
              FlexyCloud v{appVersion}
            </span>
          </div>
          <p className="text-xs text-slate-400">
            Personnalisez l&apos;apparence, sécurisez votre compte et suivez l&apos;activité.
          </p>
        </div>

        {/* Sous-onglets Paramètres */}
        <div className="flex flex-wrap items-center gap-1 rounded-xl border border-slate-800 bg-slate-900/80 p-1">
          <button
            type="button"
            onClick={() => setSection('appearance')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
              section === 'appearance'
                ? 'bg-sky-500 text-slate-950'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Palette className="h-3.5 w-3.5" />
            <span>Apparence</span>
          </button>
          <button
            type="button"
            onClick={() => setSection('dashboard')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
              section === 'dashboard'
                ? 'bg-sky-500 text-slate-950'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <LayoutDashboard className="h-3.5 w-3.5" />
            <span>Tableau de bord</span>
          </button>
          <button
            type="button"
            onClick={() => setSection('security')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
              section === 'security'
                ? 'bg-sky-500 text-slate-950'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <ShieldCheck className="h-3.5 w-3.5" />
            <span>Sécurité</span>
          </button>
          <button
            type="button"
            onClick={() => setSection('activity')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
              section === 'activity'
                ? 'bg-sky-500 text-slate-950'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Activity className="h-3.5 w-3.5" />
            <span>Activité</span>
          </button>
          {user.role === 'admin' && (
            <>
              <span
                aria-hidden="true"
                className="mx-1 hidden h-4 w-px bg-slate-700/80 sm:inline-block"
              />
              <button
                type="button"
                onClick={() => setSection('accounts')}
                className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                  section === 'accounts'
                    ? 'bg-sky-500 text-slate-950'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                <Users className="h-3.5 w-3.5" />
                <span>Comptes</span>
              </button>
              <button
                type="button"
                onClick={() => setSection('services')}
                className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                  section === 'services'
                    ? 'bg-sky-500 text-slate-950'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                <HardDrive className="h-3.5 w-3.5" />
                <span>Stockages &amp; Services</span>
              </button>
            </>
          )}
        </div>
      </div>

      {section === 'appearance' && (
        <AppearanceSection
          user={user}
          prefs={prefs}
          branding={branding}
          onPrefsChange={onPrefsChange}
          onWallpaperChanged={onWallpaperChanged}
          onBrandingChange={onBrandingChange}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}

      {section === 'dashboard' && (
        <DashboardSettingsSection
          user={user}
          prefs={prefs}
          onPrefsChange={onPrefsChange}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}

      {/* Section Sécurité : Mot de passe + 2FA + Sessions actives */}
      {section === 'security' && (
        <div className="space-y-5">
      <div className="grid gap-5 lg:grid-cols-2">
        {/* Carte Mot de passe */}
        <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
          <div className="mb-4 flex items-center gap-2.5 border-b border-slate-800/80 pb-3.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
              <KeyRound className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">Mot de passe</h2>
              <p className="text-[11px] text-slate-400">
                Déconnecte automatiquement vos autres appareils
              </p>
            </div>
          </div>

          <form onSubmit={handlePasswordSubmit} className="space-y-3">
            <input
              type="password"
              required
              autoComplete="current-password"
              placeholder="Mot de passe actuel"
              value={curPass}
              onChange={(e) => setCurPass(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
            <input
              type="password"
              required
              minLength={12}
              autoComplete="new-password"
              placeholder="Nouveau mot de passe (12 car. min.)"
              value={newPass}
              onChange={(e) => setNewPass(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
            <input
              type="password"
              required
              minLength={12}
              autoComplete="new-password"
              placeholder="Confirmer le nouveau mot de passe"
              value={confirmPass}
              onChange={(e) => setConfirmPass(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
            <button
              type="submit"
              disabled={savingPass}
              className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
            >
              {savingPass ? 'Enregistrement…' : 'Changer le mot de passe'}
            </button>
          </form>
        </section>

        {/* Carte 2FA TOTP */}
        <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
          <div className="mb-4 flex items-center justify-between gap-2 border-b border-slate-800/80 pb-3.5">
            <div className="flex items-center gap-2.5">
              <div
                className={`flex h-8 w-8 items-center justify-center rounded-lg ${
                  user.totpEnabled
                    ? 'bg-emerald-500/15 text-emerald-400'
                    : 'bg-slate-800 text-slate-400'
                }`}
              >
                <ShieldCheck className="h-4 w-4" />
              </div>
              <div>
                <h2 className="text-sm font-semibold text-white">Double authentification (2FA)</h2>
                <p className="text-[11px] text-slate-400">
                  Application TOTP (Aegis, Google Authenticator, Bitwarden…)
                </p>
              </div>
            </div>
            <span
              className={`rounded-full px-2.5 py-0.5 text-[10px] font-semibold ${
                user.totpEnabled
                  ? 'bg-emerald-500/15 text-emerald-300'
                  : 'bg-slate-800 text-slate-400'
              }`}
            >
              {user.totpEnabled ? 'Active' : 'Inactive'}
            </span>
          </div>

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
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <button
                  type="submit"
                  disabled={totpBusy}
                  className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
                >
                  {totpBusy ? 'Préparation…' : 'Configurer la 2FA'}
                </button>
              </form>
            ) : (
              <form onSubmit={handleEnableTOTP} className="space-y-3.5">
                <div className="flex flex-col items-center gap-3 rounded-xl border border-slate-800 bg-slate-950 p-4 sm:flex-row">
                  {totpQR && (
                    <img src={totpQR} alt="QR Code 2FA" className="h-32 w-32 rounded-lg bg-white p-1" />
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
                    className="flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                  <button
                    type="submit"
                    disabled={totpBusy}
                    className="rounded-xl bg-emerald-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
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
                Pour désactiver la 2FA, confirmez votre mot de passe et un code TOTP (ou de secours).
              </p>
              <input
                type="password"
                required
                placeholder="Mot de passe actuel"
                value={disablePass}
                onChange={(e) => setDisablePass(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
              <input
                type="text"
                required
                placeholder="Code à 6 chiffres ou code de secours"
                value={disableCode}
                onChange={(e) => setDisableCode(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 font-mono text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
              <button
                type="submit"
                disabled={totpBusy}
                className="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/20 disabled:opacity-60"
              >
                <ShieldOff className="h-3.5 w-3.5" />
                Désactiver la 2FA
              </button>
            </form>
          )}
        </section>
      </div>

      {/* Carte Sessions actives */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
        <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-3.5 sm:flex-row sm:items-center">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
              <Laptop className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">Sessions actives</h2>
              <p className="text-[11px] text-slate-400">
                Appareils actuellement connectés à votre compte
              </p>
            </div>
          </div>
          {sessions.length > 1 && (
            <button
              type="button"
              onClick={handleRevokeOthers}
              className="self-start rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-1.5 text-xs font-medium text-rose-300 hover:bg-rose-500/20 sm:self-auto"
            >
              Déconnecter les autres appareils
            </button>
          )}
        </div>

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
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-medium text-slate-200">
                      {shortUA(s.userAgent)}
                    </span>
                    <span className="font-mono text-[11px] text-slate-500">{s.ip || 'local'}</span>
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
                    onClick={() => handleRevokeSession(s.id)}
                    className="self-start rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-300 hover:border-rose-500/40 hover:bg-rose-500/10 hover:text-rose-300 sm:self-auto"
                  >
                    Déconnecter
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Carte Mots de passe d'application (WebDAV) */}
      <WebDAVSection
        user={user}
        onOpenServices={user.role === 'admin' ? () => { setServiceFilter('webdav'); setSection('services'); } : undefined}
        onNotify={onNotify}
        onApiError={onApiError}
      />
        </div>
      )}

      {/* Administration : Comptes, Quotas & Limites */}
      {section === 'accounts' && user.role === 'admin' && (
        <div className="space-y-6">
        <InstanceLimitsCard onNotify={onNotify} onApiError={onApiError} />
        <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
          <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-3.5 sm:flex-row sm:items-center">
            <div className="flex items-center gap-2.5">
              <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-violet-500/15 text-violet-400">
                <Users className="h-4 w-4" />
              </div>
              <div>
                <h2 className="text-sm font-semibold text-white">Comptes &amp; Quotas</h2>
                <p className="text-[11px] text-slate-400">
                  Créez des espaces isolés avec quota de stockage par personne
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={() => setShowCreateUser(true)}
              className="flex items-center gap-1.5 self-start rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 sm:self-auto"
            >
              <UserPlus className="h-4 w-4" />
              <span>Nouvel utilisateur</span>
            </button>
          </div>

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
                          <div className="cloud-progress h-1.5 w-20">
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
                        className="rounded-lg p-2 text-slate-400 hover:bg-slate-800 hover:text-white"
                      >
                        <Pencil className="h-4 w-4" />
                      </button>
                      {u.id !== user.id && (
                        <button
                          type="button"
                          title="Supprimer le compte"
                          onClick={() => handleDeleteUser(u)}
                          className="rounded-lg p-2 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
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
        </section>
        </div>
      )}

      {/* Administration : Stockages externes & Services opt-in */}
      {section === 'services' && user.role === 'admin' && (
        <div className="space-y-5">
          <div className="flex flex-col justify-between gap-3 rounded-2xl border border-slate-800/80 bg-slate-900/50 px-4 py-3 sm:flex-row sm:items-center">
            <div>
              <h2 className="text-xs font-semibold text-white">
                Modules optionnels de l&apos;instance
              </h2>
              <p className="text-[11px] text-slate-400">
                Désactivés par défaut — activez uniquement les services dont vous avez besoin.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-1 rounded-xl border border-slate-800 bg-slate-950/80 p-1 text-xs">
              {(
                [
                  ['all', 'Tous'],
                  ['webdav', 'Serveur WebDAV'],
                  ['s3', 'S3'],
                  ['sftp', 'SFTP'],
                  ['webdav-mounts', 'WebDAV externe'],
                  ['antivirus', 'Antivirus'],
                  ['notifications', 'Notifications'],
                ] as const
              ).map(([key, label]) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => setServiceFilter(key)}
                  className={`rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                    serviceFilter === key
                      ? 'bg-sky-500 text-slate-950'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>

          {(serviceFilter === 'all' || serviceFilter === 'webdav') && (
            <WebDAVServiceCard
              onOpenSecurity={() => setSection('security')}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {(serviceFilter === 'all' || serviceFilter === 's3') && (
            <S3MountsSettings
              users={adminUsers}
              onMountsChanged={onMountsChanged}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {(serviceFilter === 'all' || serviceFilter === 'sftp') && (
            <SFTPMountsSettings
              users={adminUsers}
              onMountsChanged={onMountsChanged}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {(serviceFilter === 'all' || serviceFilter === 'webdav-mounts') && (
            <WebDAVMountsSettings
              users={adminUsers}
              onMountsChanged={onMountsChanged}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {(serviceFilter === 'all' || serviceFilter === 'antivirus') && (
            <AntivirusSettingsCard onNotify={onNotify} onApiError={onApiError} />
          )}

          {(serviceFilter === 'all' || serviceFilter === 'notifications') && (
            <NotificationsSettingsCard onNotify={onNotify} onApiError={onApiError} />
          )}
        </div>
      )}

      {/* Carte Journal d'activité & Maintenance */}
      {section === 'activity' && (
      <div className="space-y-5">
      {user.role === 'admin' && (
        <EncryptedConfigBackupCard
          onMountsChanged={onMountsChanged}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}
      {user.role === 'admin' && (
        <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
          <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
            <div className="flex items-start gap-2.5">
              <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
                <Database className="h-4 w-4" />
              </div>
              <div>
                <h2 className="text-sm font-semibold text-white">
                  Sauvegarde à chaud de la base SQLite
                </h2>
                <p className="text-[11px] text-slate-400">
                  Télécharge une copie cohérente et compactée de <code className="text-slate-300">cloud.db</code>{' '}
                  via <code className="text-slate-300">VACUUM INTO</code> sans arrêter le serveur.
                  Pensez aussi à sauvegarder <code className="text-slate-300">./data/storage/</code>.
                </p>
              </div>
            </div>
            <button
              type="button"
              disabled={backingUpDB}
              onClick={async () => {
                setBackingUpDB(true);
                try {
                  const filename = await api.adminDownloadDBBackup();
                  onNotify('ok', `Sauvegarde téléchargée (${filename}).`);
                  void loadAudit(auditScope);
                } catch (err) {
                  onApiError(err, 'Téléchargement de la sauvegarde impossible.');
                } finally {
                  setBackingUpDB(false);
                }
              }}
              className="flex shrink-0 items-center gap-1.5 self-start rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-60 sm:self-auto"
            >
              <Download className="h-3.5 w-3.5" />
              <span>{backingUpDB ? 'Génération…' : 'Télécharger la base (.db)'}</span>
            </button>
          </div>
        </section>
      )}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
        <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-3.5 sm:flex-row sm:items-center">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-400">
              <Activity className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">Journal d&apos;activité</h2>
              <p className="text-[11px] text-slate-400">
                Purge auto corbeille :{' '}
                <span className="font-medium text-slate-300">
                  {trashRetentionDays > 0 ? `après ${trashRetentionDays} jours` : 'désactivée'}
                </span>
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {user.role === 'admin' && (
              <div className="flex rounded-xl border border-slate-800 bg-slate-950 p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setAuditScope('all')}
                  className={`rounded-lg px-2.5 py-1 transition ${
                    auditScope === 'all'
                      ? 'bg-slate-800 font-medium text-white'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  Serveur
                </button>
                <button
                  type="button"
                  onClick={() => setAuditScope('self')}
                  className={`rounded-lg px-2.5 py-1 transition ${
                    auditScope === 'self'
                      ? 'bg-slate-800 font-medium text-white'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  Mon compte
                </button>
              </div>
            )}
            <button
              type="button"
              onClick={() => loadAudit(auditScope)}
              title="Actualiser"
              className="rounded-xl border border-slate-800 bg-slate-950 p-2 text-slate-400 hover:bg-slate-800 hover:text-white"
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>

        {loadingAudit ? (
          <div className="py-6 text-center text-xs text-slate-400">Chargement…</div>
        ) : auditEntries.length === 0 ? (
          <div className="py-6 text-center text-xs text-slate-500">
            Aucun événement enregistré pour le moment.
          </div>
        ) : (
          <div className="max-h-80 divide-y divide-slate-800/70 overflow-auto pr-1">
            {auditEntries.map((ev) => (
              <div
                key={ev.id}
                className="flex flex-col justify-between gap-1 py-2.5 text-xs sm:flex-row sm:items-center"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <span
                    className={`h-2 w-2 shrink-0 rounded-full ${
                      ev.ok ? 'bg-emerald-400' : 'bg-rose-500'
                    }`}
                  />
                  <span className="shrink-0 font-medium text-slate-200">
                    {AUDIT_LABELS[ev.action] ?? ev.action}
                  </span>
                  {auditScope === 'all' && ev.username && (
                    <span className="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                      {ev.username}
                    </span>
                  )}
                  {ev.target && (
                    <span className="truncate text-slate-400" title={ev.target}>
                      {ev.target}
                    </span>
                  )}
                </div>
                <div className="flex shrink-0 items-center gap-2 pl-4 text-[11px] text-slate-500 sm:pl-0">
                  {ev.ip && <span className="font-mono">{ev.ip}</span>}
                  <span>{formatDate(ev.createdAt)}</span>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
      </div>
      )}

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
            className="w-full max-w-sm space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl"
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
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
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
            className="w-full max-w-sm space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-6 shadow-2xl"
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
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {savingUser ? 'Enregistrement…' : 'Enregistrer'}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
