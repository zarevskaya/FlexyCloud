import { AdminUserSummary } from '../../api/client';
import { S3MountsSettings } from '../S3MountsSettings';
import { SFTPMountsSettings } from '../SFTPMountsSettings';
import { WebDAVMountsSettings } from '../WebDAVMountsSettings';
import { WebDAVServiceCard } from '../WebDAVSection';
import { SectionHeader } from './SettingsPrimitives';

export type StorageFilter = 'all' | 'webdav' | 's3' | 'sftp' | 'webdav-mounts';

interface StorageSettingsProps {
  filter: StorageFilter;
  onFilterChange: (next: StorageFilter) => void;
  users: AdminUserSummary[];
  onOpenSecurity: () => void;
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const FILTERS: ReadonlyArray<{ id: StorageFilter; label: string }> = [
  { id: 'all', label: 'Tous' },
  { id: 'webdav', label: 'Serveur WebDAV' },
  { id: 's3', label: 'S3' },
  { id: 'sftp', label: 'SFTP' },
  { id: 'webdav-mounts', label: 'WebDAV externe' },
];

export function StorageSettings({
  filter,
  onFilterChange,
  users,
  onOpenSecurity,
  onMountsChanged,
  onNotify,
  onApiError,
}: StorageSettingsProps) {
  return (
    <div className="space-y-5">
      <SectionHeader
        title="Stockages externes & WebDAV"
        description="Modules opt-in désactivés par défaut — activez uniquement les connecteurs dont vous avez besoin."
        actions={
          <div className="flex flex-wrap items-center gap-1 rounded-xl border border-slate-800 bg-slate-950/80 p-1">
            {FILTERS.map((f) => (
              <button
                key={f.id}
                type="button"
                onClick={() => onFilterChange(f.id)}
                className={`rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                  filter === f.id
                    ? 'bg-sky-500 text-slate-950'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                {f.label}
              </button>
            ))}
          </div>
        }
      />

      {(filter === 'all' || filter === 'webdav') && (
        <WebDAVServiceCard
          onOpenSecurity={onOpenSecurity}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}

      {(filter === 'all' || filter === 's3') && (
        <S3MountsSettings
          users={users}
          onMountsChanged={onMountsChanged}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}

      {(filter === 'all' || filter === 'sftp') && (
        <SFTPMountsSettings
          users={users}
          onMountsChanged={onMountsChanged}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}

      {(filter === 'all' || filter === 'webdav-mounts') && (
        <WebDAVMountsSettings
          users={users}
          onMountsChanged={onMountsChanged}
          onNotify={onNotify}
          onApiError={onApiError}
        />
      )}
    </div>
  );
}
