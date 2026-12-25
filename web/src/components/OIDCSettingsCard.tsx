import { FormEvent, useEffect, useState } from 'react';
import { Check, Copy, KeyRound, ShieldCheck } from 'lucide-react';
import { api, OIDCConfigView } from '../api/client';
import { DirtySaveBar, SettingsCard, SettingsRow, SettingsSwitch } from './settings/SettingsPrimitives';

interface OIDCSettingsCardProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

function isValidHttpUrl(raw: string): boolean {
  if (!raw.trim()) return true;
  try {
    const u = new URL(raw.trim());
    return u.protocol === 'http:' || u.protocol === 'https:';
  } catch {
    return false;
  }
}

export function OIDCSettingsCard({ onNotify, onApiError }: OIDCSettingsCardProps) {
  const [saved, setSaved] = useState<OIDCConfigView | null>(null);
  const [enabled, setEnabled] = useState(false);
  const [providerName, setProviderName] = useState('Pocket ID');
  const [issuerUrl, setIssuerUrl] = useState('');
  const [clientId, setClientId] = useState('');
  const [clientSecret, setClientSecret] = useState('');
  const [hasSecret, setHasSecret] = useState(false);
  const [scopes, setScopes] = useState('openid profile email');
  const [autoCreateUsers, setAutoCreateUsers] = useState(false);
  const [callbackUrl, setCallbackUrl] = useState('');
  const [copied, setCopied] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);

  useEffect(() => {
    api
      .adminGetOIDC()
      .then((res) => {
        setSaved(res);
        setEnabled(res.enabled);
        setProviderName(res.providerName || 'SSO');
        setIssuerUrl(res.issuerUrl || '');
        setClientId(res.clientId || '');
        setHasSecret(res.hasClientSecret);
        setScopes(res.scopes || 'openid profile email');
        setAutoCreateUsers(res.autoCreateUsers);
        setCallbackUrl(res.callbackUrl || `${window.location.origin}/api/v1/auth/oidc/callback`);
      })
      .catch(() => {});
  }, []);

  const issuerInvalid = !isValidHttpUrl(issuerUrl);

  const isDirty =
    saved !== null &&
    (enabled !== saved.enabled ||
      providerName !== saved.providerName ||
      issuerUrl !== saved.issuerUrl ||
      clientId !== saved.clientId ||
      scopes !== saved.scopes ||
      autoCreateUsers !== saved.autoCreateUsers ||
      clientSecret.trim() !== '');

  function handleReset() {
    if (!saved) return;
    setEnabled(saved.enabled);
    setProviderName(saved.providerName || 'SSO');
    setIssuerUrl(saved.issuerUrl || '');
    setClientId(saved.clientId || '');
    setScopes(saved.scopes || 'openid profile email');
    setAutoCreateUsers(saved.autoCreateUsers);
    setClientSecret('');
  }

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (issuerInvalid) {
      onNotify('err', 'L’URL de l’émetteur (Issuer URL) doit commencer par http:// ou https://.');
      return;
    }
    setSaving(true);
    try {
      const patch: Parameters<typeof api.adminUpdateOIDC>[0] = {
        enabled,
        providerName: providerName.trim(),
        issuerUrl: issuerUrl.trim(),
        clientId: clientId.trim(),
        scopes: scopes.trim(),
        autoCreateUsers,
      };
      if (clientSecret.trim() !== '') {
        patch.clientSecret = clientSecret.trim();
      }
      const res = await api.adminUpdateOIDC(patch);
      setSaved(res);
      setHasSecret(res.hasClientSecret);
      setClientSecret('');
      onNotify('ok', 'Configuration SSO / OIDC enregistrée.');
    } catch (err) {
      onApiError(err, 'Enregistrement OIDC impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function handleTest() {
    setTesting(true);
    try {
      const res = await api.adminTestOIDC(issuerUrl.trim());
      onNotify('ok', `Découverte OIDC valide (${res.issuer || issuerUrl.trim()}).`);
    } catch (err) {
      onApiError(err, 'Test OIDC échoué.');
    } finally {
      setTesting(false);
    }
  }

  function copyCallback() {
    if (!callbackUrl) return;
    void navigator.clipboard.writeText(callbackUrl).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    });
  }

  return (
    <form onSubmit={handleSave}>
      <SettingsCard
        title="SSO / OpenID Connect (OIDC)"
        description="Connexion unique avec Pocket ID (Passkeys), Authentik, Authelia ou Keycloak (PKCE S256)."
        icon={<KeyRound className="h-4 w-4" />}
        iconBgClass={
          enabled ? 'bg-emerald-500/15 text-emerald-400' : 'bg-sky-500/12 text-sky-400'
        }
        badge={
          <span
            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
              enabled ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
            }`}
          >
            {enabled ? 'Actif' : 'Désactivé'}
          </span>
        }
        headerRight={
          <div className="flex items-center gap-2.5">
            <span className="text-xs text-slate-400">{enabled ? 'Activé' : 'Inactif'}</span>
            <SettingsSwitch
              ariaLabel="Activer la connexion SSO / OIDC"
              checked={enabled}
              onChange={setEnabled}
            />
          </div>
        }
      >
        <div className="space-y-4 text-xs">
          <div className="rounded-xl border border-slate-800/80 bg-slate-950/60 p-3">
            <div className="mb-1 text-[11px] font-medium text-slate-400">
              URL de redirection (Callback URL à déclarer dans votre fournisseur)
            </div>
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded-lg bg-slate-900 px-2.5 py-1.5 font-mono text-[11px] text-sky-300">
                {callbackUrl}
              </code>
              <button
                type="button"
                onClick={copyCallback}
                className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-[11px] text-slate-200 transition hover:bg-slate-800"
              >
                {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? 'Copié' : 'Copier'}
              </button>
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block font-medium text-slate-300">Nom du bouton</label>
              <input
                type="text"
                placeholder="Pocket ID, Authentik, Authelia…"
                value={providerName}
                onChange={(e) => setProviderName(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-300">Issuer URL</label>
              <input
                type="url"
                placeholder="https://id.mon-domaine.fr"
                value={issuerUrl}
                onChange={(e) => setIssuerUrl(e.target.value)}
                className={`w-full rounded-xl border bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:outline-none ${
                  issuerInvalid
                    ? 'border-rose-500/70 focus:border-rose-400'
                    : 'border-slate-700/90 focus:border-sky-500'
                }`}
              />
              {issuerInvalid && (
                <p className="mt-1 text-[10px] text-rose-400">
                  L&apos;URL doit commencer par http:// ou https://.
                </p>
              )}
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-300">Client ID</label>
              <input
                type="text"
                placeholder="flexycloud"
                value={clientId}
                onChange={(e) => setClientId(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-300">
                Client Secret {hasSecret ? '(enregistré — laisser vide pour conserver)' : '(optionnel si PKCE public)'}
              </label>
              <input
                type="password"
                placeholder={hasSecret ? '••••••••••••' : 'Optionnel avec PKCE'}
                value={clientSecret}
                onChange={(e) => setClientSecret(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
              />
            </div>
          </div>

          <div>
            <label className="mb-1 block font-medium text-slate-300">Scopes</label>
            <input
              type="text"
              value={scopes}
              onChange={(e) => setScopes(e.target.value)}
              className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 font-mono text-xs text-white focus:border-sky-500 focus:outline-none"
            />
          </div>

          <SettingsRow
            title="Création automatique des comptes"
            description="Si un utilisateur SSO n'existe pas encore dans FlexyCloud, créer automatiquement un compte standard."
            control={
              <SettingsSwitch
                size="sm"
                checked={autoCreateUsers}
                onChange={setAutoCreateUsers}
              />
            }
          />

          <div className="flex justify-end">
            <button
              type="button"
              disabled={testing || !issuerUrl.trim() || issuerInvalid}
              onClick={() => void handleTest()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3.5 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
            >
              <ShieldCheck className="h-3.5 w-3.5 text-sky-400" />
              <span>{testing ? 'Test…' : 'Tester la découverte OIDC'}</span>
            </button>
          </div>
        </div>
      </SettingsCard>

      <DirtySaveBar
        dirty={isDirty}
        saving={saving}
        disabled={issuerInvalid}
        onReset={handleReset}
        saveLabel="Enregistrer OIDC"
        isFormSubmit
      />
    </form>
  );
}
