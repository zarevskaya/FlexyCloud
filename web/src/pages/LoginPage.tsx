import { FormEvent, useEffect, useState } from 'react';
import { Cloud, Fingerprint, KeyRound, LogIn, ShieldCheck } from 'lucide-react';
import { api, ApiError, Branding, User } from '../api/client';
import { AppBackground } from '../components/AppBackground';
import { getPasskeyAssertion, isWebAuthnSupported } from '../utils/webauthn';

interface LoginPageProps {
  branding: Branding;
  oidc?: { enabled: boolean; providerName: string };
  passkeysAvailable?: boolean;
  onSuccess: (user: User) => void;
}

export function LoginPage({ branding, oidc, passkeysAvailable, onSuccess }: LoginPageProps) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [otp, setOtp] = useState('');
  const [needOtp, setNeedOtp] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [passkeyLoading, setPasskeyLoading] = useState(false);
  const canUsePasskey = Boolean(passkeysAvailable) && isWebAuthnSupported();

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const oidcErr = params.get('oidc_error');
    if (oidcErr) {
      // Borne et nettoie le message issu de l'URL pour éviter tout spoofing/phishing
      const cleaned = oidcErr.replace(/[\r\n\t]+/g, ' ').trim().slice(0, 140);
      if (cleaned) {
        setError(`SSO : ${cleaned}`);
      }
      params.delete('oidc_error');
      const next = params.toString();
      window.history.replaceState(null, '', window.location.pathname + (next ? `?${next}` : '') + window.location.hash);
    }
  }, []);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      const res = await api.login(username.trim(), password, otp.trim() || undefined);
      onSuccess(res.user);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.data?.totpRequired) {
          setNeedOtp(true);
        }
        setError(err.message);
      } else {
        setError('Connexion impossible.');
      }
    } finally {
      setLoading(false);
    }
  }

  async function handlePasskeyLogin() {
    setError(null);
    setPasskeyLoading(true);
    try {
      const begin = await api.beginPasskeyLogin();
      const credential = await getPasskeyAssertion(begin.options as never);
      const res = await api.finishPasskeyLogin(begin.sessionId, credential);
      onSuccess(res.user);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else if (err instanceof Error && err.name === 'NotAllowedError') {
        setError('Connexion par Passkey annulée ou expirée.');
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError('Connexion par Passkey impossible.');
      }
    } finally {
      setPasskeyLoading(false);
    }
  }

  const cardBg = `color-mix(in srgb, var(--color-slate-900) ${branding.loginOpacity}%, transparent)`;
  const loginWpUrl = branding.hasLoginBg
    ? `/api/v1/branding/wallpaper${branding.loginBgVersion ? `?v=${branding.loginBgVersion}` : ''}`
    : null;

  return (
    <div
      data-accent={branding.loginAccent || 'sky'}
      className="cloud-login-scope relative flex min-h-screen items-center justify-center overflow-hidden px-4 py-10"
    >
      <AppBackground
        background={branding.loginBackground || (branding.hasLoginBg ? 'custom' : 'aurora')}
        animation={branding.loginAnimation || 'none'}
        bgBlur={branding.loginBlur}
        bgDim={branding.loginDim}
        wallpaperUrl={loginWpUrl}
      />

      <div
        className={`w-full max-w-sm rounded-2xl border border-slate-800/80 p-7 shadow-2xl backdrop-blur-md ${
          branding.loginGlow !== false ? 'cloud-login-glow' : ''
        }`}
        style={{ backgroundColor: cardBg }}
      >
        <div className="mb-6 flex items-center gap-3">
          <div
            className={`flex h-11 w-11 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400 ${
              branding.loginGlow !== false ? 'cloud-login-logo-glow' : ''
            }`}
          >
            <Cloud className="h-6 w-6" />
          </div>
          <div>
            <h1 className="text-lg font-semibold text-white">{branding.appName}</h1>
            <p className="text-xs text-slate-400">
              {branding.subtitle || 'Connectez-vous à votre espace'}
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300" htmlFor="login-user">
              Identifiant
            </label>
            <input
              id="login-user"
              type="text"
              required
              autoFocus={!needOtp}
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300" htmlFor="login-pass">
              Mot de passe
            </label>
            <input
              id="login-pass"
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
          </div>

          {needOtp && (
            <div className="rounded-xl border border-sky-500/30 bg-sky-500/5 p-3.5">
              <label
                className="mb-1.5 flex items-center gap-1.5 text-xs font-medium text-sky-300"
                htmlFor="login-otp"
              >
                <ShieldCheck className="h-3.5 w-3.5" />
                Code 2FA (ou code de secours)
              </label>
              <input
                id="login-otp"
                type="text"
                required
                autoFocus
                autoComplete="one-time-code"
                placeholder="123456 ou XXXX-XXXX-XXXX-XXXX"
                value={otp}
                onChange={(e) => setOtp(e.target.value)}
                className="w-full rounded-xl border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 font-mono text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </div>
          )}

          {error && (
            <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-200">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={loading}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-sky-500 px-4 py-2.5 text-sm font-medium text-slate-950 transition hover:bg-sky-400 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <LogIn className="h-4 w-4" />
            {loading ? 'Connexion…' : 'Se connecter'}
          </button>
        </form>

        {(canUsePasskey || oidc?.enabled) && (
          <div className="mt-4 space-y-2.5">
            <div className="flex items-center gap-2 text-[11px] text-slate-500">
              <div className="h-px flex-1 bg-slate-800" />
              <span>ou</span>
              <div className="h-px flex-1 bg-slate-800" />
            </div>
            {canUsePasskey && (
              <button
                type="button"
                disabled={passkeyLoading || loading}
                onClick={() => void handlePasskeyLogin()}
                className="flex w-full items-center justify-center gap-2 rounded-xl border border-slate-700 bg-slate-950/70 px-4 py-2.5 text-sm font-medium text-slate-100 transition hover:border-sky-500/50 hover:bg-slate-900 disabled:opacity-60"
              >
                <Fingerprint className="h-4 w-4 text-sky-400" />
                <span>
                  {passkeyLoading ? 'Vérification Passkey…' : 'Se connecter avec une Passkey'}
                </span>
              </button>
            )}
            {oidc?.enabled && (
              <a
                href="/api/v1/auth/oidc/login"
                className="flex w-full items-center justify-center gap-2 rounded-xl border border-slate-700 bg-slate-950/70 px-4 py-2.5 text-sm font-medium text-slate-100 transition hover:border-sky-500/50 hover:bg-slate-900"
              >
                <KeyRound className="h-4 w-4 text-sky-400" />
                <span>Continuer avec {oidc.providerName || 'SSO'}</span>
              </a>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
