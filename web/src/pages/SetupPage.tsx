import { FormEvent, useState } from 'react';
import { Cloud, KeyRound, ShieldCheck } from 'lucide-react';
import { api, ApiError, User } from '../api/client';

interface SetupPageProps {
  onSuccess: (user: User) => void;
}

export function SetupPage({ onSuccess }: SetupPageProps) {
  const [code, setCode] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function handleSubmit(e: FormEvent) {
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
      onSuccess(res.user);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Erreur lors de la création du compte.');
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center px-4 py-10">
      <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900/90 p-7 shadow-2xl">
        <div className="mb-6 flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
            <Cloud className="h-6 w-6" />
          </div>
          <div>
            <h1 className="text-lg font-semibold text-white">Installation initiale</h1>
            <p className="text-xs text-slate-400">Créez le compte administrateur de votre cloud</p>
          </div>
        </div>

        <div className="mb-5 flex items-start gap-2.5 rounded-xl border border-sky-500/20 bg-sky-500/5 p-3 text-xs text-sky-200">
          <KeyRound className="mt-0.5 h-4 w-4 shrink-0 text-sky-400" />
          <span>
            Le code d&apos;installation unique est affiché dans les journaux du conteneur (
            <code className="rounded bg-slate-800 px-1 py-0.5 font-mono text-[11px]">docker compose logs</code>
            ).
          </span>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300" htmlFor="setup-code">
              Code d&apos;installation
            </label>
            <input
              id="setup-code"
              type="text"
              required
              autoFocus
              placeholder="XXXX-XXXX-XXXX"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 font-mono text-sm text-white uppercase placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300" htmlFor="setup-user">
              Identifiant
            </label>
            <input
              id="setup-user"
              type="text"
              required
              autoComplete="username"
              placeholder="admin"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300" htmlFor="setup-pass">
              Mot de passe (12 caractères min.)
            </label>
            <input
              id="setup-pass"
              type="password"
              required
              minLength={12}
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300" htmlFor="setup-confirm">
              Confirmer le mot de passe
            </label>
            <input
              id="setup-confirm"
              type="password"
              required
              minLength={12}
              autoComplete="new-password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-sky-500 focus:outline-none"
            />
          </div>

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
            <ShieldCheck className="h-4 w-4" />
            {loading ? 'Création en cours…' : 'Créer le compte'}
          </button>
        </form>
      </div>
    </div>
  );
}
