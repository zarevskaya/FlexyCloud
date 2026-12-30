import { useEffect, useRef, useState } from 'react';
import {
  Check,
  Folder,
  Image as ImageIcon,
  Monitor,
  Moon,
  Palette,
  Play,
  RotateCcw,
  Sparkles,
  Sun,
  Trash2,
  Upload,
} from 'lucide-react';
import { AccentColor, api, UserPreferences } from '../../api/client';
import {
  AMBIANCE_OPTIONS,
  ANIMATION_OPTIONS,
  CUSTOM_SURFACE_TINTS,
  DEFAULT_PREFS,
  FOLDER_COLOR_OPTIONS,
  getMotionMode,
  MotionMode,
  PROGRESS_OPTIONS,
  resolveEffectiveTheme,
  setMotionMode,
} from '../../utils/theme';
import {
  ConfirmDialog,
  SectionHeader,
  SettingsCard,
  SettingsRow,
  SettingsSlider,
  SettingsSwitch,
} from './SettingsPrimitives';

interface AppearanceSettingsProps {
  prefs: UserPreferences;
  onPrefsChange: (next: UserPreferences) => void;
  onWallpaperChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export const THEMES: Array<{
  id: 'dark' | 'light' | 'system';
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
    desc: 'Palette sombre personnalisable',
    previewBg: '#020617',
    previewCard: '#0f172a',
    previewLine: '#334155',
    icon: Moon,
  },
  {
    id: 'light',
    label: 'Clair',
    desc: 'Interface lumineuse de jour',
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

export const ACCENTS: Array<{ id: AccentColor; label: string; swatch: string }> = [
  { id: 'sky', label: 'Bleu ciel', swatch: '#0ea5e9' },
  { id: 'indigo', label: 'Indigo', swatch: '#6366f1' },
  { id: 'violet', label: 'Violet', swatch: '#8b5cf6' },
  { id: 'emerald', label: 'Émeraude', swatch: '#10b981' },
  { id: 'cyan', label: 'Turquoise', swatch: '#06b6d4' },
  { id: 'amber', label: 'Ambre', swatch: '#f59e0b' },
  { id: 'coral', label: 'Corail chaud', swatch: '#f97316' },
  { id: 'rose', label: 'Rose', swatch: '#f43f5e' },
  { id: 'slate', label: 'Graphite', swatch: '#64748b' },
];

export const BACKGROUNDS: Array<{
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
      'radial-gradient(ellipse at 25% 0%, var(--cloud-ambient-glow), transparent 70%), radial-gradient(ellipse at 85% 20%, var(--cloud-ambient-glow-2), transparent 70%)',
  },
  {
    id: 'mesh',
    label: 'Halo',
    preview:
      'radial-gradient(circle at 20% 20%, var(--cloud-ambient-glow), transparent 55%), radial-gradient(circle at 80% 80%, var(--cloud-ambient-glow-2), transparent 55%)',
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
      'radial-gradient(rgba(148,163,184,0.4) 1px, transparent 1px), radial-gradient(ellipse at 50% 0%, var(--cloud-ambient-glow), transparent 70%)',
    size: '10px 10px, 100% 100%',
  },
];

export function AppearanceSettings({
  prefs,
  onPrefsChange,
  onWallpaperChanged,
  onNotify,
  onApiError,
}: AppearanceSettingsProps) {
  const [saveStatus, setSaveStatus] = useState<'idle' | 'saving' | 'saved'>('idle');
  const [uploadingWp, setUploadingWp] = useState(false);
  const [motionMode, setMotionModeState] = useState<MotionMode>(() => getMotionMode());
  const [simPct, setSimPct] = useState(42);
  const [confirmReset, setConfirmReset] = useState(false);
  const [resetting, setResetting] = useState(false);

  const simTimer = useRef<number | null>(null);
  const saveTimer = useRef<number | null>(null);
  const savedBadgeTimer = useRef<number | null>(null);
  const wpInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    return () => {
      if (simTimer.current) window.clearInterval(simTimer.current);
      if (saveTimer.current) window.clearTimeout(saveTimer.current);
      if (savedBadgeTimer.current) window.clearTimeout(savedBadgeTimer.current);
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

  const pendingPatchRef = useRef<Partial<UserPreferences>>({});

  function updatePref(patch: Partial<UserPreferences>, immediate = true) {
    const next: UserPreferences = { ...prefs, ...patch };
    onPrefsChange(next);
    pendingPatchRef.current = { ...pendingPatchRef.current, ...patch };

    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    if (savedBadgeTimer.current) window.clearTimeout(savedBadgeTimer.current);
    const delay = immediate ? 0 : 280;
    saveTimer.current = window.setTimeout(() => {
      const merged = pendingPatchRef.current;
      pendingPatchRef.current = {};
      setSaveStatus('saving');
      api
        .updatePreferences(merged)
        .then((saved) => {
          onPrefsChange(saved);
          setSaveStatus('saved');
          savedBadgeTimer.current = window.setTimeout(() => setSaveStatus('idle'), 2000);
        })
        .catch((err) => {
          setSaveStatus('idle');
          onApiError(err, 'Sauvegarde des préférences impossible.');
        });
    }, delay);
  }

  async function handleResetPrefs() {
    setResetting(true);
    const reset: Partial<UserPreferences> = {
      theme: DEFAULT_PREFS.theme,
      ambiance: DEFAULT_PREFS.ambiance,
      accent: DEFAULT_PREFS.accent,
      folderColor: DEFAULT_PREFS.folderColor,
      surfaceTint: DEFAULT_PREFS.surfaceTint,
      background: DEFAULT_PREFS.background,
      animation: DEFAULT_PREFS.animation,
      cardOpacity: DEFAULT_PREFS.cardOpacity,
      bgBlur: DEFAULT_PREFS.bgBlur,
      bgDim: DEFAULT_PREFS.bgDim,
      progress: DEFAULT_PREFS.progress,
      uiGlow: DEFAULT_PREFS.uiGlow,
      antiCoilWhine: DEFAULT_PREFS.antiCoilWhine,
    };
    setMotionMode('auto');
    setMotionModeState('auto');
    onPrefsChange({ ...prefs, ...reset });
    try {
      const saved = await api.updatePreferences(reset);
      onPrefsChange(saved);
      setConfirmReset(false);
      onNotify('ok', 'Apparence réinitialisée par défaut.');
    } catch (err) {
      onApiError(err, 'Réinitialisation impossible.');
    } finally {
      setResetting(false);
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

  const effectiveMode: 'dark' | 'light' =
    resolveEffectiveTheme(prefs.theme) === 'light' ? 'light' : 'dark';
  const effectiveAmbiance = prefs.theme === 'midnight' ? 'noir' : prefs.ambiance || 'graphite';
  const activeThemeObj =
    AMBIANCE_OPTIONS.find((a) => a.id === effectiveAmbiance) ?? AMBIANCE_OPTIONS[0];
  const isAutoAccent = !prefs.accent || prefs.accent === 'auto';
  const hasFixedSurfaceTint =
    Boolean(prefs.surfaceTint) && prefs.surfaceTint !== 'default' && prefs.surfaceTint !== 'accent';

  return (
    <div className="space-y-5">
      <SectionHeader
        title="Apparence"
        description="Thème, couleurs, fond d’écran, transparence et animations synchronisés sur tous vos appareils."
        saveStatus={saveStatus}
        actions={
          <button
            type="button"
            onClick={() => setConfirmReset(true)}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700/90 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-300 transition hover:bg-slate-800 hover:text-white"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>Réinitialiser</span>
          </button>
        }
      />

      {/* Carte 1 : Thème & Couleurs */}
      <SettingsCard
        icon={<Palette className="h-4 w-4" />}
        title="Thème & Couleurs"
        description="Mode d’affichage, thème visuel (Sombre & Clair), couleur d’accent, surfaces des panneaux et dossiers."
      >
        <div className="space-y-5">
          {/* Sélecteur de mode visuel */}
          <div>
            <div className="mb-2.5 text-xs font-medium text-slate-300">Mode d&apos;affichage</div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              {THEMES.map((t) => {
                const Icon = t.icon;
                const active =
                  prefs.theme === t.id || (t.id === 'dark' && prefs.theme === 'midnight');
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

          {/* Thèmes visuels complets (Sombre + Clair) */}
          <div className="border-t border-slate-800/70 pt-5">
            <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-slate-300">
              <span>Thème visuel</span>
              <span className="text-[11px] font-normal text-slate-500">
                Chaque thème possède sa propre palette {effectiveMode === 'light' ? 'claire' : 'sombre'} et sa couleur d&apos;accent
              </span>
            </div>
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-4">
              {AMBIANCE_OPTIONS.map((amb) => {
                const active = effectiveAmbiance === amb.id;
                const pal = amb[effectiveMode];
                return (
                  <button
                    key={amb.id}
                    type="button"
                    onClick={() =>
                      updatePref(
                        prefs.theme === 'midnight'
                          ? { theme: 'dark', ambiance: amb.id, accent: 'auto' }
                          : { ambiance: amb.id, accent: 'auto' },
                      )
                    }
                    className={`flex flex-col gap-2 rounded-xl border p-2.5 text-left transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                    }`}
                  >
                    <div
                      className="flex h-10 w-full items-end gap-1.5 overflow-hidden rounded-lg border p-1.5"
                      style={{ backgroundColor: pal.bg, borderColor: pal.border }}
                    >
                      <div
                        className="flex h-5 flex-1 items-center gap-1 rounded-sm border px-1.5"
                        style={{ backgroundColor: pal.card, borderColor: pal.border }}
                      >
                        <span
                          className="h-1.5 w-1/2 rounded-full opacity-75"
                          style={{ backgroundColor: pal.accent }}
                        />
                      </div>
                      <span
                        className="h-3 w-3 shrink-0 rounded-full"
                        style={{ backgroundColor: pal.accent }}
                      />
                    </div>
                    <div className="flex items-center justify-between gap-1">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-white">{amb.label}</div>
                        <div className="truncate text-[10px] text-slate-400">{amb.desc}</div>
                      </div>
                      {active && <Check className="h-3.5 w-3.5 shrink-0 text-sky-400" />}
                    </div>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Pastilles d'accent */}
          <div className="border-t border-slate-800/70 pt-5">
            <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-slate-300">
              <span>Couleur d&apos;accent</span>
              <span className="text-[11px] font-normal text-slate-500">
                Boutons actifs, liens, sélections et jauges
              </span>
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => updatePref({ accent: 'auto' })}
                className={`flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                  isAutoAccent
                    ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                    : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                }`}
              >
                <span
                  className="flex h-3.5 w-3.5 items-center justify-center rounded-full shadow-xs"
                  style={{ backgroundColor: activeThemeObj[effectiveMode].accent }}
                >
                  {isAutoAccent && <Check className="h-2.5 w-2.5 text-white" />}
                </span>
                <span>Du thème (auto)</span>
              </button>

              {ACCENTS.map((a) => {
                const active = prefs.accent === a.id;
                return (
                  <button
                    key={a.id}
                    type="button"
                    onClick={() => updatePref({ accent: a.id })}
                    className={`flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                    }`}
                  >
                    <span
                      className="flex h-3.5 w-3.5 items-center justify-center rounded-full shadow-xs"
                      style={{ backgroundColor: a.swatch }}
                    >
                      {active && <Check className="h-2.5 w-2.5 text-white" />}
                    </span>
                    <span>{a.label}</span>
                  </button>
                );
              })}
            </div>
            <p className="mt-2 text-[11px] text-slate-500">
              {isAutoAccent
                ? `Utilise automatiquement la couleur signature du thème ${activeThemeObj.label}.`
                : `Surcharge personnalisée active sur les contrôles — l’ambiance lumineuse de fond du thème ${activeThemeObj.label} reste préservée.`}
            </p>
          </div>

          {/* Surface des panneaux */}
          <div className="border-t border-slate-800/70 pt-5">
            <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-slate-300">
              <span>Surface des panneaux</span>
              <span className="text-[11px] font-normal text-slate-500">
                Teinte de fond des cartes, barres latérales et explorateur
              </span>
            </div>

            {hasFixedSurfaceTint && (
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-200">
                <span>
                  Une teinte fixe est active et remplace la couleur de carte du thème{' '}
                  <strong>{activeThemeObj.label}</strong>.
                </span>
                <button
                  type="button"
                  onClick={() => updatePref({ surfaceTint: 'default' })}
                  className="rounded-lg border border-amber-400/40 bg-amber-500/15 px-2.5 py-1 text-[11px] font-medium text-amber-100 transition hover:bg-amber-500/25"
                >
                  Repasser en Neutre
                </button>
              </div>
            )}

            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              {(
                [
                  {
                    id: 'default',
                    label: 'Neutre',
                    desc: 'Suit fidèlement les surfaces du thème choisi.',
                    bg: 'var(--color-slate-900)',
                    border: 'var(--color-slate-700)',
                  },
                  {
                    id: 'accent',
                    label: 'Assortie à l’accent',
                    desc: 'Infuse subtilement la couleur d’accent dans les panneaux.',
                    bg: 'color-mix(in srgb, var(--color-sky-500) 12%, var(--color-slate-900))',
                    border: 'color-mix(in srgb, var(--color-sky-400) 28%, var(--color-slate-800))',
                  },
                ] as const
              ).map((mode) => {
                const active = (prefs.surfaceTint || 'default') === mode.id;
                return (
                  <button
                    key={mode.id}
                    type="button"
                    onClick={() => updatePref({ surfaceTint: mode.id })}
                    className={`flex items-center justify-between gap-3 rounded-xl border p-3 text-left transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                    }`}
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span
                        className="h-7 w-9 shrink-0 rounded-lg border"
                        style={{ backgroundColor: mode.bg, borderColor: mode.border }}
                      />
                      <div className="min-w-0">
                        <div className="text-xs font-semibold text-white">{mode.label}</div>
                        <div className="truncate text-[10px] text-slate-400">{mode.desc}</div>
                      </div>
                    </div>
                    {active && <Check className="h-4 w-4 shrink-0 text-sky-400" />}
                  </button>
                );
              })}
            </div>

            <div className="mt-2.5 flex flex-wrap items-center gap-2">
              <span className="text-[11px] text-slate-500">Ou teinte fixe :</span>
              {CUSTOM_SURFACE_TINTS.map((t) => {
                const active = prefs.surfaceTint === t.id;
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => updatePref({ surfaceTint: t.id })}
                    className={`flex items-center gap-2 rounded-xl border px-2.5 py-1.5 text-xs font-medium transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                    }`}
                  >
                    <span
                      className="flex h-3.5 w-5 items-center justify-center rounded-sm border"
                      style={{ backgroundColor: t.swatch, borderColor: t.border }}
                    >
                      {active && <Check className="h-2.5 w-2.5 text-white" />}
                    </span>
                    <span>{t.label}</span>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Couleur globale des dossiers */}
          <div className="border-t border-slate-800/70 pt-5">
            <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-slate-300">
              <span>Couleur des dossiers</span>
              <span className="text-[11px] font-normal text-slate-500">
                Personnalisable aussi individuellement sur chaque dossier
              </span>
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => updatePref({ folderColor: 'accent' })}
                className={`flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                  prefs.folderColor === 'accent'
                    ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                    : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                }`}
              >
                <Folder
                  className="h-4 w-4 shrink-0"
                  style={{
                    color: 'var(--color-sky-400)',
                    fill: 'color-mix(in srgb, var(--color-sky-500) 24%, transparent)',
                  }}
                />
                <span>Assortie à l&apos;accent</span>
                {prefs.folderColor === 'accent' && <Check className="h-3 w-3 text-sky-400" />}
              </button>

              {FOLDER_COLOR_OPTIONS.map((c) => {
                const active = prefs.folderColor === c.id;
                return (
                  <button
                    key={c.id}
                    type="button"
                    onClick={() => updatePref({ folderColor: c.id })}
                    className={`flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 text-white ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-700'
                    }`}
                  >
                    <Folder
                      className="h-4 w-4 shrink-0"
                      style={{ color: c.stroke, fill: c.fill }}
                    />
                    <span>{c.label}</span>
                    {active && <Check className="h-3 w-3 text-sky-400" />}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      </SettingsCard>

      {/* Carte 2 : Arrière-plan & Transparence */}
      <SettingsCard
        icon={<ImageIcon className="h-4 w-4" />}
        title="Arrière-plan & Transparence"
        description="Choisissez un motif ou importez votre propre image (JPEG, PNG, WebP · 10 Mo max) et ajustez la transparence."
      >
        <div className="space-y-5">
          {/* Choix de motif d'arrière-plan */}
          <div>
            <div className="mb-2.5 text-xs font-medium text-slate-300">Motif d&apos;arrière-plan</div>
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-5">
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
          </div>

          {/* Actions image perso */}
          <div className="flex flex-wrap items-center gap-2">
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
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
            >
              <Upload className="h-3.5 w-3.5 text-sky-400" />
              <span>
                {uploadingWp
                  ? 'Envoi…'
                  : prefs.hasWallpaper
                    ? 'Changer mon image'
                    : 'Importer une image'}
              </span>
            </button>
            {prefs.hasWallpaper && (
              <button
                type="button"
                disabled={uploadingWp}
                onClick={handleDeleteWallpaper}
                className="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-300 transition hover:bg-rose-500/20 disabled:opacity-60"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>Supprimer l&apos;image</span>
              </button>
            )}
          </div>

          {/* Sliders Opacité, Assombrissement & Flou */}
          <div className="grid gap-3.5 border-t border-slate-800/70 pt-5 sm:grid-cols-3">
            <SettingsSlider
              label="Opacité des panneaux"
              value={prefs.cardOpacity}
              min={40}
              max={100}
              step={2}
              unit="%"
              description="Effet verre dépoli laissant voir le fond."
              onChange={(v) => updatePref({ cardOpacity: v }, false)}
            />
            <SettingsSlider
              label="Assombrissement de l’image"
              value={prefs.bgDim ?? 40}
              min={0}
              max={80}
              step={5}
              unit="%"
              disabled={!(prefs.background === 'custom' && prefs.hasWallpaper)}
              description={
                prefs.background === 'custom' && prefs.hasWallpaper
                  ? 'Voile sombre pour préserver la lisibilité.'
                  : 'Actif avec une image perso.'
              }
              onChange={(v) => updatePref({ bgDim: v }, false)}
            />
            <SettingsSlider
              label="Flou de l’image"
              value={prefs.bgBlur}
              min={0}
              max={24}
              step={1}
              unit=" px"
              disabled={!(prefs.background === 'custom' && prefs.hasWallpaper)}
              description={
                prefs.background === 'custom' && prefs.hasWallpaper
                  ? 'Adoucit les détails derrière les panneaux.'
                  : 'Actif avec une image perso.'
              }
              onChange={(v) => updatePref({ bgBlur: v }, false)}
            />
          </div>

          <SettingsRow
            title="Halos de lumière (interface & panneaux)"
            description="Ombres et reflets subtils autour des cartes et panneaux. Indépendant de la page de connexion."
            control={
              <SettingsSwitch
                ariaLabel="Halos de lumière interface"
                checked={prefs.uiGlow !== false}
                onChange={(checked) => updatePref({ uiGlow: checked })}
              />
            }
          />
        </div>
      </SettingsCard>

      {/* Carte 3 : Animations & Barres de progression */}
      <SettingsCard
        icon={<Sparkles className="h-4 w-4" />}
        title="Animations & Effets"
        description="Personnalisez l’animation d’arrière-plan et le style des jauges de stockage et de transfert."
        headerRight={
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
        }
      >
        <div className="space-y-5">
          <div>
            <div className="mb-2.5 text-xs font-medium text-slate-300">
              Animation d&apos;arrière-plan (10 effets fluides)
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

          <div className="border-t border-slate-800/70 pt-5">
            <div className="mb-2.5 text-xs font-medium text-slate-300">Barres de progression</div>
            <div className="mb-3.5 grid grid-cols-1 gap-2.5 sm:grid-cols-2 md:grid-cols-3">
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

            <div className="rounded-xl border border-slate-800/80 bg-slate-950/50 p-3.5">
              <div className="mb-2 flex items-center justify-between gap-2 text-xs">
                <span className="text-slate-300">
                  Aperçu transfert · <strong className="font-mono text-sky-400">{simPct} %</strong>
                </span>
                <button
                  type="button"
                  onClick={runProgressSim}
                  className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 transition hover:bg-slate-800"
                >
                  <Play className="h-3 w-3 text-sky-400" />
                  <span>Simuler</span>
                </button>
              </div>
              <div className="cloud-progress h-2.5 w-full">
                <i className="cloud-progress-fill" style={{ width: `${simPct}%` }} />
              </div>
            </div>
          </div>

          <div className="border-t border-slate-800/70 pt-5">
            <SettingsRow
              title="Mode anti coil whine"
              description="Désactive les animations d'arrière-plan, le flou d'arrière-plan (backdrop-filter) et les effets lumineux continus pour limiter la charge GPU."
              control={
                <SettingsSwitch
                  ariaLabel="Mode anti coil whine"
                  checked={prefs.antiCoilWhine === true}
                  onChange={(checked) => updatePref({ antiCoilWhine: checked })}
                />
              }
            />
          </div>
        </div>
      </SettingsCard>

      <ConfirmDialog
        open={confirmReset}
        title="Réinitialiser l’apparence ?"
        description="Tous vos réglages de thème, couleurs, surfaces, fond d’écran, transparence et animations seront remis à leurs valeurs par défaut (vos réglages de l’onglet Général sont conservés)."
        confirmLabel="Réinitialiser"
        tone="warning"
        busy={resetting}
        onConfirm={() => void handleResetPrefs()}
        onCancel={() => setConfirmReset(false)}
      />
    </div>
  );
}
