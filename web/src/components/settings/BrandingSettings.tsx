import { FormEvent, useEffect, useRef, useState } from 'react';
import { Cloud, Sliders, Trash2, Upload } from 'lucide-react';
import {
  AnimationPreset,
  api,
  BackgroundPreset,
  Branding,
  UserPreferences,
} from '../../api/client';
import { ANIMATION_OPTIONS } from '../../utils/theme';
import { AppBackground } from '../AppBackground';
import { ACCENTS, BACKGROUNDS } from './AppearanceSettings';
import {
  DirtySaveBar,
  SectionHeader,
  SettingsCard,
  SettingsRow,
  SettingsSlider,
  SettingsSwitch,
} from './SettingsPrimitives';

interface BrandingSettingsProps {
  branding: Branding;
  onBrandingChange: (next: Branding) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function BrandingSettings({
  branding,
  onBrandingChange,
  onNotify,
  onApiError,
}: BrandingSettingsProps) {
  const [appName, setAppName] = useState(branding.appName);
  const [subtitle, setSubtitle] = useState(branding.subtitle);
  const [loginOpacity, setLoginOpacity] = useState(branding.loginOpacity);
  const [loginBlur, setLoginBlur] = useState(branding.loginBlur);
  const [loginDim, setLoginDim] = useState(branding.loginDim ?? 40);
  const [loginGlow, setLoginGlow] = useState(branding.loginGlow !== false);
  const [loginBackground, setLoginBackground] = useState<BackgroundPreset>(
    branding.loginBackground || 'aurora',
  );
  const [loginAnimation, setLoginAnimation] = useState<AnimationPreset>(
    branding.loginAnimation || 'aurora-flow',
  );
  const [loginAccent, setLoginAccent] = useState<UserPreferences['accent']>(
    branding.loginAccent || 'sky',
  );
  const [savingBrand, setSavingBrand] = useState(false);
  const [uploadingLoginWp, setUploadingLoginWp] = useState(false);
  const loginWpInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setAppName(branding.appName);
    setSubtitle(branding.subtitle);
    setLoginOpacity(branding.loginOpacity);
    setLoginBlur(branding.loginBlur);
    setLoginDim(branding.loginDim ?? 40);
    setLoginGlow(branding.loginGlow !== false);
    setLoginBackground(branding.loginBackground || 'aurora');
    setLoginAnimation(branding.loginAnimation || 'aurora-flow');
    setLoginAccent(branding.loginAccent || 'sky');
  }, [branding]);

  const isDirty =
    appName !== branding.appName ||
    subtitle !== branding.subtitle ||
    loginOpacity !== branding.loginOpacity ||
    loginBlur !== branding.loginBlur ||
    loginDim !== (branding.loginDim ?? 40) ||
    loginGlow !== (branding.loginGlow !== false) ||
    loginBackground !== (branding.loginBackground || 'aurora') ||
    loginAnimation !== (branding.loginAnimation || 'aurora-flow') ||
    loginAccent !== (branding.loginAccent || 'sky');

  function handleReset() {
    setAppName(branding.appName);
    setSubtitle(branding.subtitle);
    setLoginOpacity(branding.loginOpacity);
    setLoginBlur(branding.loginBlur);
    setLoginDim(branding.loginDim ?? 40);
    setLoginGlow(branding.loginGlow !== false);
    setLoginBackground(branding.loginBackground || 'aurora');
    setLoginAnimation(branding.loginAnimation || 'aurora-flow');
    setLoginAccent(branding.loginAccent || 'sky');
  }

  async function handleSaveBranding(e: FormEvent) {
    e.preventDefault();
    if (!appName.trim()) {
      onNotify('err', 'Le nom du cloud ne peut pas être vide.');
      return;
    }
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
    <form onSubmit={handleSaveBranding} className="space-y-5">
      <SectionHeader
        title="Identité & Page de connexion"
        description="Personnalisez le nom de votre instance et l’apparence de l’écran d’authentification pour tous les utilisateurs."
      />

      <SettingsCard
        icon={<Sliders className="h-4 w-4" />}
        iconBgClass="bg-violet-500/12 text-violet-400"
        title="Aperçu & Identité du Cloud"
        description="Les modifications s’affichent en direct dans la prévisualisation ci-dessous."
      >
        <div className="space-y-4">
          {/* Aperçu en direct */}
          <div
            data-accent={loginAccent}
            className="relative flex h-52 items-center justify-center overflow-hidden rounded-2xl border border-slate-800 bg-slate-950 p-4"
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
            <span className="absolute top-2.5 right-3 z-10 rounded-full bg-slate-950/75 px-2.5 py-0.5 text-[10px] text-slate-300">
              Aperçu en direct
            </span>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">Nom du cloud</label>
              <input
                type="text"
                required
                maxLength={48}
                value={appName}
                onChange={(e) => setAppName(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">Sous-titre</label>
              <input
                type="text"
                maxLength={64}
                value={subtitle}
                onChange={(e) => setSubtitle(e.target.value)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3.5 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              />
            </div>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-3">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">
                Ambiance connexion
              </label>
              <select
                value={loginBackground}
                onChange={(e) => setLoginBackground(e.target.value as BackgroundPreset)}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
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
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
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
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                {ACCENTS.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.label}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="grid gap-3.5 sm:grid-cols-3">
            <SettingsSlider
              label="Opacité carte"
              value={loginOpacity}
              min={0}
              max={100}
              step={5}
              unit="%"
              onChange={setLoginOpacity}
            />
            <SettingsSlider
              label="Assombrissement"
              value={loginDim}
              min={0}
              max={80}
              step={5}
              unit="%"
              onChange={setLoginDim}
            />
            <SettingsSlider
              label="Flou du fond"
              value={loginBlur}
              min={0}
              max={24}
              step={1}
              unit=" px"
              onChange={setLoginBlur}
            />
          </div>

          <SettingsRow
            title="Halos de lumière sur la carte de connexion"
            description="Lueur assortie à l’accent autour du logo et du formulaire de connexion."
            control={
              <SettingsSwitch
                ariaLabel="Halos de lumière sur la carte de connexion"
                checked={loginGlow}
                onChange={setLoginGlow}
              />
            }
          />

          <div className="flex flex-wrap items-center gap-2 pt-1">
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
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-60"
            >
              <Upload className="h-3.5 w-3.5 text-sky-400" />
              <span>
                {uploadingLoginWp
                  ? 'Envoi…'
                  : branding.hasLoginBg
                    ? 'Changer le fond connexion'
                    : 'Importer un fond connexion'}
              </span>
            </button>
            {branding.hasLoginBg && (
              <button
                type="button"
                disabled={uploadingLoginWp}
                onClick={handleDeleteLoginWallpaper}
                className="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-300 transition hover:bg-rose-500/20"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>Supprimer l&apos;image</span>
              </button>
            )}
          </div>
        </div>
      </SettingsCard>

      <DirtySaveBar
        dirty={isDirty}
        saving={savingBrand}
        disabled={!appName.trim()}
        onReset={handleReset}
        saveLabel="Enregistrer l’identité"
        isFormSubmit
      />
    </form>
  );
}
