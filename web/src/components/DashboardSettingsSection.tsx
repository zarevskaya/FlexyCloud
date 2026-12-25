import { ReactNode, useState } from 'react';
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

interface DashboardSettingsSectionProps {
  user: User;
  prefs: UserPreferences;
  onPrefsChange: (next: UserPreferences) => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

interface ToggleRowProps {
  icon: ReactNode;
  title: string;
  description: string;
  checked: boolean;
  disabled?: boolean;
  onToggle: (next: boolean) => void;
  extra?: ReactNode;
}

function ToggleRow({
  icon,
  title,
  description,
  checked,
  disabled,
  onToggle,
  extra,
}: ToggleRowProps) {
  return (
    <div
      className={`flex flex-col gap-3 rounded-xl border border-slate-800/80 bg-slate-950/35 px-3.5 py-3 transition sm:flex-row sm:items-center sm:justify-between ${
        disabled ? 'opacity-50' : ''
      }`}
    >
      <div className="flex min-w-0 items-start gap-3">
        <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-800/80">
          {icon}
        </div>
        <div className="min-w-0">
          <div className="text-xs font-medium text-slate-100">{title}</div>
          <div className="text-[11px] text-slate-400">{description}</div>
        </div>
      </div>

      <div className="flex shrink-0 items-center justify-end gap-3">
        {extra}
        <button
          type="button"
          role="switch"
          aria-checked={checked}
          disabled={disabled}
          onClick={() => onToggle(!checked)}
          className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border transition focus:outline-none disabled:cursor-not-allowed ${
            checked
              ? 'border-sky-400/50 bg-sky-500'
              : 'border-slate-700 bg-slate-800'
          }`}
        >
          <span
            className={`inline-block h-4 w-4 transform rounded-full bg-white shadow-xs transition ${
              checked ? 'translate-x-5.5' : 'translate-x-1'
            }`}
          />
        </button>
      </div>
    </div>
  );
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
  const dash: DashboardPreferences = {
    ...DEFAULT_DASHBOARD_PREFS,
    ...(prefs.dashboard ?? {}),
  };
  const isAdmin = user.role === 'admin';

  async function patchDashboard(
    patch: Partial<DashboardPreferences>,
    message?: string,
  ) {
    const optimistic: UserPreferences = {
      ...prefs,
      dashboard: { ...dash, ...patch },
    };
    onPrefsChange(optimistic);
    setSaving(true);
    try {
      const saved = await api.updatePreferences({ dashboard: patch });
      onPrefsChange(saved);
      if (message) onNotify('ok', message);
    } catch (err) {
      onPrefsChange(prefs);
      onApiError(err, 'Enregistrement des paramètres du tableau de bord impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function toggleStartOnDashboard(enabled: boolean) {
    const startTab: UserPreferences['startTab'] = enabled ? 'dashboard' : 'files';
    onPrefsChange({ ...prefs, startTab });
    setSaving(true);
    try {
      const saved = await api.updatePreferences({ startTab });
      onPrefsChange(saved);
    } catch (err) {
      onPrefsChange(prefs);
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
      {/* Carte En-tête : Démarrage & Préréglages */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-slate-800/80 pb-3.5">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
              <LayoutDashboard className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-white">
                Personnalisation du tableau de bord
              </h2>
              <p className="text-[11px] text-slate-400">
                Choisissez librement les blocs, compteurs et listes affichés ({activeWidgetCount}/
                {totalWidgetCount} actifs).
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              disabled={saving}
              onClick={applyMinimalPreset}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
            >
              <Sparkles className="h-3.5 w-3.5 text-amber-400" />
              <span>Essentiel</span>
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={applyAllPreset}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950/60 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
            >
              <RotateCcw className="h-3.5 w-3.5 text-sky-400" />
              <span>Tout activer</span>
            </button>
          </div>
        </div>

        <ToggleRow
          icon={<LayoutDashboard className="h-4 w-4 text-sky-400" />}
          title="Ouvrir sur le tableau de bord au démarrage"
          description="Affiche directement le tableau de bord dès l'ouverture ou la connexion au cloud."
          checked={prefs.startTab === 'dashboard'}
          disabled={saving}
          onToggle={(v) => void toggleStartOnDashboard(v)}
        />
      </section>

      {/* Carte 1 : En-tête & Compteurs KPI */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 border-b border-slate-800/80 pb-3">
          <h3 className="text-sm font-semibold text-white">Compteurs (KPI)</h3>
          <p className="text-[11px] text-slate-400">
            Activez ou masquez chaque carte de résumé. La grille s&apos;adapte automatiquement.
          </p>
        </div>

        <div className="space-y-2.5">
          <ToggleRow
            icon={<FolderOpen className="h-4 w-4 text-sky-400" />}
            title="Carte Fichiers & dossiers"
            description="Nombre total de fichiers, dossiers et ajouts des 7 derniers jours."
            checked={dash.kpiFiles}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ kpiFiles: v })}
          />
          <ToggleRow
            icon={<Star className="h-4 w-4 text-amber-400" />}
            title="Carte Favoris"
            description="Compteur des fichiers et dossiers épinglés avec accès direct."
            checked={dash.kpiFavorites}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ kpiFavorites: v })}
          />
          <ToggleRow
            icon={<Share2 className="h-4 w-4 text-emerald-400" />}
            title="Carte Partages actifs"
            description="Liens publics actifs et cumul des téléchargements."
            checked={dash.kpiShares}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ kpiShares: v })}
          />
          <ToggleRow
            icon={<Trash2 className="h-4 w-4 text-rose-400" />}
            title="Carte Corbeille"
            description="Éléments en attente de purge, volume occupé et délai de rétention."
            checked={dash.kpiTrash}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ kpiTrash: v })}
          />
        </div>
      </section>

      {/* Carte 2 : Widgets & Blocs principaux */}
      <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/75 p-5 shadow-lg">
        <div className="mb-4 border-b border-slate-800/80 pb-3">
          <h3 className="text-sm font-semibold text-white">Widgets &amp; sections</h3>
          <p className="text-[11px] text-slate-400">
            Choisissez les panneaux détaillés visibles et le nombre d&apos;éléments listés.
          </p>
        </div>

        <div className="space-y-2.5">
          <ToggleRow
            icon={<HardDrive className="h-4 w-4 text-sky-400" />}
            title="Stockage & barre de quota"
            description="Espace utilisé, quota configuré et barre segmentée par type de fichier."
            checked={dash.storage}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ storage: v })}
          />

          {dash.storage && (
            <div className="pl-4 sm:pl-6">
              <ToggleRow
                icon={<HardDrive className="h-4 w-4 text-cyan-400" />}
                title="Détail par catégorie de fichiers"
                description="Affiche la grille détaillée (Images, Vidéos, Audio, Documents, Code, Archives…)."
                checked={dash.storageCategories}
                disabled={saving}
                onToggle={(v) => void patchDashboard({ storageCategories: v })}
              />
            </div>
          )}

          <ToggleRow
            icon={<Clock className="h-4 w-4 text-sky-400" />}
            title="Fichiers récents"
            description="Derniers fichiers ajoutés avec aperçu, édition et lien vers le dossier parent."
            checked={dash.recentFiles}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ recentFiles: v })}
            extra={
              dash.recentFiles ? (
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
              ) : null
            }
          />

          <ToggleRow
            icon={<RefreshCw className="h-4 w-4 text-sky-400" />}
            title="Synchronisations"
            description="État des tâches de synchronisation S3 / SFTP / WebDAV, progression en direct et alertes d'erreur."
            checked={dash.syncJobs}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ syncJobs: v })}
          />

          <ToggleRow
            icon={<Settings className="h-4 w-4 text-sky-400" />}
            title="Sécurité & services"
            description="État de la 2FA, sessions, antivirus ClamAV, sauvegardes auto, WebDAV et montages S3 / SFTP / WebDAV."
            checked={dash.services}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ services: v })}
          />

          <ToggleRow
            icon={<Activity className="h-4 w-4 text-sky-400" />}
            title="Activité récente"
            description="Derniers événements du journal d'audit (connexions, partages, modifications)."
            checked={dash.recentActivity}
            disabled={saving}
            onToggle={(v) => void patchDashboard({ recentActivity: v })}
            extra={
              dash.recentActivity ? (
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
              ) : null
            }
          />

          {isAdmin && (
            <ToggleRow
              icon={<Users className="h-4 w-4 text-violet-400" />}
              title="Vue administrateur — Instance globale"
              description="Compteurs globaux du serveur (utilisateurs, fichiers, dossiers, stockage total, disponibilité)."
              checked={dash.adminOverview}
              disabled={saving}
              onToggle={(v) => void patchDashboard({ adminOverview: v })}
            />
          )}
        </div>
      </section>
    </div>
  );
}
