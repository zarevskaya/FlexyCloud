import {
  AnimationPreset,
  Branding,
  DarkAmbiance,
  DashboardPreferences,
  ProgressFx,
  SurfaceTint,
  UserPreferences,
} from '../api/client';

const PREFS_CACHE_KEY = 'flexycloud.ui';
const LEGACY_PREFS_CACHE_KEY = 'cloud_prefs_v1';
const MOTION_CACHE_KEY = 'cloud_motion_v1';

export type MotionMode = 'auto' | 'always';

export const DEFAULT_DASHBOARD_PREFS: DashboardPreferences = {
  quickActions: true,
  kpiFiles: true,
  kpiFavorites: true,
  kpiShares: true,
  kpiTrash: true,
  storage: true,
  storageCategories: true,
  recentFiles: true,
  recentFilesLimit: 6,
  syncJobs: true,
  services: true,
  recentActivity: true,
  recentActivityLimit: 6,
  adminOverview: true,
};

export const DEFAULT_PREFS: UserPreferences = {
  theme: 'dark',
  ambiance: 'graphite',
  accent: 'auto',
  folderColor: 'accent',
  surfaceTint: 'default',
  density: 'comfortable',
  defaultView: 'list',
  filesLayout: 'centered',
  filesClickBehavior: 'resume',
  showPreviews: true,
  trashAutoEmpty: true,
  trashRetentionDays: 0,
  startTab: 'files',
  background: 'aurora',
  animation: 'aurora-flow',
  cardOpacity: 90,
  bgBlur: 6,
  bgDim: 40,
  progress: 'shimmer',
  uiGlow: true,
  antiCoilWhine: false,
  hasWallpaper: false,
  dashboard: DEFAULT_DASHBOARD_PREFS,
};

export const PROGRESS_OPTIONS: Array<{
  id: ProgressFx;
  label: string;
  desc: string;
}> = [
  { id: 'aucun', label: 'Sobre', desc: 'Dégradé simple aux couleurs du thème, sans animation.' },
  { id: 'shimmer', label: 'Reflet glissant', desc: 'Un éclat lumineux doux qui parcourt la barre.' },
  { id: 'pulse', label: 'Pointe lumineuse', desc: 'Une lueur qui respire au bout de la progression.' },
  { id: 'rayures', label: 'Rayures animées', desc: 'Fines bandes obliques qui avancent en continu.' },
  { id: 'flux', label: 'Dégradé fluide', desc: 'Les couleurs du thème qui ondulent doucement.' },
  { id: 'neon', label: 'Reflet + pointe', desc: 'Reflet glissant et pointe lumineuse combinés.' },
];

export interface ThemePalettePreview {
  bg: string;
  card: string;
  border: string;
  accent: string;
}

