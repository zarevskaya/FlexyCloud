import { AntivirusSettingsCard, NotificationsSettingsCard } from '../AntivirusAndNotifySettings';
import { SectionHeader } from './SettingsPrimitives';

interface ServerSecuritySettingsProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function ServerSecuritySettings({ onNotify, onApiError }: ServerSecuritySettingsProps) {
  return (
    <div className="space-y-5">
      <SectionHeader
        title="Antivirus & Alertes"
        description="Protégez vos fichiers avec ClamAV et recevez des notifications externes sur les événements critiques."
      />
      <AntivirusSettingsCard onNotify={onNotify} onApiError={onApiError} />
      <NotificationsSettingsCard onNotify={onNotify} onApiError={onApiError} />
    </div>
  );
}
