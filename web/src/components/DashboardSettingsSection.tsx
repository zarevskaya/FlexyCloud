import { useEffect, useRef, useState } from 'react';
import {
  Activity,
  Clock,
  FolderOpen,
  HardDrive,
  LayoutDashboard,
  RefreshCw,
  RotateCcw,
  Settings,
  Share2,
  Sparkles,
  Star,
  Trash2,
  Users,
} from 'lucide-react';
import { api, DashboardPreferences, User, UserPreferences } from '../api/client';
import { DEFAULT_DASHBOARD_PREFS } from '../utils/theme';
import {
  SectionHeader,
  SettingsCard,
  SettingsRow,
  SettingsSwitch,
} from './settings/SettingsPrimitives';

interface DashboardSettingsSectionProps {
  user: User;
  prefs: UserPreferences;
  onPrefsChange: (next: UserPreferences) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const LIMIT_OPTIONS = [4, 6, 10, 15];

export function DashboardSettingsSection({
  user,
  prefs,
  onPrefsChange,
  onNotify,
  onApiError,
}: DashboardSettingsSectionProps) {
  const [saving, setSaving] = useState(false);
  const [saveStatus, setSaveStatus] = useState<'idle' | 'saving' | 'saved'>('idle');
  const savedTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (savedTimer.current) window.clearTimeout(savedTimer.current);
    };
  }, []);

  const dash: DashboardPreferences = {
    ...DEFAULT_DASHBOARD_PREFS,
    ...(prefs.dashboard ?? {}),
  };
  const isAdmin = user.role === 'admin';

  async function patchDashboard(patch: Partial<DashboardPreferences>, message?: string) {
    const optimistic: UserPreferences = {
      ...prefs,
      dashboard: { ...dash, ...patch },
    };
    onPrefsChange(optimistic);
    setSaving(true);
    setSaveStatus('saving');
    if (savedTimer.current) window.clearTimeout(savedTimer.current);
    try {
      const saved = await api.updatePreferences({ dashboard: patch });
      onPrefsChange(saved);
      setSaveStatus('saved');
      savedTimer.current = window.setTimeout(() => setSaveStatus('idle'), 2000);
      if (message) onNotify('ok', message);
    } catch (err) {
      onPrefsChange(prefs);
      setSaveStatus('idle');
      onApiError(err, 'Enregistrement des paramètres du tableau de bord impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function toggleStartOnDashboard(enabled: boolean) {
    const startTab: UserPreferences['startTab'] = enabled ? 'dashboard' : 'files';
    onPrefsChange({ ...prefs, startTab });
    setSaving(true);
    setSaveStatus('saving');
    if (savedTimer.current) window.clearTimeout(savedTimer.current);
    try {
      const saved = await api.updatePreferences({ startTab });
      onPrefsChange(saved);
      setSaveStatus('saved');
      savedTimer.current = window.setTimeout(() => setSaveStatus('idle'), 2000);
    } catch (err) {
      onPrefsChange(prefs);
      setSaveStatus('idle');
      onApiError(err, 'Mise à jour de l’onglet de démarrage impossible.');
    } finally {
      setSaving(false);
    }
  }

  function applyMinimalPreset() {
    void patchDashboard(
      {
        quickActions: true,
        kpiFiles: true,
        kpiFavorites: true,
        kpiShares: false,
        kpiTrash: false,
        storage: true,
        storageCategories: false,
        recentFiles: true,
        recentFilesLimit: 6,
        syncJobs: false,
        services: false,
        recentActivity: false,
        adminOverview: false,
      },
      'Mode essentiel appliqué au tableau de bord.',
    );
  }

  function applyAllPreset() {
    void patchDashboard(
      { ...DEFAULT_DASHBOARD_PREFS },
      'Tous les widgets du tableau de bord ont été activés.',
    );
  }

  const activeWidgetCount = [
    dash.quickActions,
    dash.kpiFiles,
    dash.kpiFavorites,
    dash.kpiShares,
    dash.kpiTrash,
    dash.storage,
    dash.recentFiles,
    dash.syncJobs,
    dash.services,
    dash.recentActivity,
    ...(isAdmin ? [dash.adminOverview] : []),
  ].filter(Boolean).length;
  const totalWidgetCount = isAdmin ? 11 : 10;

  return (
    <div className="space-y-5">
      <SectionHeader
        title="Tableau de bord"
        description={`Choisissez librement les blocs, compteurs et listes affichés (${activeWidgetCount}/${totalWidgetCount} actifs).`}
        saveStatus={saveStatus}
        actions={
          <>
            <button
              type="button"
              disabled={saving}
              onClick={applyMinimalPreset}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700/90 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
            >
              <Sparkles className="h-3.5 w-3.5 text-amber-400" />
              <span>Essentiel</span>
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={applyAllPreset}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700/90 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
            >
              <RotateCcw className="h-3.5 w-3.5 text-sky-400" />
              <span>Tout activer</span>
            </button>
          </>
        }
      />

      {/* Démarrage */}
      <SettingsCard
        icon={<LayoutDashboard className="h-4 w-4" />}
        title="Ouverture"
        description="Définissez si le tableau de bord s’affiche en premier lors de la connexion."
      >
        <SettingsRow
          icon={<LayoutDashboard className="h-4 w-4 text-sky-400" />}
          title="Ouvrir sur le tableau de bord au démarrage"
          description="Affiche directement le tableau de bord dès l'ouverture ou la connexion au cloud."
          disabled={saving}
          control={
            <SettingsSwitch
              ariaLabel="Ouvrir sur le tableau de bord au démarrage"
              checked={prefs.startTab === 'dashboard'}
              disabled={saving}
              onChange={(v) => void toggleStartOnDashboard(v)}
            />
          }
        />
      </SettingsCard>

      {/* Compteurs KPI */}
      <SettingsCard
        title="Compteurs (KPI)"
        description="Activez ou masquez chaque carte de résumé. La grille s’adapte automatiquement."
      >
        <div className="space-y-2.5">
          <SettingsRow
            icon={<FolderOpen className="h-4 w-4 text-sky-400" />}
            title="Carte Fichiers & dossiers"
            description="Nombre total de fichiers, dossiers et ajouts des 7 derniers jours."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.kpiFiles}
                disabled={saving}
                onChange={(v) => void patchDashboard({ kpiFiles: v })}
              />
            }
          />
          <SettingsRow
            icon={<Star className="h-4 w-4 text-amber-400" />}
            title="Carte Favoris"
            description="Compteur des fichiers et dossiers épinglés avec accès direct."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.kpiFavorites}
                disabled={saving}
                onChange={(v) => void patchDashboard({ kpiFavorites: v })}
              />
            }
          />
          <SettingsRow
            icon={<Share2 className="h-4 w-4 text-emerald-400" />}
            title="Carte Partages actifs"
            description="Liens publics actifs et cumul des téléchargements."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.kpiShares}
                disabled={saving}
                onChange={(v) => void patchDashboard({ kpiShares: v })}
              />
            }
          />
          <SettingsRow
            icon={<Trash2 className="h-4 w-4 text-rose-400" />}
            title="Carte Corbeille"
            description="Éléments en attente de purge, volume occupé et délai de rétention."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.kpiTrash}
                disabled={saving}
                onChange={(v) => void patchDashboard({ kpiTrash: v })}
              />
            }
          />
        </div>
      </SettingsCard>

      {/* Widgets & sections */}
      <SettingsCard
        title="Widgets & sections"
        description="Choisissez les panneaux détaillés visibles et le nombre d’éléments listés."
      >
        <div className="space-y-2.5">
          <SettingsRow
            icon={<HardDrive className="h-4 w-4 text-sky-400" />}
            title="Stockage & barre de quota"
            description="Espace utilisé, quota configuré et barre segmentée par type de fichier."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.storage}
                disabled={saving}
                onChange={(v) => void patchDashboard({ storage: v })}
              />
            }
          />

          {dash.storage && (
            <div className="pl-4 sm:pl-6">
              <SettingsRow
                icon={<HardDrive className="h-4 w-4 text-cyan-400" />}
                title="Détail par catégorie de fichiers"
                description="Affiche la grille détaillée (Images, Vidéos, Audio, Documents, Code, Archives…)."
                disabled={saving}
                control={
                  <SettingsSwitch
                    checked={dash.storageCategories}
                    disabled={saving}
                    onChange={(v) => void patchDashboard({ storageCategories: v })}
                  />
                }
              />
            </div>
          )}

          <SettingsRow
            icon={<Clock className="h-4 w-4 text-sky-400" />}
            title="Fichiers récents"
            description="Derniers fichiers ajoutés avec aperçu, édition et lien vers le dossier parent."
            disabled={saving}
            control={
              <>
                {dash.recentFiles && (
                  <select
                    aria-label="Nombre de fichiers récents"
                    value={dash.recentFilesLimit}
                    disabled={saving}
                    onChange={(e) =>
                      void patchDashboard({ recentFilesLimit: Number(e.target.value) })
                    }
                    className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white focus:border-sky-500 focus:outline-none"
                  >
                    {LIMIT_OPTIONS.map((n) => (
                      <option key={n} value={n}>
                        {n} fichiers
                      </option>
                    ))}
                  </select>
                )}
                <SettingsSwitch
                  checked={dash.recentFiles}
                  disabled={saving}
                  onChange={(v) => void patchDashboard({ recentFiles: v })}
                />
              </>
            }
          />

          <SettingsRow
            icon={<RefreshCw className="h-4 w-4 text-sky-400" />}
            title="Synchronisations"
            description="État des tâches de synchronisation S3 / SFTP / WebDAV, progression en direct et alertes d'erreur."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.syncJobs}
                disabled={saving}
                onChange={(v) => void patchDashboard({ syncJobs: v })}
              />
            }
          />

          <SettingsRow
            icon={<Settings className="h-4 w-4 text-sky-400" />}
            title="Sécurité & services"
            description="État de la 2FA, sessions, antivirus ClamAV, sauvegardes auto, WebDAV et montages S3 / SFTP / WebDAV."
            disabled={saving}
            control={
              <SettingsSwitch
                checked={dash.services}
                disabled={saving}
                onChange={(v) => void patchDashboard({ services: v })}
              />
            }
          />

          <SettingsRow
            icon={<Activity className="h-4 w-4 text-sky-400" />}
            title="Activité récente"
            description="Derniers événements du journal d'audit (connexions, partages, modifications)."
            disabled={saving}
            control={
              <>
                {dash.recentActivity && (
                  <select
                    aria-label="Nombre d'événements d'activité"
                    value={dash.recentActivityLimit}
                    disabled={saving}
                    onChange={(e) =>
                      void patchDashboard({ recentActivityLimit: Number(e.target.value) })
                    }
                    className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-white focus:border-sky-500 focus:outline-none"
                  >
                    {LIMIT_OPTIONS.map((n) => (
                      <option key={n} value={n}>
                        {n} événements
                      </option>
                    ))}
                  </select>
                )}
                <SettingsSwitch
                  checked={dash.recentActivity}
                  disabled={saving}
                  onChange={(v) => void patchDashboard({ recentActivity: v })}
                />
              </>
            }
          />

          {isAdmin && (
            <SettingsRow
              icon={<Users className="h-4 w-4 text-violet-400" />}
              title="Vue administrateur — Instance globale"
              description="Compteurs globaux du serveur (utilisateurs, fichiers, dossiers, stockage total, disponibilité)."
              disabled={saving}
              control={
                <SettingsSwitch
                  checked={dash.adminOverview}
                  disabled={saving}
                  onChange={(v) => void patchDashboard({ adminOverview: v })}
                />
              }
            />
          )}
        </div>
      </SettingsCard>
    </div>
  );
}
