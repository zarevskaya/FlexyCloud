import { FormEvent, useEffect, useRef, useState } from 'react';
import {
  Check,
  Cloud,
  Image as ImageIcon,
  Layout,
  Monitor,
  Moon,
  Palette,
  Play,
  RotateCcw,
  Sliders,
  Sparkles,
  Sun,
  Trash2,
  Upload,
} from 'lucide-react';
import { AnimationPreset, api, BackgroundPreset, Branding, User, UserPreferences } from '../api/client';
import {
  AMBIANCE_OPTIONS,
  ANIMATION_OPTIONS,
  DEFAULT_PREFS,
  FOLDER_COLOR_OPTIONS,
  getMotionMode,
  MotionMode,
  PROGRESS_OPTIONS,
  setMotionMode,
  SURFACE_TINT_OPTIONS,
} from '../utils/theme';
import { AppBackground } from './AppBackground';

interface AppearanceSectionProps {
  user: User;
  prefs: UserPreferences;
  branding: Branding;
  onPrefsChange: (next: UserPreferences) => void;
  onWallpaperChanged: () => void;
  onBrandingChange: (next: Branding) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const THEMES: Array<{
  id: UserPreferences['theme'];
  label: string;
  desc: string;
  previewBg: string;
  previewCard: string;
  previewLine: string;
  icon: typeof Moon;
}> = [
  {
    id: 'dark',
    label: 'Sombre',
    desc: 'Ardoise équilibrée',
    previewBg: '#020617',
    previewCard: '#0f172a',
    previewLine: '#334155',
    icon: Moon,
  },
  {
    id: 'midnight',
    label: 'Minuit',
    desc: 'Noir profond OLED',
    previewBg: '#03050a',
    previewCard: '#0a0f1c',
    previewLine: '#1e293b',
    icon: Sparkles,
  },
  {
    id: 'light',
    label: 'Clair',
    desc: 'Lumineux de jour',
    previewBg: '#f1f5f9',
    previewCard: '#ffffff',
    previewLine: '#cbd5e1',
    icon: Sun,
  },
  {
    id: 'system',
    label: 'Automatique',
    desc: 'Suit votre système',
    previewBg: 'linear-gradient(135deg, #020617 50%, #f1f5f9 50%)',
    previewCard: '#1e293b',
    previewLine: '#64748b',
    icon: Monitor,
  },
];

const ACCENTS: Array<{ id: UserPreferences['accent']; label: string; swatch: string }> = [
  { id: 'sky', label: 'Bleu ciel', swatch: '#0ea5e9' },
  { id: 'violet', label: 'Violet', swatch: '#8b5cf6' },
  { id: 'emerald', label: 'Émeraude', swatch: '#10b981' },
  { id: 'cyan', label: 'Turquoise', swatch: '#06b6d4' },
  { id: 'indigo', label: 'Indigo', swatch: '#6366f1' },
  { id: 'amber', label: 'Ambre', swatch: '#f59e0b' },
  { id: 'rose', label: 'Corail', swatch: '#f43f5e' },
  { id: 'slate', label: 'Graphite', swatch: '#64748b' },
];

const BACKGROUNDS: Array<{
  id: UserPreferences['background'];
  label: string;
  preview: string;
  size?: string;
}> = [
  { id: 'none', label: 'Uni', preview: 'none' },
  {
    id: 'aurora',
    label: 'Aurore',
    preview:
      'radial-gradient(ellipse at 25% 0%, var(--cloud-accent-glow), transparent 70%), radial-gradient(ellipse at 85% 20%, var(--cloud-accent-glow-2), transparent 70%)',
  },
  {
    id: 'mesh',
    label: 'Halo',
    preview:
      'radial-gradient(circle at 20% 20%, var(--cloud-accent-glow), transparent 55%), radial-gradient(circle at 80% 80%, var(--cloud-accent-glow-2), transparent 55%)',
  },
  {
    id: 'sunset',
    label: 'Crépuscule',
    preview:
      'radial-gradient(circle at 20% 15%, rgba(251,146,60,0.45), transparent 60%), radial-gradient(circle at 82% 30%, rgba(244,63,94,0.4), transparent 60%), radial-gradient(circle at 50% 95%, rgba(99,102,241,0.35), transparent 65%)',
  },
  {
    id: 'ocean',
    label: 'Abysse',
    preview:
      'radial-gradient(circle at 18% 20%, rgba(6,182,212,0.45), transparent 60%), radial-gradient(circle at 82% 80%, rgba(16,185,129,0.35), transparent 60%), radial-gradient(circle at 50% 50%, rgba(37,99,235,0.35), transparent 65%)',
  },
  {
    id: 'forest',
    label: 'Forêt',
    preview:
      'radial-gradient(circle at 25% 15%, rgba(16,185,129,0.42), transparent 62%), radial-gradient(circle at 80% 85%, rgba(132,204,22,0.28), transparent 60%)',
  },
  {
    id: 'cosmos',
    label: 'Cosmos',
    preview:
      'radial-gradient(1.5px 1.5px at 30% 35%, rgba(255,255,255,0.8), transparent), radial-gradient(1.2px 1.2px at 72% 28%, rgba(255,255,255,0.7), transparent), radial-gradient(circle at 25% 20%, rgba(139,92,246,0.48), transparent 60%), radial-gradient(circle at 80% 85%, rgba(56,189,248,0.35), transparent 60%)',
  },
  {
    id: 'grid',
    label: 'Trame',
    preview:
      'linear-gradient(to right, rgba(148,163,184,0.25) 1px, transparent 1px), linear-gradient(to bottom, rgba(148,163,184,0.25) 1px, transparent 1px)',
    size: '12px 12px',
  },
  {
    id: 'dots',
    label: 'Points',
    preview:
      'radial-gradient(rgba(148,163,184,0.4) 1px, transparent 1px), radial-gradient(ellipse at 50% 0%, var(--cloud-accent-glow), transparent 70%)',
    size: '10px 10px, 100% 100%',
  },
];

export function AppearanceSection({
  user,
  prefs,
  branding,
  onPrefsChange,
  onWallpaperChanged,
  onBrandingChange,
  onNotify,
  onApiError,
}: AppearanceSectionProps) {
  const [savingPrefs, setSavingPrefs] = useState(false);
  const [uploadingWp, setUploadingWp] = useState(false);
  const [motionMode, setMotionModeState] = useState<MotionMode>(() => getMotionMode());
  const [simPct, setSimPct] = useState(42);
  const simTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (simTimer.current) window.clearInterval(simTimer.current);
    };
  }, []);

  function runProgressSim() {
    if (simTimer.current) window.clearInterval(simTimer.current);
    let n = 0;
    setSimPct(0);
    simTimer.current = window.setInterval(() => {
      n += 2;
      setSimPct(n);
      if (n >= 100 && simTimer.current) {
        window.clearInterval(simTimer.current);
        simTimer.current = null;
      }
    }, 60);
  }

  // Branding admin
  const [appName, setAppName] = useState(branding.appName);
  const [subtitle, setSubtitle] = useState(branding.subtitle);
  const [loginOpacity, setLoginOpacity] = useState(branding.loginOpacity);
  const [loginBlur, setLoginBlur] = useState(branding.loginBlur);
  const [loginDim, setLoginDim] = useState(branding.loginDim ?? 40);
  const [loginGlow, setLoginGlow] = useState(branding.loginGlow !== false);
  const [loginBackground, setLoginBackground] = useState<BackgroundPreset>(branding.loginBackground || 'aurora');
  const [loginAnimation, setLoginAnimation] = useState<AnimationPreset>(branding.loginAnimation || 'aurora-flow');
  const [loginAccent, setLoginAccent] = useState<UserPreferences['accent']>(branding.loginAccent || 'sky');
  const [savingBrand, setSavingBrand] = useState(false);
  const [uploadingLoginWp, setUploadingLoginWp] = useState(false);

  const wpInputRef = useRef<HTMLInputElement | null>(null);
  const loginWpInputRef = useRef<HTMLInputElement | null>(null);
  const saveTimer = useRef<number | null>(null);

  function updatePref(patch: Partial<UserPreferences>, immediate = true) {
    const next: UserPreferences = { ...prefs, ...patch };
    onPrefsChange(next);

    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    const delay = immediate ? 0 : 280;
    saveTimer.current = window.setTimeout(() => {
      setSavingPrefs(true);
      api
        .updatePreferences(patch)
        .then((saved) => onPrefsChange(saved))
        .catch((err) => onApiError(err, 'Sauvegarde des préférences impossible.'))
        .finally(() => setSavingPrefs(false));
    }, delay);
  }

  async function handleResetPrefs() {
    const reset: Partial<UserPreferences> = {
      theme: DEFAULT_PREFS.theme,
      ambiance: DEFAULT_PREFS.ambiance,
      accent: DEFAULT_PREFS.accent,
      folderColor: DEFAULT_PREFS.folderColor,
      surfaceTint: DEFAULT_PREFS.surfaceTint,
      density: DEFAULT_PREFS.density,
      defaultView: DEFAULT_PREFS.defaultView,
      filesLayout: DEFAULT_PREFS.filesLayout,
      filesClickBehavior: DEFAULT_PREFS.filesClickBehavior,
      showPreviews: DEFAULT_PREFS.showPreviews,
      startTab: DEFAULT_PREFS.startTab,
      background: DEFAULT_PREFS.background,
      animation: DEFAULT_PREFS.animation,
      cardOpacity: DEFAULT_PREFS.cardOpacity,
      bgBlur: DEFAULT_PREFS.bgBlur,
      bgDim: DEFAULT_PREFS.bgDim,
      progress: DEFAULT_PREFS.progress,
      uiGlow: DEFAULT_PREFS.uiGlow,
    };
    setMotionMode('auto');
    setMotionModeState('auto');
    onPrefsChange({ ...prefs, ...reset });
    try {
      const saved = await api.updatePreferences(reset);
      onPrefsChange(saved);
      onNotify('ok', 'Apparence réinitialisée par défaut.');
    } catch (err) {
      onApiError(err, 'Réinitialisation impossible.');
    }
  }

  async function handleWallpaperFile(file: File) {
    setUploadingWp(true);
    try {
      const saved = await api.uploadUserWallpaper(file);
      onPrefsChange(saved);
      onWallpaperChanged();
      onNotify('ok', 'Fond d’écran personnel mis à jour.');
    } catch (err) {
      onApiError(err, 'Envoi du fond d’écran impossible.');
    } finally {
      setUploadingWp(false);
    }
  }

  async function handleDeleteWallpaper() {
    setUploadingWp(true);
    try {
      const saved = await api.deleteUserWallpaper();
      onPrefsChange(saved);
      onWallpaperChanged();
      onNotify('ok', 'Fond d’écran personnel supprimé.');
    } catch (err) {
      onApiError(err, 'Suppression impossible.');
    } finally {
      setUploadingWp(false);
    }
  }

  async function handleSaveBranding(e: FormEvent) {
    e.preventDefault();
    setSavingBrand(true);
    try {
      const saved = await api.updateBranding({
        appName: appName.trim(),
        subtitle: subtitle.trim(),
        loginOpacity,
        loginBlur,
        loginDim,
        loginGlow,
        loginBackground,
        loginAnimation,
        loginAccent,
      });
      onBrandingChange(saved);
      onNotify('ok', 'Personnalisation de l’instance enregistrée.');
    } catch (err) {
      onApiError(err, 'Enregistrement impossible.');
    } finally {
      setSavingBrand(false);
    }
  }

  async function handleLoginWallpaperFile(file: File) {
    setUploadingLoginWp(true);
    try {
      const saved = await api.uploadLoginWallpaper(file);
      setLoginBackground('custom');
      onBrandingChange(saved);
      onNotify('ok', 'Fond de la page de connexion mis à jour.');
    } catch (err) {
      onApiError(err, 'Envoi du fond de connexion impossible.');
    } finally {
      setUploadingLoginWp(false);
    }
  }

  async function handleDeleteLoginWallpaper() {
    setUploadingLoginWp(true);
    try {
      const saved = await api.deleteLoginWallpaper();
      if (loginBackground === 'custom') setLoginBackground('aurora');
      onBrandingChange(saved);
      onNotify('ok', 'Fond de la page de connexion supprimé.');
    } catch (err) {
      onApiError(err, 'Suppression impossible.');
    } finally {
      setUploadingLoginWp(false);
    }
  }

  return (
    <div className="space-y-5">
      {/* Carte 1 : Thème & Couleur d'accent */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 flex items-center justify-between gap-3 border-b border-slate-800/80 pb-3.5">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
              <Palette className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">Thème &amp; Couleur d&apos;accent</h2>
              <p className="text-[11px] text-slate-400">
                Appliqué instantanément et synchronisé sur tous vos appareils
              </p>
            </div>
          </div>
          {savingPrefs && (
            <span className="text-[11px] text-slate-400">Enregistrement…</span>
          )}
        </div>

        {/* Sélecteur de mode visuel */}
        <div className="mb-5">
          <div className="mb-2.5 text-xs font-medium text-slate-300">Mode d&apos;affichage</div>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {THEMES.map((t) => {
              const Icon = t.icon;
              const active = prefs.theme === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => updatePref({ theme: t.id })}
                  className={`flex flex-col gap-2.5 rounded-xl border p-3 text-left transition ${
                    active
                      ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                      : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                  }`}
                >
                  {/* Aperçu miniature de la palette */}
                  <div
                    className="flex h-12 w-full items-end gap-1.5 overflow-hidden rounded-lg border border-slate-700/60 p-2"
                    style={{ background: t.previewBg }}
                  >
                    <div
                      className="h-6 flex-1 rounded-md p-1.5"
                      style={{ backgroundColor: t.previewCard }}
                    >
                      <div
                        className="h-1.5 w-2/3 rounded-full"
                        style={{ backgroundColor: t.previewLine }}
                      />
                    </div>
                    <div className="h-3 w-3 rounded-full bg-sky-500" />
                  </div>
                  <div className="flex items-center justify-between gap-1">
                    <div>
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-white">
                        <Icon className="h-3.5 w-3.5 text-sky-400" />
                        <span>{t.label}</span>
                      </div>
                      <div className="text-[10px] text-slate-400">{t.desc}</div>
                    </div>
                    {active && <Check className="h-4 w-4 shrink-0 text-sky-400" />}
                  </div>
                </button>
              );
            })}
          </div>
        </div>

        {/* Ambiance sombre (4 déclinaisons) */}
        <div className="mb-5">
          <div className="mb-2.5 text-xs font-medium text-slate-300">
            Ambiance sombre{' '}
            <span className="font-normal text-slate-500">
              (appliquée en mode Sombre ou Automatique la nuit)
            </span>
          </div>
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
            {AMBIANCE_OPTIONS.map((amb) => {
              const active = (prefs.ambiance || 'graphite') === amb.id && prefs.theme !== 'midnight';
              return (
                <button
                  key={amb.id}
                  type="button"
                  onClick={() =>
                    updatePref(
                      prefs.theme === 'midnight'
                        ? { theme: 'dark', ambiance: amb.id }
                        : { ambiance: amb.id },
                    )
                  }
                  className={`flex items-center justify-between gap-2 rounded-xl border p-2.5 text-left transition ${
                    active
                      ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                      : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                  }`}
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span
                      className="flex h-7 w-7 shrink-0 items-end rounded-lg border p-1"
                      style={{ backgroundColor: amb.bg, borderColor: amb.border }}
                    >
                      <span
                        className="h-3 w-full rounded-sm"
                        style={{ backgroundColor: amb.card }}
                      />
                    </span>
                    <div className="min-w-0">
                      <div className="truncate text-xs font-semibold text-white">{amb.label}</div>
                      <div className="truncate text-[10px] text-slate-400">{amb.desc}</div>
                    </div>
                  </div>
                  {active && <Check className="h-3.5 w-3.5 shrink-0 text-sky-400" />}
                </button>
              );
            })}
          </div>
        </div>

        {/* Pastilles d'accent */}
        <div className="mb-5">
          <div className="mb-2.5 text-xs font-medium text-slate-300">Couleur d&apos;accent</div>
          <div className="flex flex-wrap gap-2.5">
            {ACCENTS.map((a) => {
              const active = prefs.accent === a.id;
              return (
                <button
                  key={a.id}
                  type="button"
                  onClick={() => updatePref({ accent: a.id })}
                  className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
                    active
                      ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                      : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                  }`}
                >
                  <span
                    className="flex h-4 w-4 items-center justify-center rounded-full shadow-xs"
                    style={{ backgroundColor: a.swatch }}
                  >
                    {active && <Check className="h-2.5 w-2.5 text-white" />}
                  </span>
                  <span>{a.label}</span>
                </button>
              );
            })}
          </div>
        </div>

        {/* Couleur globale des dossiers */}
        <div>
          <div className="mb-2.5 text-xs font-medium text-slate-300">
            Couleur des dossiers{' '}
            <span className="font-normal text-slate-500">
              (personnalisable aussi individuellement sur chaque dossier)
            </span>
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => updatePref({ folderColor: 'accent' })}
              className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
                prefs.folderColor === 'accent'
                  ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                  : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
              }`}
            >
              <span
                className="flex h-4 w-4 items-center justify-center rounded-full"
                style={{ backgroundColor: 'var(--color-sky-500)' }}
              >
                {prefs.folderColor === 'accent' && <Check className="h-2.5 w-2.5 text-white" />}
              </span>
              <span>Assortie à l&apos;accent</span>
            </button>

            {FOLDER_COLOR_OPTIONS.map((c) => {
              const active = prefs.folderColor === c.id;
              return (
                <button
                  key={c.id}
                  type="button"
                  onClick={() => updatePref({ folderColor: c.id })}
                  className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
                    active
                      ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                      : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                  }`}
                >
                  <span
                    className="flex h-4 w-4 items-center justify-center rounded-full"
                    style={{ backgroundColor: c.stroke }}
                  >
                    {active && <Check className="h-2.5 w-2.5 text-slate-950" />}
                  </span>
                  <span>{c.label}</span>
                </button>
              );
            })}
          </div>
        </div>
      </section>

      {/* Carte 2 : Fond d'écran & Transparence */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 flex items-center gap-2.5 border-b border-slate-800/80 pb-3.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
            <ImageIcon className="h-4 w-4" />
          </div>
          <div>
            <h2 className="text-sm font-semibold text-white">Fond d&apos;écran &amp; Transparence</h2>
            <p className="text-[11px] text-slate-400">
              Choisissez une ambiance ou importez votre propre image (JPEG, PNG, WebP · 10 Mo max)
            </p>
          </div>
        </div>

        {/* Choix d'ambiance */}
        <div className="mb-5 grid grid-cols-2 gap-2.5 sm:grid-cols-5">
          {BACKGROUNDS.map((bg) => {
            const active = prefs.background === bg.id;
            return (
              <button
                key={bg.id}
                type="button"
                onClick={() => updatePref({ background: bg.id })}
                className={`flex flex-col gap-1.5 rounded-xl border p-2 text-left transition ${
                  active
                    ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                    : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                }`}
              >
                <div
                  className="h-11 w-full rounded-lg border border-slate-800 bg-slate-950"
                  style={{
                    backgroundImage: bg.preview,
                    backgroundSize: bg.size,
                  }}
                />
                <div className="flex items-center justify-between px-0.5 text-[11px] font-medium text-slate-200">
                  <span>{bg.label}</span>
                  {active && <Check className="h-3.5 w-3.5 text-sky-400" />}
                </div>
              </button>
            );
          })}

          {/* Option image perso */}
          <button
            type="button"
            onClick={() => {
              if (prefs.hasWallpaper) {
                updatePref({ background: 'custom' });
              } else {
                wpInputRef.current?.click();
              }
            }}
            className={`flex flex-col gap-1.5 rounded-xl border p-2 text-left transition ${
              prefs.background === 'custom' && prefs.hasWallpaper
                ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
            }`}
          >
            <div className="flex h-11 w-full items-center justify-center rounded-lg border border-dashed border-slate-700 bg-slate-950 text-slate-400">
              <ImageIcon className="h-4 w-4" />
            </div>
            <div className="flex items-center justify-between px-0.5 text-[11px] font-medium text-slate-200">
              <span>Image perso</span>
              {prefs.background === 'custom' && prefs.hasWallpaper && (
                <Check className="h-3.5 w-3.5 text-sky-400" />
              )}
            </div>
          </button>
        </div>

        {/* Actions image perso */}
        <div className="mb-5 flex flex-wrap items-center gap-2">
          <input
            ref={wpInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) void handleWallpaperFile(f);
              e.target.value = '';
            }}
          />
          <button
            type="button"
            disabled={uploadingWp}
            onClick={() => wpInputRef.current?.click()}
            className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
          >
            <Upload className="h-3.5 w-3.5 text-sky-400" />
            <span>{uploadingWp ? 'Envoi…' : prefs.hasWallpaper ? 'Changer mon image' : 'Importer une image'}</span>
          </button>
          {prefs.hasWallpaper && (
            <button
              type="button"
              disabled={uploadingWp}
              onClick={handleDeleteWallpaper}
              className="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/20 disabled:opacity-60"
            >
              <Trash2 className="h-3.5 w-3.5" />
              <span>Supprimer l&apos;image</span>
            </button>
          )}
        </div>

          {/* Teinte de fond des panneaux (zone dossiers / cartes) */}
        <div className="mb-5">
          <div className="mb-2.5 text-xs font-medium text-slate-300">
            Couleur de fond des panneaux{' '}
            <span className="font-normal text-slate-500">
              (zone des dossiers, fichiers et cartes)
            </span>
          </div>
          <div className="flex flex-wrap gap-2">
            {SURFACE_TINT_OPTIONS.map((t) => {
              const active = (prefs.surfaceTint || 'default') === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => updatePref({ surfaceTint: t.id })}
                  className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-xs font-medium transition ${
                    active
                      ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                      : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                  }`}
                >
                  <span
                    className="flex h-4 w-4 items-center justify-center rounded-full border border-white/20"
                    style={{ backgroundColor: t.swatch }}
                  >
                    {active && <Check className="h-2.5 w-2.5 text-white" />}
                  </span>
                  <span>{t.label}</span>
                </button>
              );
            })}
          </div>
        </div>

          {/* Curseurs Opacité, Assombrissement & Flou */}
        <div className="mb-5 grid gap-4 sm:grid-cols-3">
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
            <div className="mb-2 flex items-center justify-between text-xs">
              <span className="font-medium text-slate-300">Opacité des panneaux</span>
              <span className="font-mono text-sky-400">{prefs.cardOpacity}%</span>
            </div>
            <input
              type="range"
              min={40}
              max={100}
              step={2}
              value={prefs.cardOpacity}
              onChange={(e) => updatePref({ cardOpacity: Number(e.target.value) }, false)}
              className="w-full accent-sky-500"
            />
          </div>

          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
            <div className="mb-2 flex items-center justify-between text-xs">
              <span className="font-medium text-slate-300">Assombrissement du fond</span>
              <span className="font-mono text-sky-400">{prefs.bgDim ?? 40}%</span>
            </div>
            <input
              type="range"
              min={0}
              max={80}
              step={5}
              value={prefs.bgDim ?? 40}
              onChange={(e) => updatePref({ bgDim: Number(e.target.value) }, false)}
              className="w-full accent-sky-500"
            />
          </div>

          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
            <div className="mb-2 flex items-center justify-between text-xs">
              <span className="font-medium text-slate-300">Flou de l&apos;image de fond</span>
              <span className="font-mono text-sky-400">{prefs.bgBlur} px</span>
            </div>
            <input
              type="range"
              min={0}
              max={24}
              step={1}
              value={prefs.bgBlur}
              onChange={(e) => updatePref({ bgBlur: Number(e.target.value) }, false)}
              className="w-full accent-sky-500"
            />
          </div>
        </div>

        {/* Halos de lumière interface & icônes */}
        <label className="mb-5 flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/50 px-3.5 py-2.5 text-xs">
          <div>
            <div className="font-medium text-slate-200">
              Halos de lumière (interface &amp; icônes)
            </div>
            <div className="text-[11px] text-slate-400">
              Reflets subtils autour des cartes, panneaux et icônes. Indépendant des halos de connexion.
            </div>
          </div>
          <input
            type="checkbox"
            checked={prefs.uiGlow !== false}
            onChange={(e) => updatePref({ uiGlow: e.target.checked })}
            className="h-4 w-4 accent-sky-500"
          />
        </label>

        {/* Sélecteur des 10 animations d'ambiance */}
        <div>
          <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-xs font-medium text-slate-300">
              <Sparkles className="h-3.5 w-3.5 text-sky-400" />
              <span>Animation d&apos;arrière-plan (10 effets fluides)</span>
            </div>
            <div className="flex items-center gap-1 rounded-xl border border-slate-800 bg-slate-950/70 p-0.5 text-[11px]">
              <button
                type="button"
                onClick={() => {
                  setMotionMode('auto');
                  setMotionModeState('auto');
                }}
                className={`rounded-lg px-2.5 py-1 transition ${
                  motionMode === 'auto'
                    ? 'bg-sky-500/20 font-medium text-sky-300'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                Suivre l&apos;appareil
              </button>
              <button
                type="button"
                onClick={() => {
                  setMotionMode('always');
                  setMotionModeState('always');
                }}
                className={`rounded-lg px-2.5 py-1 transition ${
                  motionMode === 'always'
                    ? 'bg-sky-500/20 font-medium text-sky-300'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                Toujours animer
              </button>
            </div>
          </div>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-4">
            {ANIMATION_OPTIONS.map((anim) => {
              const active = prefs.animation === anim.id;
              return (
                <button
                  key={anim.id}
                  type="button"
                  onClick={() => updatePref({ animation: anim.id })}
                  className={`flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-left transition ${
                    active
                      ? 'border-sky-500 bg-sky-500/15 text-white ring-1 ring-sky-500/40'
                      : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                  }`}
                >
                  <div className="min-w-0">
                    <div className="truncate text-xs font-medium">{anim.label}</div>
                    <div className="truncate text-[10px] text-slate-400">{anim.desc}</div>
                  </div>
                  {active && <Check className="h-3.5 w-3.5 shrink-0 text-sky-400" />}
                </button>
              );
            })}
          </div>
        </div>
      </section>

      {/* Carte 3 : Barres de progression */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 flex items-center gap-2.5 border-b border-slate-800/80 pb-3.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
            <Sparkles className="h-4 w-4" />
          </div>
          <div>
            <h2 className="text-sm font-semibold text-white">Barres de progression</h2>
            <p className="text-[11px] text-slate-400">
              L&apos;effet des jauges de stockage et des transferts de fichiers. « Simuler » montre le rendu en direct.
            </p>
          </div>
        </div>

        <div className="mb-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2 md:grid-cols-3">
          {PROGRESS_OPTIONS.map((opt) => {
            const active = (prefs.progress || 'shimmer') === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                aria-pressed={active}
                onClick={() => updatePref({ progress: opt.id })}
                className={`flex flex-col gap-2 rounded-xl border p-3 text-left transition ${
                  active
                    ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                    : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-white">{opt.label}</span>
                  {active && <Check className="h-3.5 w-3.5 shrink-0 text-sky-400" />}
                </div>
                <span className="text-[10px] leading-snug text-slate-400">{opt.desc}</span>
                <div className="cloud-progress h-2 w-full" data-pfx={opt.id}>
                  <i className="cloud-progress-fill" style={{ width: '64%' }} />
                </div>
              </button>
            );
          })}
        </div>

        <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
          <div className="mb-2 flex items-center justify-between gap-2 text-xs">
            <span className="text-slate-300">
              Transfert en cours · <strong className="font-mono text-sky-400">{simPct} %</strong>
            </span>
            <button
              type="button"
              onClick={runProgressSim}
              className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800"
            >
              <Play className="h-3 w-3 text-sky-400" />
              <span>Simuler</span>
            </button>
          </div>
          <div className="cloud-progress h-2.5 w-full">
            <i className="cloud-progress-fill" style={{ width: `${simPct}%` }} />
          </div>
        </div>
      </section>

      {/* Carte 4 : Ergonomie & Démarrage */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 flex items-center justify-between gap-3 border-b border-slate-800/80 pb-3.5">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
              <Layout className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">Ergonomie &amp; Démarrage</h2>
              <p className="text-[11px] text-slate-400">
                Adaptez la densité, la vue fichiers et l&apos;onglet affiché après connexion
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={handleResetPrefs}
            className="flex items-center gap-1.5 rounded-xl border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>Réinitialiser</span>
          </button>
        </div>

        <div className="grid gap-4 sm:grid-cols-3">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300">Densité</label>
            <select
              value={prefs.density}
              onChange={(e) => updatePref({ density: e.target.value as UserPreferences['density'] })}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="comfortable">Confortable</option>
              <option value="compact">Compacte</option>
            </select>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300">Vue par défaut</label>
            <select
              value={prefs.defaultView}
              onChange={(e) => updatePref({ defaultView: e.target.value as UserPreferences['defaultView'] })}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="list">Liste détaillée</option>
              <option value="grid">Grille / Galerie</option>
            </select>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300">Onglet à l&apos;ouverture</label>
            <select
              value={prefs.startTab}
              onChange={(e) => updatePref({ startTab: e.target.value as UserPreferences['startTab'] })}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="dashboard">Tableau de bord</option>
              <option value="files">Fichiers</option>
              <option value="favorites">Favoris</option>
              <option value="shares">Partages</option>
              <option value="trash">Corbeille</option>
            </select>
          </div>
        </div>

        {/* Mise en page & comportement de « Mes fichiers » */}
        <div className="mt-5 space-y-4 border-t border-slate-800/80 pt-5">
          <div>
            <div className="mb-2 text-xs font-medium text-slate-300">
              Mise en page de « Mes fichiers »
            </div>
            <div className="grid gap-2.5 sm:grid-cols-3">
              {(
                [
                  {
                    id: 'centered',
                    label: 'Centré',
                    desc: 'Largeur confortable centrée, lecture reposante.',
                  },
                  {
                    id: 'full',
                    label: 'Pleine largeur',
                    desc: 'Occupe toute la largeur disponible sur l’écran.',
                  },
                  {
                    id: 'split',
                    label: 'Volet détails',
                    desc: 'Liste à gauche + panneau d’aperçu & infos à droite.',
                  },
                ] as const
              ).map((opt) => {
                const active = (prefs.filesLayout || 'centered') === opt.id;
                return (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => updatePref({ filesLayout: opt.id })}
                    className={`flex flex-col gap-2 rounded-xl border p-3 text-left transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                    }`}
                  >
                    {/* Mini schéma de mise en page */}
                    <div className="flex h-10 w-full items-center justify-center gap-1 rounded-lg border border-slate-800/90 bg-slate-950 p-1.5">
                      {opt.id === 'centered' && (
                        <div className="h-full w-3/5 rounded bg-sky-500/30 ring-1 ring-sky-400/40" />
                      )}
                      {opt.id === 'full' && (
                        <div className="h-full w-full rounded bg-sky-500/30 ring-1 ring-sky-400/40" />
                      )}
                      {opt.id === 'split' && (
                        <>
                          <div className="h-full flex-1 rounded bg-sky-500/30 ring-1 ring-sky-400/40" />
                          <div className="h-full w-1/3 rounded bg-slate-700/70 ring-1 ring-slate-600/60" />
                        </>
                      )}
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-semibold text-white">{opt.label}</span>
                      {active && <Check className="h-3.5 w-3.5 shrink-0 text-sky-400" />}
                    </div>
                    <span className="text-[10px] leading-snug text-slate-400">{opt.desc}</span>
                  </button>
                );
              })}
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
              <label className="mb-1.5 block text-xs font-medium text-slate-200">
                Clic sur « Mes fichiers »
              </label>
              <select
                value={prefs.filesClickBehavior || 'resume'}
                onChange={(e) =>
                  updatePref({
                    filesClickBehavior: e.target.value as UserPreferences['filesClickBehavior'],
                  })
                }
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="resume">Revenir au dernier dossier ouvert</option>
                <option value="root">Toujours revenir à la racine</option>
              </select>
              <p className="mt-1.5 text-[10px] text-slate-400">
                Comportement lorsque vous cliquez sur « Mes fichiers » dans le menu.
              </p>
            </div>

            <label className="flex items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
              <div>
                <div className="text-xs font-medium text-slate-200">
                  Aperçus et miniatures des fichiers
                </div>
                <p className="mt-1 text-[10px] text-slate-400">
                  {prefs.showPreviews !== false
                    ? 'Affiche les miniatures d’images dans la liste, la grille et les favoris.'
                    : 'Affiche uniquement des icônes de type (plus léger et épuré).'}
                </p>
              </div>
              <input
                type="checkbox"
                checked={prefs.showPreviews !== false}
                onChange={(e) => updatePref({ showPreviews: e.target.checked })}
                className="h-4 w-4 shrink-0 accent-sky-500"
              />
            </label>
          </div>
        </div>

        {/* Corbeille personnelle */}
        <div className="mt-5 space-y-3 border-t border-slate-800/80 pt-5">
          <div className="flex items-center gap-2 text-xs font-semibold text-white">
            <Trash2 className="h-3.5 w-3.5 text-rose-400" />
            <span>Ma corbeille (vidage automatique)</span>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="flex items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
              <div>
                <div className="text-xs font-medium text-slate-200">
                  Vidage automatique de la corbeille
                </div>
                <p className="mt-1 text-[10px] text-slate-400">
                  {prefs.trashAutoEmpty !== false
                    ? 'Les éléments expirés sont purgés automatiquement.'
                    : 'Vos fichiers en corbeille restent conservés jusqu’au vidage manuel.'}
                </p>
              </div>
              <input
                type="checkbox"
                checked={prefs.trashAutoEmpty !== false}
                onChange={(e) => updatePref({ trashAutoEmpty: e.target.checked })}
                className="h-4 w-4 shrink-0 accent-sky-500"
              />
            </label>

            <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
              <label className="mb-1.5 block text-xs font-medium text-slate-200">
                Durée de conservation avant suppression
              </label>
              <select
                disabled={prefs.trashAutoEmpty === false}
                value={prefs.trashRetentionDays || 0}
                onChange={(e) =>
                  updatePref({ trashRetentionDays: Number(e.target.value) || 0 })
                }
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none disabled:opacity-50"
              >
                <option value={0}>Défaut de l&apos;instance</option>
                <option value={7}>7 jours</option>
                <option value={14}>14 jours</option>
                <option value={30}>30 jours</option>
                <option value={60}>60 jours</option>
                <option value={90}>90 jours</option>
                <option value={180}>180 jours</option>
                <option value={365}>1 an (365 jours)</option>
              </select>
              <p className="mt-1.5 text-[10px] text-slate-400">
                S&apos;applique uniquement à votre compte (surcharge le réglage global).
              </p>
            </div>
          </div>
        </div>
      </section>

      {/* Carte 4 : Personnalisation de l'instance & page de connexion (Admin) */}
      {user.role === 'admin' && (
        <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
          <div className="mb-4 flex items-center gap-2.5 border-b border-slate-800/80 pb-3.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-violet-500/15 text-violet-400">
              <Sliders className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">
                Identité du Cloud &amp; Page de connexion (Admin)
              </h2>
              <p className="text-[11px] text-slate-400">
                Nom affiché pour tous les utilisateurs, fond et transparence de l&apos;écran de connexion
              </p>
            </div>
          </div>

          <form onSubmit={handleSaveBranding} className="space-y-4">
            {/* Aperçu en direct de la page de connexion */}
            <div
              data-accent={loginAccent}
              className="relative flex h-48 items-center justify-center overflow-hidden rounded-2xl border border-slate-800 bg-slate-950 p-4"
            >
              <AppBackground
                contained
                background={loginBackground}
                animation={loginAnimation}
                bgBlur={loginBlur}
                bgDim={loginDim}
                wallpaperUrl={
                  branding.hasLoginBg
                    ? `/api/v1/branding/wallpaper${branding.loginBgVersion ? `?v=${branding.loginBgVersion}` : ''}`
                    : null
                }
              />
              <div
                className={`relative z-10 w-56 rounded-xl border border-slate-700/70 p-3.5 shadow-xl backdrop-blur-md ${
                  loginGlow ? 'cloud-login-glow' : ''
                }`}
                style={{
                  backgroundColor: `color-mix(in srgb, var(--color-slate-900) ${loginOpacity}%, transparent)`,
                }}
              >
                <div className="mb-2.5 flex items-center gap-2">
                  <div
                    className={`flex h-6 w-6 items-center justify-center rounded-lg bg-sky-500/20 text-sky-400 ${
                      loginGlow ? 'cloud-login-logo-glow' : ''
                    }`}
                  >
                    <Cloud className="h-3.5 w-3.5" />
                  </div>
                  <div className="min-w-0">
                    <div className="truncate text-[11px] font-semibold text-white">
                      {appName || 'FlexyCloud'}
                    </div>
                    <div className="truncate text-[9px] text-slate-400">
                      {subtitle || 'Espace personnel'}
                    </div>
                  </div>
                </div>
                <div className="mb-1.5 h-4 rounded-md bg-slate-950/80" />
                <div className="mb-2.5 h-4 rounded-md bg-slate-950/80" />
                <div className="h-5 rounded-md bg-sky-500 text-center text-[10px] leading-5 font-medium text-slate-950">
                  Se connecter
                </div>
              </div>
              <span className="absolute top-2.5 right-3 z-10 rounded-full bg-slate-950/70 px-2 py-0.5 text-[10px] text-slate-300">
                Aperçu connexion
              </span>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-300">Nom du cloud</label>
                <input
                  type="text"
                  required
                  maxLength={48}
                  value={appName}
                  onChange={(e) => setAppName(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-300">Sous-titre</label>
                <input
                  type="text"
                  maxLength={64}
                  value={subtitle}
                  onChange={(e) => setSubtitle(e.target.value)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-3">
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-300">
                  Ambiance connexion
                </label>
                <select
                  value={loginBackground}
                  onChange={(e) => setLoginBackground(e.target.value as BackgroundPreset)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  {BACKGROUNDS.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.label}
                    </option>
                  ))}
                  {branding.hasLoginBg && <option value="custom">Image importée</option>}
                </select>
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-slate-300">
                  Animation connexion
                </label>
                <select
                  value={loginAnimation}
                  onChange={(e) => setLoginAnimation(e.target.value as AnimationPreset)}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  {ANIMATION_OPTIONS.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.label}
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-slate-300">
                  Accent connexion
                </label>
                <select
                  value={loginAccent}
                  onChange={(e) => setLoginAccent(e.target.value as UserPreferences['accent'])}
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  {ACCENTS.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="grid gap-4 sm:grid-cols-3">
              <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
                <div className="mb-2 flex items-center justify-between text-xs">
                  <span className="font-medium text-slate-300">Opacité carte de connexion</span>
                  <span className="font-mono text-sky-400">{loginOpacity}%</span>
                </div>
                <input
                  type="range"
                  min={0}
                  max={100}
                  step={5}
                  value={loginOpacity}
                  onChange={(e) => setLoginOpacity(Number(e.target.value))}
                  className="w-full accent-sky-500"
                />
              </div>

              <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
                <div className="mb-2 flex items-center justify-between text-xs">
                  <span className="font-medium text-slate-300">Assombrissement connexion</span>
                  <span className="font-mono text-sky-400">{loginDim}%</span>
                </div>
                <input
                  type="range"
                  min={0}
                  max={80}
                  step={5}
                  value={loginDim}
                  onChange={(e) => setLoginDim(Number(e.target.value))}
                  className="w-full accent-sky-500"
                />
              </div>

              <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
                <div className="mb-2 flex items-center justify-between text-xs">
                  <span className="font-medium text-slate-300">Flou fond de connexion</span>
                  <span className="font-mono text-sky-400">{loginBlur} px</span>
                </div>
                <input
                  type="range"
                  min={0}
                  max={24}
                  step={1}
                  value={loginBlur}
                  onChange={(e) => setLoginBlur(Number(e.target.value))}
                  className="w-full accent-sky-500"
                />
              </div>
            </div>

            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/50 px-3.5 py-2.5 text-xs">
              <div>
                <div className="font-medium text-slate-200">Halos de lumière sur la carte de connexion</div>
                <div className="text-[11px] text-slate-400">
                  Lueur assortie à l&apos;accent autour du logo et du formulaire
                </div>
              </div>
              <input
                type="checkbox"
                checked={loginGlow}
                onChange={(e) => setLoginGlow(e.target.checked)}
                className="h-4 w-4 accent-sky-500"
              />
            </label>

            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <input
                  ref={loginWpInputRef}
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (f) void handleLoginWallpaperFile(f);
                    e.target.value = '';
                  }}
                />
                <button
                  type="button"
                  disabled={uploadingLoginWp}
                  onClick={() => loginWpInputRef.current?.click()}
                  className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-60"
                >
                  <Upload className="h-3.5 w-3.5 text-sky-400" />
                  <span>
                    {uploadingLoginWp
                      ? 'Envoi…'
                      : branding.hasLoginBg
                        ? 'Changer le fond connexion'
                        : 'Fond page de connexion'}
                  </span>
                </button>
                {branding.hasLoginBg && (
                  <button
                    type="button"
                    disabled={uploadingLoginWp}
                    onClick={handleDeleteLoginWallpaper}
                    className="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300 hover:bg-rose-500/20"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    <span>Supprimer</span>
                  </button>
                )}
              </div>

              <button
                type="submit"
                disabled={savingBrand}
                className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-medium text-slate-950 hover:bg-sky-400 disabled:opacity-60"
              >
                {savingBrand ? 'Enregistrement…' : 'Enregistrer l’identité'}
              </button>
            </div>
          </form>
        </section>
      )}
    </div>
  );
}
