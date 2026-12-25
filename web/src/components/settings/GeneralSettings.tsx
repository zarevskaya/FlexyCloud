import { useEffect, useRef, useState } from 'react';
import { Check, Eye, FolderOpen, Layout, MousePointerClick, Trash2 } from 'lucide-react';
import { api, UserPreferences } from '../../api/client';
import { SectionHeader, SettingsCard, SettingsRow, SettingsSwitch } from './SettingsPrimitives';

interface GeneralSettingsProps {
  prefs: UserPreferences;
  onPrefsChange: (next: UserPreferences) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function GeneralSettings({ prefs, onPrefsChange, onApiError }: GeneralSettingsProps) {
  const [saveStatus, setSaveStatus] = useState<'idle' | 'saving' | 'saved'>('idle');
  const savedTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (savedTimer.current) window.clearTimeout(savedTimer.current);
    };
  }, []);

  async function updatePref(patch: Partial<UserPreferences>) {
    const prev = prefs;
    onPrefsChange({ ...prefs, ...patch });
    setSaveStatus('saving');
    if (savedTimer.current) window.clearTimeout(savedTimer.current);
    try {
      const saved = await api.updatePreferences(patch);
      onPrefsChange(saved);
      setSaveStatus('saved');
      savedTimer.current = window.setTimeout(() => setSaveStatus('idle'), 2000);
    } catch (err) {
      onPrefsChange(prev);
      setSaveStatus('idle');
      onApiError(err, 'Sauvegarde des préférences impossible.');
    }
  }

  return (
    <div className="space-y-5">
      <SectionHeader
        title="Général & Ergonomie"
        description="Personnalisez l’affichage de vos fichiers, l’onglet de démarrage et la gestion de votre corbeille."
        saveStatus={saveStatus}
      />

      {/* Navigation & Démarrage */}
      <SettingsCard
        icon={<Layout className="h-4 w-4" />}
        title="Navigation & Affichage"
        description="Adaptez la densité de l’interface, la vue par défaut et l’onglet affiché à la connexion."
      >
        <div className="grid gap-4 sm:grid-cols-3">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300">Densité</label>
            <select
              value={prefs.density}
              onChange={(e) =>
                void updatePref({ density: e.target.value as UserPreferences['density'] })
              }
              className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="comfortable">Confortable</option>
              <option value="compact">Compacte</option>
            </select>
            <p className="mt-1 text-[10px] text-slate-500">Hauteur des lignes dans les listes.</p>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300">
              Vue par défaut
            </label>
            <select
              value={prefs.defaultView}
              onChange={(e) =>
                void updatePref({ defaultView: e.target.value as UserPreferences['defaultView'] })
              }
              className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="list">Liste détaillée</option>
              <option value="grid">Grille / Galerie</option>
            </select>
            <p className="mt-1 text-[10px] text-slate-500">Affichage initial de vos dossiers.</p>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-300">
              Onglet à l&apos;ouverture
            </label>
            <select
              value={prefs.startTab}
              onChange={(e) =>
                void updatePref({ startTab: e.target.value as UserPreferences['startTab'] })
              }
              className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="dashboard">Tableau de bord</option>
              <option value="files">Fichiers</option>
              <option value="favorites">Favoris</option>
              <option value="shares">Partages</option>
              <option value="trash">Corbeille</option>
            </select>
            <p className="mt-1 text-[10px] text-slate-500">Page ouverte dès la connexion.</p>
          </div>
        </div>
      </SettingsCard>

      {/* Mes fichiers : Mise en page & Comportement */}
      <SettingsCard
        icon={<FolderOpen className="h-4 w-4" />}
        title="Explorateur « Mes fichiers »"
        description="Choisissez la disposition de la zone fichiers et l’affichage des miniatures."
      >
        <div className="space-y-4">
          <div>
            <div className="mb-2 text-xs font-medium text-slate-300">Mise en page</div>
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
                    onClick={() => void updatePref({ filesLayout: opt.id })}
                    className={`flex flex-col gap-2 rounded-xl border p-3 text-left transition ${
                      active
                        ? 'border-sky-500 bg-sky-500/10 ring-1 ring-sky-500/40'
                        : 'border-slate-800 bg-slate-950/60 hover:border-slate-700'
                    }`}
                  >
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

          <div className="space-y-2.5">
            <SettingsRow
              icon={<MousePointerClick className="h-4 w-4 text-sky-400" />}
              title="Clic sur « Mes fichiers » dans le menu"
              description="Détermine si vous retrouvez votre dernier dossier ou la racine."
              control={
                <select
                  aria-label="Comportement au clic sur Mes fichiers"
                  value={prefs.filesClickBehavior || 'resume'}
                  onChange={(e) =>
                    void updatePref({
                      filesClickBehavior: e.target.value as UserPreferences['filesClickBehavior'],
                    })
                  }
                  className="rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-1.5 text-xs text-white focus:border-sky-500 focus:outline-none"
                >
                  <option value="resume">Dernier dossier ouvert</option>
                  <option value="root">Toujours revenir à la racine</option>
                </select>
              }
            />

            <SettingsRow
              icon={<Eye className="h-4 w-4 text-sky-400" />}
              title="Aperçus et miniatures des fichiers"
              description={
                prefs.showPreviews !== false
                  ? 'Affiche les miniatures d’images dans la liste, la grille et les favoris.'
                  : 'Affiche uniquement des icônes de type (plus léger et épuré).'
              }
              control={
                <SettingsSwitch
                  ariaLabel="Afficher les aperçus et miniatures"
                  checked={prefs.showPreviews !== false}
                  onChange={(checked) => void updatePref({ showPreviews: checked })}
                />
              }
            />
          </div>
        </div>
      </SettingsCard>

      {/* Corbeille personnelle */}
      <SettingsCard
        icon={<Trash2 className="h-4 w-4" />}
        iconBgClass="bg-rose-500/12 text-rose-400"
        title="Ma corbeille"
        description="Configurez le nettoyage automatique de vos fichiers supprimés (propre à votre compte)."
      >
        <div className="space-y-2.5">
          <SettingsRow
            title="Vidage automatique de la corbeille"
            description={
              prefs.trashAutoEmpty !== false
                ? 'Les éléments expirés sont purgés automatiquement.'
                : 'Vos fichiers en corbeille restent conservés jusqu’au vidage manuel.'
            }
            control={
              <SettingsSwitch
                ariaLabel="Vidage automatique de la corbeille"
                checked={prefs.trashAutoEmpty !== false}
                onChange={(checked) => void updatePref({ trashAutoEmpty: checked })}
              />
            }
          />

          <SettingsRow
            title="Durée de conservation avant suppression"
            description="Surcharge le réglage global de l’instance pour votre compte uniquement."
            disabled={prefs.trashAutoEmpty === false}
            control={
              <select
                aria-label="Durée de conservation de la corbeille"
                disabled={prefs.trashAutoEmpty === false}
                value={prefs.trashRetentionDays || 0}
                onChange={(e) =>
                  void updatePref({ trashRetentionDays: Number(e.target.value) || 0 })
                }
                className="rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-1.5 text-xs text-white focus:border-sky-500 focus:outline-none disabled:opacity-50"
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
            }
          />
        </div>
      </SettingsCard>
    </div>
  );
}
