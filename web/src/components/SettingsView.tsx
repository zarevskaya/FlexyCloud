import { ComponentType, useCallback, useEffect, useState } from 'react';
import {
  Activity,
  Archive,
  HardDrive,
  LayoutDashboard,
  Palette,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Users,
} from 'lucide-react';
import { AdminUserSummary, api, Branding, User, UserPreferences } from '../api/client';
import { DashboardSettingsSection } from './DashboardSettingsSection';
import { AccountsSettings } from './settings/AccountsSettings';
import { ActivitySettings } from './settings/ActivitySettings';
import { AppearanceSettings } from './settings/AppearanceSettings';
import { BackupSettings } from './settings/BackupSettings';
import { BrandingSettings } from './settings/BrandingSettings';
import { GeneralSettings } from './settings/GeneralSettings';
import { SecuritySettings } from './settings/SecuritySettings';
import { ServerSecuritySettings } from './settings/ServerSecuritySettings';
import { StorageFilter, StorageSettings } from './settings/StorageSettings';

interface SettingsViewProps {
  user: User;
  prefs: UserPreferences;
  branding: Branding;
  appVersion: string;
  onPrefsChange: (next: UserPreferences) => void;
  onWallpaperChanged: () => void;
  onBrandingChange: (next: Branding) => void;
  onUserUpdated: (patch: Partial<User>) => void;
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

type SettingsTab =
  | 'general'
  | 'appearance'
  | 'dashboard'
  | 'security'
  | 'activity'
  | 'branding'
  | 'accounts'
  | 'storage'
  | 'server-security'
  | 'backup';

interface NavItem {
  id: SettingsTab;
  label: string;
  icon: ComponentType<{ className?: string }>;
  adminOnly?: boolean;
}

const PERSONAL_NAV: readonly NavItem[] = [
  { id: 'general', label: 'Général', icon: SlidersHorizontal },
  { id: 'appearance', label: 'Apparence', icon: Palette },
  { id: 'dashboard', label: 'Tableau de bord', icon: LayoutDashboard },
  { id: 'security', label: 'Sécurité & Accès', icon: ShieldCheck },
  { id: 'activity', label: 'Activité', icon: Activity },
];

const ADMIN_NAV: readonly NavItem[] = [
  { id: 'branding', label: 'Identité & Connexion', icon: Sparkles, adminOnly: true },
  { id: 'accounts', label: 'Comptes & Limites', icon: Users, adminOnly: true },
  { id: 'storage', label: 'Stockages externes', icon: HardDrive, adminOnly: true },
  { id: 'server-security', label: 'SSO, Antivirus & Alertes', icon: ShieldAlert, adminOnly: true },
  { id: 'backup', label: 'Sauvegarde & Export', icon: Archive, adminOnly: true },
];

function loadInitialSettingsTab(isAdmin: boolean): SettingsTab {
  try {
    const saved = window.sessionStorage.getItem('cloud.settingsTab');
    if (
      saved === 'general' ||
      saved === 'appearance' ||
      saved === 'dashboard' ||
      saved === 'security' ||
      saved === 'activity'
    ) {
      return saved;
    }
    if (isAdmin) {
      if (saved === 'services') return 'storage';
      if (
        saved === 'branding' ||
        saved === 'accounts' ||
        saved === 'storage' ||
        saved === 'server-security' ||
        saved === 'backup'
      ) {
        return saved;
      }
    }
  } catch {
    // ignore storage errors
  }
  return 'general';
}

export function SettingsView({
  user,
  prefs,
  branding,
  appVersion,
  onPrefsChange,
  onWallpaperChanged,
  onBrandingChange,
  onUserUpdated,
  onMountsChanged,
  onNotify,
  onApiError,
}: SettingsViewProps) {
  const isAdmin = user.role === 'admin';
  const [section, setSectionState] = useState<SettingsTab>(() => loadInitialSettingsTab(isAdmin));
  const [storageFilter, setStorageFilter] = useState<StorageFilter>('all');

  // Liste des utilisateurs admin (partagée entre Comptes et Stockages externes)
  const [adminUsers, setAdminUsers] = useState<AdminUserSummary[]>([]);
  const [loadingUsers, setLoadingUsers] = useState(isAdmin);

  const loadAdminUsers = useCallback(async () => {
    if (!isAdmin) return;
    setLoadingUsers(true);
    try {
      const res = await api.adminListUsers();
      setAdminUsers(res.users ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des comptes impossible.');
    } finally {
      setLoadingUsers(false);
    }
  }, [isAdmin, onApiError]);

  useEffect(() => {
    void loadAdminUsers();
  }, [loadAdminUsers]);

  function setSection(next: SettingsTab) {
    setSectionState(next);
    try {
      window.sessionStorage.setItem('cloud.settingsTab', next);
    } catch {
      // ignore storage errors
    }
  }

  const allNavItems: readonly NavItem[] = isAdmin
    ? [...PERSONAL_NAV, ...ADMIN_NAV]
    : PERSONAL_NAV;

  return (
    <div className="mx-auto w-full max-w-6xl">
      {/* Navigation mobile / tablette : barre horizontale scrollable */}
      <div className="mb-5 lg:hidden">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h1 className="text-base font-semibold text-white">Paramètres</h1>
          <span className="rounded-md border border-slate-800 bg-slate-900/80 px-2 py-0.5 font-mono text-[10px] font-medium text-slate-400">
            v{appVersion}
          </span>
        </div>

        <nav
          aria-label="Catégories des paramètres"
          className="cloud-no-scrollbar flex gap-1.5 overflow-x-auto pb-1"
        >
          {allNavItems.map((item) => {
            const Icon = item.icon;
            const active = section === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setSection(item.id)}
                className={`flex shrink-0 items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition ${
                  active
                    ? 'border-sky-500/60 bg-sky-500/15 text-sky-300'
                    : 'border-slate-800/80 bg-slate-900/60 text-slate-400 hover:border-slate-700 hover:text-slate-200'
                }`}
              >
                <Icon className={`h-3.5 w-3.5 ${active ? 'text-sky-400' : 'text-slate-500'}`} />
                <span>{item.label}</span>
              </button>
            );
          })}
        </nav>
      </div>

      {/* Layout 2 colonnes sur desktop */}
      <div className="flex flex-col gap-6 lg:flex-row lg:items-start lg:gap-8">
        {/* Sidebar fixe à gauche (desktop) */}
        <aside className="hidden w-60 shrink-0 lg:sticky lg:top-4 lg:block">
          <div className="cloud-panel rounded-2xl border border-slate-800/80 bg-slate-900/70 p-3">
            <div className="mb-3 flex items-center justify-between px-2.5 pt-1">
              <h1 className="text-sm font-semibold tracking-tight text-white">Paramètres</h1>
              <span className="rounded-md border border-slate-800 bg-slate-950/70 px-1.5 py-0.5 font-mono text-[10px] text-slate-400">
                v{appVersion}
              </span>
            </div>

            <nav aria-label="Navigation des paramètres" className="space-y-4">
              <div>
                <div className="mb-1.5 px-2.5 text-[10px] font-semibold tracking-wider text-slate-500 uppercase">
                  Mon espace
                </div>
                <div className="space-y-0.5">
                  {PERSONAL_NAV.map((item) => {
                    const Icon = item.icon;
                    const active = section === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => setSection(item.id)}
                        aria-current={active ? 'page' : undefined}
                        className={`relative flex w-full items-center gap-2.5 rounded-xl px-2.5 py-2 text-left text-xs font-medium transition ${
                          active
                            ? 'bg-sky-500/12 text-white'
                            : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
                        }`}
                      >
                        {active && (
                          <span
                            aria-hidden="true"
                            className="absolute top-1.5 bottom-1.5 left-0 w-0.5 rounded-full bg-sky-400"
                          />
                        )}
                        <Icon
                          className={`h-4 w-4 shrink-0 ${
                            active ? 'text-sky-400' : 'text-slate-500'
                          }`}
                        />
                        <span className="truncate">{item.label}</span>
                      </button>
                    );
                  })}
                </div>
              </div>

              {isAdmin && (
                <div className="border-t border-slate-800/70 pt-3.5">
                  <div className="mb-1.5 px-2.5 text-[10px] font-semibold tracking-wider text-slate-500 uppercase">
                    Administration
                  </div>
                  <div className="space-y-0.5">
                    {ADMIN_NAV.map((item) => {
                      const Icon = item.icon;
                      const active = section === item.id;
                      return (
                        <button
                          key={item.id}
                          type="button"
                          onClick={() => setSection(item.id)}
                          aria-current={active ? 'page' : undefined}
                          className={`relative flex w-full items-center gap-2.5 rounded-xl px-2.5 py-2 text-left text-xs font-medium transition ${
                            active
                              ? 'bg-sky-500/12 text-white'
                              : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
                          }`}
                        >
                          {active && (
                            <span
                              aria-hidden="true"
                              className="absolute top-1.5 bottom-1.5 left-0 w-0.5 rounded-full bg-sky-400"
                            />
                          )}
                          <Icon
                            className={`h-4 w-4 shrink-0 ${
                              active ? 'text-sky-400' : 'text-slate-500'
                            }`}
                          />
                          <span className="truncate">{item.label}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}
            </nav>
          </div>
        </aside>

        {/* Zone de contenu principale (largeur confortable en 4K) */}
        <div className="min-w-0 flex-1 max-w-4xl">
          {section === 'general' && (
            <GeneralSettings
              prefs={prefs}
              onPrefsChange={onPrefsChange}
              onApiError={onApiError}
            />
          )}

          {section === 'appearance' && (
            <AppearanceSettings
              prefs={prefs}
              onPrefsChange={onPrefsChange}
              onWallpaperChanged={onWallpaperChanged}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {section === 'dashboard' && (
            <DashboardSettingsSection
              user={user}
              prefs={prefs}
              onPrefsChange={onPrefsChange}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {section === 'security' && (
            <SecuritySettings
              user={user}
              onUserUpdated={onUserUpdated}
              onOpenStorage={
                isAdmin
                  ? () => {
                      setStorageFilter('webdav');
                      setSection('storage');
                    }
                  : undefined
              }
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {section === 'activity' && <ActivitySettings user={user} onApiError={onApiError} />}

          {section === 'branding' && isAdmin && (
            <BrandingSettings
              branding={branding}
              onBrandingChange={onBrandingChange}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {section === 'accounts' && isAdmin && (
            <AccountsSettings
              currentUser={user}
              adminUsers={adminUsers}
              loadingUsers={loadingUsers}
              onRefreshUsers={loadAdminUsers}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {section === 'storage' && isAdmin && (
            <StorageSettings
              filter={storageFilter}
              onFilterChange={setStorageFilter}
              users={adminUsers}
              onOpenSecurity={() => setSection('security')}
              onMountsChanged={onMountsChanged}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}

          {section === 'server-security' && isAdmin && (
            <ServerSecuritySettings onNotify={onNotify} onApiError={onApiError} />
          )}

          {section === 'backup' && isAdmin && (
            <BackupSettings
              onMountsChanged={onMountsChanged}
              onNotify={onNotify}
              onApiError={onApiError}
            />
          )}
        </div>
      </div>
    </div>
  );
}
