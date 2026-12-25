import { EncryptedConfigBackupCard } from '../BackupAndLimitsSettings';
import { SectionHeader } from './SettingsPrimitives';

interface BackupSettingsProps {
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function BackupSettings({
  onMountsChanged,
  onNotify,
  onApiError,
}: BackupSettingsProps) {
  return (
    <div className="space-y-5">
      <SectionHeader
        title="Sauvegarde & Export"
        description="Exportez ou restaurez en un fichier chiffré tous vos paramètres, comptes, montages et la base SQLite."
      />
      <EncryptedConfigBackupCard
        onMountsChanged={onMountsChanged}
        onNotify={onNotify}
        onApiError={onApiError}
      />
    </div>
  );
}