export const AMBIANCE_OPTIONS: Array<{
  id: DarkAmbiance;
  label: string;
  desc: string;
  bg: string;
  card: string;
  border: string;
  dark: ThemePalettePreview;
  light: ThemePalettePreview;
}> = [
  {
    id: 'graphite',
    label: 'Graphite',
    desc: 'Ardoise équilibrée',
    bg: '#020617',
    card: '#0f172a',
    border: '#1e293b',
    dark: { bg: '#020617', card: '#0f172a', border: '#1e293b', accent: '#0ea5e9' },
    light: { bg: '#f1f5f9', card: '#ffffff', border: '#cbd5e1', accent: '#0284c7' },
  },
  {
    id: 'noir',
    label: 'OLED Noir pur',
    desc: 'Contraste maximal',
    bg: '#000000',
    card: '#0a0a0c',
    border: '#1c1c21',
    dark: { bg: '#000000', card: '#0a0a0c', border: '#1c1c21', accent: '#0ea5e9' },
    light: { bg: '#ffffff', card: '#fafafa', border: '#d4d4d8', accent: '#0284c7' },
  },
  {
    id: 'nuit',
    label: 'Nuit polaire',
    desc: 'Bleu nocturne profond',
    bg: '#070b14',
    card: '#0d1526',
    border: '#1b2842',
    dark: { bg: '#070b14', card: '#0d1526', border: '#1b2842', accent: '#38bdf8' },
    light: { bg: '#edf2f9', card: '#ffffff', border: '#bdcee6', accent: '#0284c7' },
  },
  {
    id: 'moka',
    label: 'Moka Café',
    desc: 'Brun chaud & crème',
    bg: '#140f0c',
    card: '#1f1713',
    border: '#33261f',
    dark: { bg: '#140f0c', card: '#1f1713', border: '#33261f', accent: '#d4915e' },
    light: { bg: '#f6f0e9', card: '#fffbf6', border: '#d5c4b3', accent: '#a46234' },
  },
  {
    id: 'catppuccin',
    label: 'Catppuccin',
    desc: 'Mocha / Latte',
    bg: '#181825',
    card: '#1e1e2e',
    border: '#313244',
    dark: { bg: '#181825', card: '#1e1e2e', border: '#313244', accent: '#cba6f7' },
    light: { bg: '#eff1f5', card: '#ffffff', border: '#ccd0da', accent: '#8839ef' },
  },
  {
    id: 'gruvbox',
    label: 'Gruvbox',
    desc: 'Terreux & ambré',
    bg: '#1d2021',
    card: '#282828',
    border: '#3c3836',
    dark: { bg: '#1d2021', card: '#282828', border: '#3c3836', accent: '#fabd2f' },
    light: { bg: '#fbf1c7', card: '#fdf6d7', border: '#d5c4a1', accent: '#b57614' },
  },
  {
    id: 'nord',
    label: 'Nord',
    desc: 'Arctique & glacier',
    bg: '#242933',
    card: '#2e3440',
    border: '#3b4252',
    dark: { bg: '#242933', card: '#2e3440', border: '#3b4252', accent: '#88c0d0' },
    light: { bg: '#eceff4', card: '#f8fafc', border: '#c5cedd', accent: '#5e81ac' },
  },
  {
    id: 'tokyo',
    label: 'Tokyo Night',
    desc: 'Néon nocturne / Jour',
    bg: '#16161e',
    card: '#1a1b26',
    border: '#292e42',
    dark: { bg: '#16161e', card: '#1a1b26', border: '#292e42', accent: '#7aa2f7' },
    light: { bg: '#e1e2e7', card: '#f4f5f9', border: '#b9bdd0', accent: '#2e7de9' },
  },
  {
    id: 'dracula',
    label: 'Dracula',
    desc: 'Violet & magenta',
    bg: '#21222c',
    card: '#282a36',
    border: '#383b4d',
    dark: { bg: '#21222c', card: '#282a36', border: '#383b4d', accent: '#bd93f9' },
    light: { bg: '#f6f5fa', card: '#ffffff', border: '#cec9e3', accent: '#7c3aed' },
  },
  {
    id: 'rose-pine',
    label: 'Rosé Pine',
    desc: 'Velours & aube rosée',
    bg: '#15131f',
    card: '#1f1d2e',
    border: '#2c293f',
    dark: { bg: '#15131f', card: '#1f1d2e', border: '#2c293f', accent: '#ebbcba' },
    light: { bg: '#faf4ed', card: '#fffaf3', border: '#dfd2c4', accent: '#d7827e' },
  },
  {
    id: 'forest',
    label: 'Everforest',
    desc: 'Vert forêt organique',
    bg: '#1a2023',
    card: '#232a2e',
    border: '#343f44',
    dark: { bg: '#1a2023', card: '#232a2e', border: '#343f44', accent: '#a7c080' },
    light: { bg: '#fdf6e3', card: '#fffbf0', border: '#dcd3b8', accent: '#6e9438' },
  },
];

export const SURFACE_TINT_OPTIONS: Array<{
  id: SurfaceTint;
  label: string;
  swatch: string;
  border: string;
}> = [
  { id: 'default', label: 'Neutre', swatch: 'var(--color-slate-900)', border: 'var(--color-slate-700)' },
  {
    id: 'accent',
    label: 'Assortie à l’accent',
    swatch: 'color-mix(in srgb, var(--color-sky-500) 12%, var(--color-slate-900))',
    border: 'color-mix(in srgb, var(--color-sky-400) 28%, var(--color-slate-800))',
  },
  { id: 'navy', label: 'Bleu nuit', swatch: '#0c2340', border: '#1b3d66' },
  { id: 'indigo', label: 'Indigo', swatch: '#1b1846', border: '#332e73' },
  { id: 'emerald', label: 'Émeraude', swatch: '#072d25', border: '#125244' },
  { id: 'amber', label: 'Ambre chaud', swatch: '#2e1e0a', border: '#593b14' },
  { id: 'rose', label: 'Bordeaux', swatch: '#32111d', border: '#5e2036' },
  { id: 'carbon', label: 'Carbone', swatch: '#090a0d', border: '#20232b' },
];

