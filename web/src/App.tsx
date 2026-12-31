import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import { api, Branding, User, UserPreferences } from './api/client';
import { LoginPage } from './pages/LoginPage';
import { AppBackground } from './components/AppBackground';
import { PullToRefresh } from './components/PullToRefresh';
import {
  applyBrandingToDocument,
  applyPreferencesToDOM,
  DEFAULT_BRANDING,
  DEFAULT_DASHBOARD_PREFS,
  loadCachedPreferences,
  saveCachedPreferences,
} from './utils/theme';

const SetupPage = lazy(() =>
  import('./pages/SetupPage').then((m) => ({ default: m.SetupPage })),
);
const DrivePage = lazy(() =>
  import('./pages/DrivePage').then((m) => ({ default: m.DrivePage })),
);
const SharePage = lazy(() =>
  import('./pages/SharePage').then((m) => ({ default: m.SharePage })),
);
const DropPage = lazy(() =>
  import('./pages/DropPage').then((m) => ({ default: m.DropPage })),
);

function FullScreenLoader() {
  return (
    <div className="flex min-h-screen items-center justify-center text-sm text-slate-400">
      Chargement…
    </div>
  );
}

type ViewState =
  | { kind: 'loading' }
  | { kind: 'setup' }
  | { kind: 'login' }
  | { kind: 'drive'; user: User }
  | { kind: 'error'; message: string };

function getPublicShareToken(): string | null {
  const m = window.location.pathname.match(/^\/s\/([A-Za-z0-9_-]{20,64})\/?$/);
  return m ? m[1] : null;
}

function getPublicDropToken(): string | null {
  const m = window.location.pathname.match(/^\/d\/([A-Za-z0-9_-]{20,64})\/?$/);
  return m ? m[1] : null;
}

export default function App() {
  const shareToken = getPublicShareToken();
  const dropToken = getPublicDropToken();
  const [view, setView] = useState<ViewState>({ kind: 'loading' });
  const [prefs, setPrefs] = useState<UserPreferences>(() => loadCachedPreferences());
  const [branding, setBranding] = useState<Branding>(DEFAULT_BRANDING);
  const [oidcInfo, setOidcInfo] = useState<{ enabled: boolean; providerName: string }>({
    enabled: false,
    providerName: 'SSO',
  });
  const [passkeysAvailable, setPasskeysAvailable] = useState<boolean>(false);
  const [appVersion, setAppVersion] = useState<string>('1.6.1');
  const [wallpaperVersion, setWallpaperVersion] = useState<number>(() => Date.now());

  const handlePrefsChange = useCallback((next: UserPreferences) => {
    const normalized: UserPreferences = {
      ...next,
      dashboard: {
        ...DEFAULT_DASHBOARD_PREFS,
        ...(next.dashboard ?? {}),
      },
    };
    setPrefs(normalized);
    applyPreferencesToDOM(normalized);
    saveCachedPreferences(normalized);
  }, []);

  const handleBrandingChange = useCallback((next: Branding) => {
    setBranding(next);
    applyBrandingToDocument(next);
  }, []);

  // Écoute les changements de thème OS quand le mode "system" est actif
  useEffect(() => {
    applyPreferencesToDOM(prefs);
    if (prefs.theme !== 'system' || !window.matchMedia) return;
    const mq = window.matchMedia('(prefers-color-scheme: light)');
    const onChange = () => applyPreferencesToDOM(prefs);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, [prefs]);

  useEffect(() => {
    if (shareToken || dropToken) {
      void api.getBranding().then(handleBrandingChange).catch(() => {});
      return;
    }
    let active = true;
    api
      .getAuthStatus()
      .then((st) => {
        if (!active) return;
        if (st.version) setAppVersion(st.version);
        if (st.branding) handleBrandingChange(st.branding);
        if (st.oidc) setOidcInfo(st.oidc);
        if (typeof st.passkeysAvailable === 'boolean') setPasskeysAvailable(st.passkeysAvailable);
        if (st.setup) {
          setView({ kind: 'setup' });
        } else if (st.loggedIn && st.user) {
          if (st.preferences) handlePrefsChange(st.preferences);
          setView({ kind: 'drive', user: st.user });
        } else {
          setView({ kind: 'login' });
        }
      })
      .catch(() => {
        if (active) {
          setView({ kind: 'error', message: 'Impossible de joindre le serveur FlexyCloud.' });
        }
      });
    return () => {
      active = false;
    };
  }, [shareToken, dropToken, handleBrandingChange, handlePrefsChange]);

  async function handleAuthenticated(user: User) {
    try {
      const p = await api.getPreferences();
      handlePrefsChange(p);
    } catch {
      // garde les préférences en cache
    }
    setView({ kind: 'drive', user });
  }

  async function handleLogout() {
    await api.logout().catch(() => {});
    setView({ kind: 'login' });
  }

  if (shareToken) {
    return (
      <Suspense fallback={<FullScreenLoader />}>
        <SharePage token={shareToken} branding={branding} />
      </Suspense>
    );
  }

  if (dropToken) {
    return (
      <Suspense fallback={<FullScreenLoader />}>
        <DropPage token={dropToken} branding={branding} />
      </Suspense>
    );
  }

  if (view.kind === 'loading') {
    return <FullScreenLoader />;
  }

  if (view.kind === 'error') {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-3 px-4 text-center">
        <p className="text-sm text-rose-300">{view.message}</p>
        <button
          type="button"
          onClick={() => window.location.reload()}
          className="rounded-xl border border-slate-700 bg-slate-900 px-4 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
        >
          Réessayer
        </button>
      </div>
    );
  }

  if (view.kind === 'setup') {
    return (
      <>
        <PullToRefresh />
        <Suspense fallback={<FullScreenLoader />}>
          <SetupPage onSuccess={(u) => void handleAuthenticated(u)} />
        </Suspense>
      </>
    );
  }

  if (view.kind === 'login') {
    return (
      <>
        <PullToRefresh />
        <LoginPage
          branding={branding}
          oidc={oidcInfo}
          passkeysAvailable={passkeysAvailable}
          onSuccess={(u) => void handleAuthenticated(u)}
        />
      </>
    );
  }

  return (
    <>
      <PullToRefresh />
      <AppBackground
        background={prefs.background}
        animation={prefs.animation}
        bgBlur={prefs.bgBlur}
        bgDim={prefs.bgDim}
        wallpaperUrl={prefs.hasWallpaper ? `/api/v1/account/wallpaper?v=${wallpaperVersion}` : null}
        antiCoilWhine={prefs.antiCoilWhine}
      />
      <Suspense fallback={<FullScreenLoader />}>
        <DrivePage
          user={view.user}
          prefs={prefs}
          branding={branding}
          appVersion={appVersion}
          onPrefsChange={handlePrefsChange}
          onWallpaperChanged={() => setWallpaperVersion(Date.now())}
          onBrandingChange={handleBrandingChange}
          onUserUpdated={(patch) =>
            setView((cur) =>
              cur.kind === 'drive' ? { kind: 'drive', user: { ...cur.user, ...patch } } : cur,
            )
          }
          onLogout={handleLogout}
          onSessionExpired={() => setView({ kind: 'login' })}
        />
      </Suspense>
    </>
  );
}
