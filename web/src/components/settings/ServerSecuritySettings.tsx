import { AntivirusSettingsCard, NotificationsSettingsCard } from '../AntivirusAndNotifySettings';
import { OIDCSettingsCard } from '../OIDCSettingsCard';
import { SectionHeader } from './SettingsPrimitives';

interface ServerSecuritySettingsProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function ServerSecuritySettings({ onNotify, onApiError }: ServerSecuritySettingsProps) {
  return (
    <div className="space-y-5">
      <SectionHeader
        title="SSO, Antivirus & Alertes"
        description="Configurez le SSO / OIDC (Pocket ID, Authentik, Authelia), protégez vos fichiers avec ClamAV et recevez des notifications externes."
      />
      <OIDCSettingsCard onNotify={onNotify} onApiError={onApiError} />
      <AntivirusSettingsCard onNotify={onNotify} onApiError={onApiError} />
      <NotificationsSettingsCard onNotify={onNotify} onApiError={onApiError} />
    </div>
  );
}