export const CUSTOM_SURFACE_TINTS = SURFACE_TINT_OPTIONS.filter(
  (t) => t.id !== 'default' && t.id !== 'accent' && t.id !== 'carbon',
);

export const ANIMATION_OPTIONS: Array<{
  id: AnimationPreset;
  label: string;
  desc: string;
}> = [
  { id: 'none', label: 'Aucune', desc: 'Fond statique' },
  { id: 'aurora-flow', label: 'Dérive boréale', desc: 'Halos ondulants' },
  { id: 'starfield', label: 'Champ d’étoiles', desc: 'Scintillement doux' },
  { id: 'particles', label: 'Particules', desc: 'Lucioles ascendantes' },
  { id: 'waves', label: 'Vagues fluides', desc: 'Rubans marins' },
  { id: 'meteor', label: 'Étoiles filantes', desc: 'Traînées célestes' },
  { id: 'pulse-rings', label: 'Ondes radar', desc: 'Cercles concentriques' },
  { id: 'bokeh', label: 'Bokeh cinéma', desc: 'Disques floutés' },
  { id: 'matrix-rain', label: 'Pluie numérique', desc: 'Colonnes lumineuses' },
  { id: 'prism', label: 'Prisme rotatif', desc: 'Faisceau irisé' },
  { id: 'snow', label: 'Flocons doux', desc: 'Chute apaisante' },
];

export const FOLDER_COLOR_OPTIONS: Array<{
  id: 'amber' | 'sky' | 'violet' | 'emerald' | 'cyan' | 'rose' | 'slate';
  label: string;
  stroke: string;
  fill: string;
}> = [
  { id: 'amber', label: 'Ambre', stroke: '#fbbf24', fill: 'rgba(245, 158, 11, 0.24)' },
  { id: 'sky', label: 'Bleu', stroke: '#38bdf8', fill: 'rgba(14, 165, 233, 0.24)' },
  { id: 'violet', label: 'Violet', stroke: '#a78bfa', fill: 'rgba(139, 92, 246, 0.24)' },
  { id: 'emerald', label: 'Émeraude', stroke: '#34d399', fill: 'rgba(16, 185, 129, 0.24)' },
  { id: 'cyan', label: 'Turquoise', stroke: '#22d3ee', fill: 'rgba(6, 182, 212, 0.24)' },
  { id: 'rose', label: 'Corail', stroke: '#fb7185', fill: 'rgba(244, 63, 94, 0.24)' },
  { id: 'slate', label: 'Ardoise', stroke: '#94a3b8', fill: 'rgba(148, 163, 184, 0.22)' },
];

export function getFolderIconStyle(
  folderColor: string | null | undefined,
  globalColor: UserPreferences['folderColor'],
): { color: string; fill: string } {
  const key = folderColor || globalColor;
  if (!key || key === 'accent') {
    return {
      color: 'var(--color-sky-400)',
      fill: 'color-mix(in srgb, var(--color-sky-500) 24%, transparent)',
    };
  }
  const found = FOLDER_COLOR_OPTIONS.find((c) => c.id === key);
  if (found) {
    return { color: found.stroke, fill: found.fill };
  }
  return {
    color: 'var(--color-sky-400)',
    fill: 'color-mix(in srgb, var(--color-sky-500) 24%, transparent)',
  };
}

export const DEFAULT_BRANDING: Branding = {
  appName: 'FlexyCloud',
  subtitle: 'Espace personnel',
  loginOpacity: 90,
  loginBlur: 6,
  loginDim: 40,
  loginGlow: true,
  loginBackground: 'aurora',
  loginAnimation: 'aurora-flow',
  loginAccent: 'sky',
  hasLoginBg: false,
};

