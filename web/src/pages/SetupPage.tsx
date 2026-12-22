import { FormEvent, useRef, useState } from 'react';
import {
  ArrowRight,
  CheckCircle2,
  Cloud,
  Database,
  KeyRound,
  Lock,
  Server,
  ShieldCheck,
  Sliders,
  Upload,
} from 'lucide-react';
import { api, ApiError, User } from '../api/client';

interface SetupPageProps {
  onSuccess: (user: User) => void;
}

type SetupMode = 'install' | 'restore';
type WizardStep = 1 | 2 | 3;

export function SetupPage({ onSuccess }: SetupPageProps) {
  const [mode, setMode] = useState<SetupMode>('install');
  const [step, setStep] = useState<WizardStep>(1);
  const [createdUser, setCreatedUser] = useState<User | null>(null);

  // Étape 1 : Compte admin
  const [code, setCode] = useState('');
  const [username, setUsername] = useState('admin');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');

  // Étape 2 : Identité & Limites
  const [appName, setAppName] = useState('FlexyCloud');
  const [subtitle, setSubtitle] = useState('Espace personnel');
  const [maxUploadMB, setMaxUploadMB] = useState('2048');
  const [trashDays, setTrashDays] = useState('30');

  // Étape 3 : Montages rapides (optionnels)
  const [mountKind, setMountKind] = useState<'none' | 's3' | 'sftp' | 'webdav'>('none');
  const [mountName, setMountName] = useState('');
  const [mountEndpoint, setMountEndpoint] = useState('');
  const [mountBucket, setMountBucket] = useState('');
  const [mountRegion, setMountRegion] = useState('us-east-1');
  const [mountAccessKey, setMountAccessKey] = useState('');
  const [mountSecretKey, setMountSecretKey] = useState('');
  const [mountPort, setMountPort] = useState('22');
  const [mountBasePath, setMountBasePath] = useState('/');
  const [mountAddedList, setMountAddedList] = useState<string[]>([]);

  // Onglet Restauration
  const [restoreCode, setRestoreCode] = useState('');
  const [restorePass, setRestorePass] = useState('');
  const [restoreFileName, setRestoreFileName] = useState('');
  const [restoreRaw, setRestoreRaw] = useState('');
  const fileRef = useRef<HTMLInputElement | null>(null);

  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function handleStep1Submit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    if (password.length < 12) {
      setError('Le mot de passe doit contenir au moins 12 caractères.');
      return;
    }
    if (password !== confirm) {
      setError('Les deux mots de passe ne correspondent pas.');
      return;
    }
    setLoading(true);
    try {
      const res = await api.setup(code.trim(), username.trim(), password);
      setCreatedUser(res.user);
      setStep(2);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Erreur lors de la création du compte.');
    } finally {
      setLoading(false);
    }
  }

  async function handleStep2Submit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      await api.updateBranding({
        appName: appName.trim() || 'FlexyCloud',
        subtitle: subtitle.trim(),
      });
      const up = Number(maxUploadMB);
      const tr = Number(trashDays);
      if (Number.isFinite(up) && up >= 1 && Number.isFinite(tr) && tr >= 0) {
        await api.adminUpdateLimits({
          maxUploadMB: Math.round(up),
          defaultTrashRetentionDays: Math.round(tr),
        });
      }
      setStep(3);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Enregistrement des réglages impossible.');
    } finally {
      setLoading(false);
    }
  }

  async function handleAddQuickMount(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);
    if (mountKind === 'none') return;
    setLoading(true);
    try {
      if (mountKind === 's3') {
        await api.adminToggleS3Global(true);
        await api.adminCreateS3Mount({
          name: mountName.trim(),
          endpoint: mountEndpoint.trim(),
          bucket: mountBucket.trim(),
          region: mountRegion.trim() || 'us-east-1',
          prefix: '',
          accessKey: mountAccessKey.trim(),
          secretKey: mountSecretKey,
          pathStyle: true,
          skipTlsVerify: false,
          readOnly: false,
          enabled: true,
          visibility: 'private',
          targetUserId: null,
        });
      } else if (mountKind === 'sftp') {
        await api.adminToggleSFTPGlobal(true);
        const probe = await api.adminProbeSFTP(mountEndpoint.trim(), Number(mountPort) || 22);
        await api.adminCreateSFTPMount({
          name: mountName.trim(),
          host: mountEndpoint.trim(),
          port: Number(mountPort) || 22,
          username: mountAccessKey.trim(),
          basePath: mountBasePath.trim() || '/',
          authType: 'password',
          secret: mountSecretKey,
          passphrase: '',
          hostFingerprint: probe.fingerprint,
          readOnly: false,
          enabled: true,
          visibility: 'private',
          targetUserId: null,
        });
      } else if (mountKind === 'webdav') {
        await api.adminToggleWebDAVMountsGlobal(true);
        await api.adminCreateWebDAVMount({
          name: mountName.trim(),
          endpoint: mountEndpoint.trim(),
          basePath: mountBasePath.trim() || '/',
          username: mountAccessKey.trim(),
          password: mountSecretKey,
          skipTlsVerify: false,
          readOnly: false,
          enabled: true,
          visibility: 'private',
          targetUserId: null,
        });
      }
      const label = `${mountKind.toUpperCase()} — ${mountName.trim()}`;
      setMountAddedList((prev) => [...prev, label]);
      setInfo(`Montage « ${label} » ajouté avec succès.`);
      setMountName('');
      setMountEndpoint('');
      setMountBucket('');
      setMountAccessKey('');
      setMountSecretKey('');
      setMountKind('none');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Ajout du montage impossible.');
    } finally {
      setLoading(false);
    }
  }

  async function handleRestoreSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    if (!restoreRaw) {
      setError('Sélectionnez un fichier de sauvegarde chiffrée (.fcbackup).');
      return;
    }
    if (restorePass.length < 8) {
      setError('Mot de passe de déchiffrement requis (8 caractères minimum).');
      return;
    }
    setLoading(true);
    try {
      const res = await api.setupRestore(restoreCode.trim(), restorePass, restoreRaw);
      onSuccess(res.user);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Restauration impossible.');
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center px-4 py-10">
      <div className="w-full max-w-xl rounded-2xl border border-slate-800/90 bg-slate-900/85 p-7 shadow-2xl backdrop-blur">
        {/* En-tête */}
        <div className="mb-5 flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
            <Cloud className="h-6 w-6" />
          </div>
          <div>
            <h1 className="text-lg font-semibold text-white">Assistant d&apos;installation FlexyCloud</h1>
            <p className="text-xs text-slate-400">
              Configurez votre cloud privé ou restaurez une sauvegarde chiffrée
            </p>
          </div>
        </div>

        {/* Onglets Nouvelle installation / Restauration (avant création du compte) */}
        {step === 1 && (
          <div className="mb-5 grid grid-cols-2 gap-1.5 rounded-xl border border-slate-800 bg-slate-950/70 p-1">
            <button
              type="button"
              onClick={() => {
                setMode('install');
                setError(null);
              }}
              className={`flex items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-medium transition ${
                mode === 'install'
                  ? 'bg-sky-500 text-slate-950 shadow-xs'
                  : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <ShieldCheck className="h-3.5 w-3.5" />
              <span>Nouvelle installation</span>
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('restore');
                setError(null);
              }}
              className={`flex items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-medium transition ${
                mode === 'restore'
                  ? 'bg-emerald-500 text-slate-950 shadow-xs'
                  : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <Lock className="h-3.5 w-3.5" />
              <span>Restaurer une sauvegarde</span>
            </button>
          </div>
        )}

        {/* Barre d'étapes en mode Nouvelle installation */}
        {mode === 'install' && (
          <div className="mb-5 flex items-center justify-between gap-2 text-[11px]">
            {(
              [
                [1, '1. Compte admin'],
                [2, '2. Réglages'],
                [3, '3. Stockages externes'],
              ] as const
            ).map(([n, label]) => (
              <div
                key={n}
                className={`flex flex-1 items-center justify-center gap-1.5 rounded-lg border px-2 py-1.5 font-medium ${
                  step === n
                    ? 'border-sky-500/60 bg-sky-500/15 text-sky-300'
                    : step > n
                      ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                      : 'border-slate-800 bg-slate-950/40 text-slate-500'
                }`}
              >
                {step > n && <CheckCircle2 className="h-3.5 w-3.5" />}
                <span>{label}</span>
              </div>
            ))}
          </div>
        )}

        {error && (
          <div className="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-300">
            {error}
          </div>
        )}
        {info && (
          <div className="mb-4 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-3.5 py-2.5 text-xs text-emerald-200">
            {info}
          </div>
        )}

        {/* ---------- MODE RESTAURATION ---------- */}
        {mode === 'restore' && step === 1 && (
          <form onSubmit={handleRestoreSubmit} className="space-y-4">
            <div className="rounded-xl border border-emerald-500/20 bg-emerald-500/5 p-3 text-xs text-slate-300">
              Restaurez directement vos paramètres, comptes utilisateurs et montages externes (S3,
              SFTP, WebDAV) depuis un fichier chiffré <code className="text-emerald-300">.fcbackup</code>.
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Code d&apos;installation (docker logs)
              </label>
              <div className="relative">
                <KeyRound className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-500" />
                <input
                  type="text"
                  required
                  value={restoreCode}
                  onChange={(e) => setRestoreCode(e.target.value)}
                  placeholder="Code affiché au démarrage du conteneur"
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 py-2.5 pr-3 pl-9 font-mono text-sm text-white placeholder-slate-600 focus:border-emerald-500 focus:outline-none"
                />
              </div>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Fichier de sauvegarde chiffrée (.fcbackup)
              </label>
              <input
                ref={fileRef}
                type="file"
                accept=".fcbackup,.json"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (!f) return;
                  setRestoreFileName(f.name);
                  void f.text().then((txt) => setRestoreRaw(txt));
                  e.target.value = '';
                }}
              />
              <button
                type="button"
                onClick={() => fileRef.current?.click()}
                className="flex w-full items-center justify-between rounded-xl border border-dashed border-slate-700 bg-slate-950 px-3.5 py-2.5 text-xs text-slate-300 hover:border-emerald-500/60"
              >
                <span className="truncate">
                  {restoreFileName || 'Sélectionner un fichier .fcbackup…'}
                </span>
                <Upload className="h-4 w-4 shrink-0 text-emerald-400" />
              </button>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Mot de passe de déchiffrement
              </label>
              <input
                type="password"
                required
                value={restorePass}
                onChange={(e) => setRestorePass(e.target.value)}
                placeholder="Mot de passe choisi lors de l'export"
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white placeholder-slate-600 focus:border-emerald-500 focus:outline-none"
              />
            </div>

            <button
              type="submit"
              disabled={loading}
              className="flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-500 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400 disabled:opacity-50"
            >
              <ShieldCheck className="h-4 w-4" />
              {loading ? 'Restauration en cours…' : 'Restaurer et ouvrir FlexyCloud'}
            </button>
          </form>
        )}

        {/* ---------- ÉTAPE 1 : COMPTE ADMIN ---------- */}
        {mode === 'install' && step === 1 && (
          <form onSubmit={handleStep1Submit} className="space-y-4">
            <div className="rounded-xl border border-sky-500/20 bg-sky-500/5 p-3 text-xs text-slate-300">
              Récupérez le <strong className="text-sky-300">code d&apos;installation</strong> dans
              les logs du conteneur (<code className="text-sky-300">docker logs flexycloud</code>).
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Code d&apos;installation
              </label>
              <div className="relative">
                <KeyRound className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-500" />
                <input
                  type="text"
                  required
                  autoFocus
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  placeholder="Collez le code affiché dans les logs"
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 py-2.5 pr-3 pl-9 font-mono text-sm text-white placeholder-slate-600 focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-300">
                Identifiant administrateur
              </label>
              <input
                type="text"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete="username"
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
              />
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-300">
                  Mot de passe (12 car. min.)
                </label>
                <input
                  type="password"
                  required
                  minLength={12}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="new-password"
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-300">
                  Confirmer
                </label>
                <input
                  type="password"
                  required
                  minLength={12}
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  autoComplete="new-password"
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>

            <button
              type="submit"
              disabled={loading}
              className="flex w-full items-center justify-center gap-2 rounded-xl bg-sky-500 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-50"
            >
              <span>{loading ? 'Création…' : 'Créer le compte et continuer'}</span>
              <ArrowRight className="h-4 w-4" />
            </button>
          </form>
        )}

        {/* ---------- ÉTAPE 2 : RÉGLAGES GÉNÉRAUX ---------- */}
        {mode === 'install' && step === 2 && (
          <form onSubmit={handleStep2Submit} className="space-y-4">
            <div className="flex items-center gap-2 text-xs font-medium text-sky-300">
              <Sliders className="h-4 w-4" />
              <span>Personnalisez votre instance (modifiable à tout moment)</span>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-xs text-slate-300">Nom du cloud</label>
                <input
                  type="text"
                  value={appName}
                  onChange={(e) => setAppName(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs text-slate-300">Sous-titre</label>
                <input
                  type="text"
                  value={subtitle}
                  onChange={(e) => setSubtitle(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs text-slate-300">
                  Taille max par fichier envoyé (Mo)
                </label>
                <input
                  type="number"
                  min={1}
                  max={102400}
                  value={maxUploadMB}
                  onChange={(e) => setMaxUploadMB(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs text-slate-300">
                  Rétention corbeille par défaut (jours)
                </label>
                <input
                  type="number"
                  min={0}
                  max={3650}
                  value={trashDays}
                  onChange={(e) => setTrashDays(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>

            <div className="flex items-center justify-between gap-2 pt-2">
              <button
                type="button"
                onClick={() => setStep(3)}
                className="rounded-xl border border-slate-700 px-4 py-2 text-xs text-slate-300 hover:bg-slate-800"
              >
                Passer
              </button>
              <button
                type="submit"
                disabled={loading}
                className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
              >
                <span>{loading ? 'Enregistrement…' : 'Continuer'}</span>
                <ArrowRight className="h-3.5 w-3.5" />
              </button>
            </div>
          </form>
        )}

        {/* ---------- ÉTAPE 3 : STOCKAGES EXTERNES (OPTIONNEL) ---------- */}
        {mode === 'install' && step === 3 && (
          <div className="space-y-4">
            <p className="text-xs text-slate-300">
              Souhaitez-vous connecter un stockage externe dès maintenant ? (Optionnel — vous
              pourrez aussi en ajouter dans <em>Paramètres → Services</em>.)
            </p>

            <div className="grid grid-cols-3 gap-2">
              {(
                [
                  ['s3', 'S3 / MinIO', Database],
                  ['sftp', 'SFTP (SSH)', Server],
                  ['webdav', 'WebDAV', Cloud],
                ] as const
              ).map(([k, label, Icon]) => (
                <button
                  key={k}
                  type="button"
                  onClick={() => {
                    setMountKind(mountKind === k ? 'none' : k);
                    setError(null);
                  }}
                  className={`flex flex-col items-center gap-1.5 rounded-xl border p-3 text-xs font-medium transition ${
                    mountKind === k
                      ? 'border-sky-500 bg-sky-500/15 text-white'
                      : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                  }`}
                >
                  <Icon className="h-4 w-4 text-sky-400" />
                  <span>{label}</span>
                </button>
              ))}
            </div>

            {mountAddedList.length > 0 && (
              <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs text-emerald-200">
                <div className="mb-1 font-semibold">Montages ajoutés :</div>
                <ul className="list-disc pl-4">
                  {mountAddedList.map((m, i) => (
                    <li key={i}>{m}</li>
                  ))}
                </ul>
              </div>
            )}

            {mountKind !== 'none' && (
              <form
                onSubmit={handleAddQuickMount}
                className="space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4"
              >
                <div className="grid gap-2.5 sm:grid-cols-2">
                  <input
                    type="text"
                    required
                    value={mountName}
                    onChange={(e) => setMountName(e.target.value)}
                    placeholder="Nom du montage (ex. NAS)"
                    className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                  <input
                    type="text"
                    required
                    value={mountEndpoint}
                    onChange={(e) => setMountEndpoint(e.target.value)}
                    placeholder={
                      mountKind === 'sftp'
                        ? 'Hôte SSH (ex. 192.168.1.10)'
                        : 'URL endpoint (https://...)'
                    }
                    className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                  {mountKind === 's3' && (
                    <>
                      <input
                        type="text"
                        required
                        value={mountBucket}
                        onChange={(e) => setMountBucket(e.target.value)}
                        placeholder="Nom du bucket"
                        className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                      />
                      <input
                        type="text"
                        value={mountRegion}
                        onChange={(e) => setMountRegion(e.target.value)}
                        placeholder="Région (us-east-1)"
                        className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                      />
                    </>
                  )}
                  {mountKind === 'sftp' && (
                    <input
                      type="number"
                      value={mountPort}
                      onChange={(e) => setMountPort(e.target.value)}
                      placeholder="Port (22)"
                      className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                    />
                  )}
                  {(mountKind === 'sftp' || mountKind === 'webdav') && (
                    <input
                      type="text"
                      value={mountBasePath}
                      onChange={(e) => setMountBasePath(e.target.value)}
                      placeholder="Chemin de base (/)"
                      className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                    />
                  )}
                  <input
                    type="text"
                    required={mountKind !== 'webdav'}
                    value={mountAccessKey}
                    onChange={(e) => setMountAccessKey(e.target.value)}
                    placeholder={mountKind === 's3' ? 'Access Key' : 'Identifiant'}
                    className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                  <input
                    type="password"
                    required={mountKind !== 'webdav'}
                    value={mountSecretKey}
                    onChange={(e) => setMountSecretKey(e.target.value)}
                    placeholder={mountKind === 's3' ? 'Secret Key' : 'Mot de passe'}
                    className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                </div>
                <div className="flex justify-end gap-2">
                  <button
                    type="button"
                    onClick={() => setMountKind('none')}
                    className="rounded-xl border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
                  >
                    Annuler
                  </button>
                  <button
                    type="submit"
                    disabled={loading}
                    className="rounded-xl bg-sky-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
                  >
                    {loading ? 'Connexion…' : 'Ajouter ce montage'}
                  </button>
                </div>
              </form>
            )}

            <div className="flex justify-end pt-2">
              <button
                type="button"
                onClick={() => {
                  if (createdUser) onSuccess(createdUser);
                }}
                className="flex items-center gap-2 rounded-xl bg-emerald-500 px-5 py-2.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400"
              >
                <CheckCircle2 className="h-4 w-4" />
                <span>Terminer et ouvrir FlexyCloud</span>
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