export function getMotionMode(): MotionMode {
  try {
    return window.localStorage.getItem(MOTION_CACHE_KEY) === 'always' ? 'always' : 'auto';
  } catch {
    return 'auto';
  }
}

export function setMotionMode(mode: MotionMode): void {
  try {
    if (mode === 'always') {
      window.localStorage.setItem(MOTION_CACHE_KEY, 'always');
    } else {
      window.localStorage.removeItem(MOTION_CACHE_KEY);
    }
  } catch {
    // ignore
  }
  document.documentElement.setAttribute('data-motion', mode);
}

export function loadCachedPreferences(): UserPreferences {
  try {
    let raw = window.localStorage.getItem(PREFS_CACHE_KEY);
    let migratedFromLegacy = false;
    if (!raw) {
      raw = window.localStorage.getItem(LEGACY_PREFS_CACHE_KEY);
      migratedFromLegacy = Boolean(raw);
    }
    if (!raw) return DEFAULT_PREFS;
    const parsed = JSON.parse(raw) as Partial<UserPreferences>;
    const merged: UserPreferences = {
      ...DEFAULT_PREFS,
      ...parsed,
      dashboard: {
        ...DEFAULT_DASHBOARD_PREFS,
        ...(parsed.dashboard ?? {}),
      },
    };
    if (migratedFromLegacy) {
      try {
        window.localStorage.setItem(PREFS_CACHE_KEY, JSON.stringify(merged));
        window.localStorage.removeItem(LEGACY_PREFS_CACHE_KEY);
      } catch {
        // ignore quota errors
      }
    }
    return merged;
  } catch {
    return DEFAULT_PREFS;
  }
}

export function saveCachedPreferences(prefs: UserPreferences): void {
  try {
    window.localStorage.setItem(PREFS_CACHE_KEY, JSON.stringify(prefs));
  } catch {
    // ignore quota errors
  }
}

export function resolveEffectiveTheme(mode: UserPreferences['theme']): 'dark' | 'midnight' | 'light' {
  if (mode === 'system') {
    if (typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: light)').matches) {
      return 'light';
    }
    return 'dark';
  }
  return mode;
}

export function applyPreferencesToDOM(prefs: UserPreferences): void {
  const root = document.documentElement;
  const eff = resolveEffectiveTheme(prefs.theme);
  root.setAttribute('data-theme', eff);
  root.setAttribute('data-mode', eff === 'light' ? 'light' : 'dark');
  root.setAttribute('data-bg', prefs.ambiance || 'graphite');
  if (!prefs.accent || prefs.accent === 'auto') {
    root.removeAttribute('data-accent');
  } else {
    root.setAttribute('data-accent', prefs.accent);
  }
  root.setAttribute('data-surface', prefs.surfaceTint || 'default');
  root.setAttribute('data-density', prefs.density);
  root.setAttribute('data-progress', prefs.progress || 'shimmer');
  root.setAttribute('data-ui-glow', prefs.uiGlow === false ? 'off' : 'on');
  root.setAttribute('data-anti-coil-whine', prefs.antiCoilWhine ? 'on' : 'off');
  root.setAttribute('data-motion', getMotionMode());
  root.setAttribute('data-has-bg', prefs.background !== 'none' || prefs.animation !== 'none' ? '1' : '0');
  root.classList.toggle('dark', eff !== 'light');
  root.style.setProperty('--cloud-card-opacity', String(Math.max(40, Math.min(100, prefs.cardOpacity)) / 100));

  const ambObj = AMBIANCE_OPTIONS.find((a) => a.id === prefs.ambiance) ?? AMBIANCE_OPTIONS[0];
  const themeColor =
    eff === 'light'
      ? ambObj.light.bg
      : eff === 'midnight'
        ? '#03050a'
        : ambObj.dark.bg;
  const colorScheme = eff === 'light' ? 'light' : 'dark';

  const metaTheme = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (metaTheme) {
    metaTheme.setAttribute('content', themeColor);
  }
  const metaScheme = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (metaScheme) {
    metaScheme.setAttribute('content', colorScheme);
  }
}

export function applyBrandingToDocument(branding: Branding): void {
  document.title = branding.subtitle
    ? `${branding.appName} — ${branding.subtitle}`
    : branding.appName;
}
