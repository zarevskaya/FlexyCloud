import { FormEvent, useCallback, useEffect, useState } from 'react';
import {
  Bell,
  CheckCircle2,
  Play,
  RefreshCw,
  Send,
  ShieldAlert,
  ShieldCheck,
  Wifi,
} from 'lucide-react';
import {
  AntivirusConfig,
  AntivirusStatusResponse,
  api,
  NotifyConfigView,
} from '../api/client';
import { formatDate, isValidHttpUrl } from '../utils/format';
import {
  DirtySaveBar,
  SettingsCard,
  SettingsRow,
  SettingsSwitch,
} from './settings/SettingsPrimitives';

interface AntivirusAndNotifyProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function AntivirusSettingsCard({ onNotify, onApiError }: AntivirusAndNotifyProps) {
  const [data, setData] = useState<AntivirusStatusResponse | null>(null);
  const [cfg, setCfg] = useState<AntivirusConfig>({
    enabled: false,
    mode: 'local',
    host: 'clamav:3310',
    scanOnUpload: true,
    schedule: 'off',
    scheduleHour: 3,
    notifyOnThreat: true,
    notifyOnScanSummary: false,
  });
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [updatingDb, setUpdatingDb] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await api.adminGetAntivirus();
      setData(res);
      setCfg(res.config);
    } catch (err) {
      onApiError(err, 'Chargement de la configuration ClamAV impossible.');
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  const savedCfg = data?.config;
  const isDirty =
    savedCfg !== undefined &&
    (cfg.mode !== savedCfg.mode ||
      cfg.host !== savedCfg.host ||
      cfg.scanOnUpload !== savedCfg.scanOnUpload ||
      cfg.schedule !== savedCfg.schedule ||
      cfg.scheduleHour !== savedCfg.scheduleHour ||
      cfg.notifyOnThreat !== savedCfg.notifyOnThreat ||
      cfg.notifyOnScanSummary !== savedCfg.notifyOnScanSummary);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      const res = await api.adminUpdateAntivirus(cfg);
      setData(res);
      setCfg(res.config);
      onNotify('ok', 'Configuration ClamAV enregistrée.');
    } catch (err) {
      onApiError(err, 'Enregistrement ClamAV impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function handleTest() {
    setTesting(true);
    try {
      const res = await api.adminTestAntivirus(cfg.host);
      onNotify('ok', `ClamAV joignable${res.version ? ` — ${res.version}` : ''}.`);
    } catch (err) {
      onApiError(err, 'Impossible de joindre ClamAV.');
    } finally {
      setTesting(false);
    }
  }

  async function handleTriggerScan() {
    setScanning(true);
    try {
      await api.adminTriggerAntivirusScan();
      onNotify('ok', 'Scan antivirus lancé en arrière-plan.');
      window.setTimeout(() => void load(), 2500);
    } catch (err) {
      onApiError(err, 'Lancement du scan impossible.');
    } finally {
      setScanning(false);
    }
  }

  async function handleToggleEnabled(nextEnabled: boolean) {
    setCfg((c) => ({ ...c, enabled: nextEnabled }));
    setSaving(true);
    try {
      const res = await api.adminUpdateAntivirus({ enabled: nextEnabled, mode: cfg.mode });
      setData(res);
      setCfg(res.config);
      onNotify(
        'ok',
        nextEnabled
          ? cfg.mode === 'local' && !res.signaturesReady
            ? 'ClamAV activé ! Téléchargement initial des signatures virales en cours…'
            : 'ClamAV activé.'
          : 'ClamAV désactivé (0 RAM utilisée).',
      );
      if (nextEnabled && cfg.mode === 'local' && !res.signaturesReady) {
        window.setTimeout(() => void load(), 5000);
      }
    } catch (err) {
      onApiError(err, 'Modification de ClamAV impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function handleUpdateDB() {
    setUpdatingDb(true);
    try {
      await api.adminUpdateAntivirusDB();
      onNotify('ok', 'Mise à jour des signatures virales lancée en arrière-plan.');
      window.setTimeout(() => void load(), 4000);
    } catch (err) {
      onApiError(err, 'Mise à jour des signatures impossible.');
    } finally {
      setUpdatingDb(false);
    }
  }

  const report = data?.report;

  return (
    <form onSubmit={handleSave}>
      <SettingsCard
        icon={<ShieldCheck className="h-4 w-4" />}
        iconBgClass={
          cfg.enabled ? 'bg-emerald-500/15 text-emerald-400' : 'bg-slate-800 text-slate-400'
        }
        title="Antivirus ClamAV"
        description="Activation en 1 clic — 0 Mo de RAM au repos. Les signatures sont téléchargées automatiquement à l’activation."
        badge={
          <span
            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
              cfg.enabled ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
            }`}
          >
            {cfg.enabled ? 'Actif' : 'Désactivé'}
          </span>
        }
        headerRight={
          <div className="flex items-center gap-2.5">
            <span className="text-xs text-slate-400">{cfg.enabled ? 'Activé' : 'Inactif'}</span>
            <SettingsSwitch
              ariaLabel="Activer ClamAV"
              checked={cfg.enabled}
              disabled={saving}
              onChange={(v) => void handleToggleEnabled(v)}
            />
          </div>
        }
      >
        <div className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">
                Mode de fonctionnement
              </label>
              <select
                value={cfg.mode}
                onChange={(e) =>
                  setCfg((c) => ({ ...c, mode: e.target.value as AntivirusConfig['mode'] }))
                }
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="local">Intégré (1-clic, à la demande — 0 RAM au repos)</option>
                <option value="clamd">Serveur clamd externe (TCP)</option>
              </select>
            </div>

            {cfg.mode === 'local' ? (
              <div className="flex flex-col justify-between rounded-xl border border-slate-800 bg-slate-950/60 px-3.5 py-2 text-xs">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-slate-400">Base de signatures :</span>
                  <span
                    className={`font-medium ${
                      data?.updatingDb
                        ? 'text-sky-400'
                        : data?.signaturesReady
                          ? 'text-emerald-400'
                          : 'text-amber-300'
                    }`}
                  >
                    {data?.updatingDb
                      ? 'Téléchargement en cours…'
                      : data?.signaturesReady
                        ? `Prête${data.signaturesUpdated ? ` (${formatDate(data.signaturesUpdated)})` : ''}`
                        : 'Sera téléchargée à l’activation'}
                  </span>
                </div>
                <div className="mt-1 flex items-center justify-between gap-2 text-[10px] text-slate-500">
                  <span className="truncate">
                    {data?.localAvailable
                      ? data.localVersion || 'ClamAV prêt'
                      : 'Moteur ClamAV absent hors Docker'}
                  </span>
                  <button
                    type="button"
                    disabled={updatingDb || data?.updatingDb || !data?.localAvailable}
                    onClick={() => void handleUpdateDB()}
                    className="shrink-0 font-medium text-sky-400 hover:underline disabled:opacity-50"
                  >
                    Mettre à jour
                  </button>
                </div>
              </div>
            ) : (
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-300">
                  Adresse du démon clamd (TCP)
                </label>
                <div className="flex gap-2">
                  <input
                    type="text"
                    value={cfg.host}
                    onChange={(e) => setCfg((c) => ({ ...c, host: e.target.value }))}
                    placeholder="clamav:3310"
                    className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  />
                  <button
                    type="button"
                    disabled={testing}
                    onClick={() => void handleTest()}
                    className="flex shrink-0 items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
                  >
                    <Wifi className="h-3.5 w-3.5 text-sky-400" />
                    <span>{testing ? 'Test…' : 'Tester'}</span>
                  </button>
                </div>
              </div>
            )}
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">
                Scans programmés
              </label>
              <select
                value={cfg.schedule}
                onChange={(e) =>
                  setCfg((c) => ({
                    ...c,
                    schedule: e.target.value as AntivirusConfig['schedule'],
                  }))
                }
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="off">Désactivé</option>
                <option value="daily">Quotidien</option>
                <option value="weekly">Hebdomadaire</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">Heure du scan</label>
              <select
                disabled={cfg.schedule === 'off'}
                value={cfg.scheduleHour}
                onChange={(e) => setCfg((c) => ({ ...c, scheduleHour: Number(e.target.value) }))}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none disabled:opacity-50"
              >
                {Array.from({ length: 24 }).map((_, h) => (
                  <option key={h} value={h}>
                    {String(h).padStart(2, '0')}:00
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="space-y-2">
            <SettingsRow
              title="Analyser automatiquement à l’envoi"
              description="Bloque les fichiers infectés dès le téléversement."
              control={
                <SettingsSwitch
                  size="sm"
                  checked={cfg.scanOnUpload}
                  onChange={(v) => setCfg((c) => ({ ...c, scanOnUpload: v }))}
                />
              }
            />
            <SettingsRow
              title="Mode strict si ClamAV est indisponible (fail-closed)"
              description="Bloque les téléversements si l’analyse échoue ou expire (par défaut : autorisé avec avertissement)."
              control={
                <SettingsSwitch
                  size="sm"
                  checked={!!cfg.failClosed}
                  disabled={!cfg.scanOnUpload}
                  onChange={(v) => setCfg((c) => ({ ...c, failClosed: v }))}
                />
              }
            />
            <SettingsRow
              title="Alerter si une menace est détectée"
              description="Envoie une notification dès qu’une signature virale est trouvée."
              control={
                <SettingsSwitch
                  size="sm"
                  checked={cfg.notifyOnThreat}
                  onChange={(v) => setCfg((c) => ({ ...c, notifyOnThreat: v }))}
                />
              }
            />
            <SettingsRow
              title="Envoyer un rapport après un scan sain"
              description="Confirme par notification la fin des scans sans menace."
              control={
                <SettingsSwitch
                  size="sm"
                  checked={cfg.notifyOnScanSummary}
                  onChange={(v) => setCfg((c) => ({ ...c, notifyOnScanSummary: v }))}
                />
              }
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={!cfg.enabled || scanning || data?.running}
                onClick={() => void handleTriggerScan()}
                className="flex items-center gap-1.5 rounded-xl border border-emerald-500/35 bg-emerald-500/12 px-3 py-2 text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/20 disabled:opacity-50"
              >
                <Play className="h-3.5 w-3.5" />
                <span>{data?.running ? 'Scan en cours…' : 'Lancer un scan maintenant'}</span>
              </button>
              <button
                type="button"
                onClick={() => void load()}
                title="Actualiser le rapport"
                className="rounded-xl border border-slate-700 p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
              >
                <RefreshCw className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          {/* Dernier rapport de scan */}
          {report && (report.lastScanAt > 0 || report.error) && (
            <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2 font-medium text-slate-200">
                  {report.infected > 0 || report.error ? (
                    <ShieldAlert className="h-4 w-4 text-rose-400" />
                  ) : (
                    <CheckCircle2 className="h-4 w-4 text-emerald-400" />
                  )}
                  <span>
                    Dernier scan : {report.lastScanAt ? formatDate(report.lastScanAt) : '—'}
                  </span>
                </div>
                <span className="text-[11px] text-slate-400">
                  {report.scanned} analysé(s) ·{' '}
                  <strong className={report.infected > 0 ? 'text-rose-400' : 'text-emerald-400'}>
                    {report.infected} menace(s)
                  </strong>
                </span>
              </div>
              {report.error && <p className="mt-2 text-rose-300">{report.error}</p>}
              {report.findings && report.findings.length > 0 && (
                <ul className="mt-2 space-y-1 border-t border-slate-800/80 pt-2">
                  {report.findings.map((f, idx) => (
                    <li key={`${f.fileId}-${idx}`} className="flex justify-between gap-2 text-[11px]">
                      <span className="truncate text-slate-200">{f.fileName}</span>
                      <span className="shrink-0 font-mono text-rose-300">{f.signature}</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </div>
      </SettingsCard>

      <DirtySaveBar
        dirty={isDirty}
        saving={saving}
        onReset={() => savedCfg && setCfg(savedCfg)}
        saveLabel="Enregistrer ClamAV"
        isFormSubmit
      />
    </form>
  );
}

export function NotificationsSettingsCard({ onNotify, onApiError }: AntivirusAndNotifyProps) {
  const [savedState, setSavedState] = useState<{
    enabled: boolean;
    channel: NotifyConfigView['channel'];
    url: string;
    alertAntivirus: boolean;
    alertSyncError: boolean;
  } | null>(null);
  const [enabled, setEnabled] = useState(false);
  const [channel, setChannel] = useState<NotifyConfigView['channel']>('webhook');
  const [url, setUrl] = useState('');
  const [token, setToken] = useState('');
  const [hasToken, setHasToken] = useState(false);
  const [alertAntivirus, setAlertAntivirus] = useState(true);
  const [alertSyncError, setAlertSyncError] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);

  useEffect(() => {
    api
      .adminGetNotifications()
      .then((res) => {
        setEnabled(res.enabled);
        setChannel(res.channel);
        setUrl(res.url || '');
        setHasToken(res.hasToken);
        setAlertAntivirus(res.alertAntivirus);
        const syncErr = res.alertSyncError ?? true;
        setAlertSyncError(syncErr);
        setSavedState({
          enabled: res.enabled,
          channel: res.channel,
          url: res.url || '',
          alertAntivirus: res.alertAntivirus,
          alertSyncError: syncErr,
        });
      })
      .catch(() => {});
  }, []);

  const urlInvalid = !isValidHttpUrl(url);
  const isDirty =
    savedState !== null &&
    (enabled !== savedState.enabled ||
      channel !== savedState.channel ||
      url !== savedState.url ||
      alertAntivirus !== savedState.alertAntivirus ||
      alertSyncError !== savedState.alertSyncError ||
      token.trim() !== '');

  function handleReset() {
    if (!savedState) return;
    setEnabled(savedState.enabled);
    setChannel(savedState.channel);
    setUrl(savedState.url);
    setAlertAntivirus(savedState.alertAntivirus);
    setAlertSyncError(savedState.alertSyncError);
    setToken('');
  }

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (urlInvalid) {
      onNotify('err', 'Veuillez saisir une URL http:// ou https:// valide.');
      return;
    }
    setSaving(true);
    try {
      const patch: Parameters<typeof api.adminUpdateNotifications>[0] = {
        enabled,
        channel,
        url,
        alertAntivirus,
        alertSyncError,
      };
      if (token.trim() !== '') {
        patch.token = token.trim();
      }
      const res = await api.adminUpdateNotifications(patch);
      setHasToken(res.hasToken);
      setToken('');
      setSavedState({
        enabled: res.enabled,
        channel: res.channel,
        url: res.url || '',
        alertAntivirus: res.alertAntivirus,
        alertSyncError: res.alertSyncError ?? true,
      });
      onNotify('ok', 'Paramètres de notifications enregistrés.');
    } catch (err) {
      onApiError(err, 'Enregistrement des notifications impossible.');
    } finally {
      setSaving(false);
    }
  }

  async function handleTest() {
    setTesting(true);
    try {
      await api.adminTestNotification();
      onNotify('ok', 'Notification de test envoyée.');
    } catch (err) {
      onApiError(err, 'Échec de l’envoi de la notification de test.');
    } finally {
      setTesting(false);
    }
  }

  return (
    <form onSubmit={handleSave}>
      <SettingsCard
        icon={<Bell className="h-4 w-4" />}
        iconBgClass="bg-amber-500/12 text-amber-400"
        title="Alertes & Notifications"
        description="Recevez des alertes externes via Webhook, Gotify, ntfy ou Discord."
        badge={
          <span
            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
              enabled ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
            }`}
          >
            {enabled ? 'Actif' : 'Désactivé'}
          </span>
        }
        headerRight={
          <div className="flex items-center gap-2.5">
            <span className="text-xs text-slate-400">{enabled ? 'Activé' : 'Inactif'}</span>
            <SettingsSwitch
              ariaLabel="Activer les notifications externes"
              checked={enabled}
              onChange={setEnabled}
            />
          </div>
        }
      >
        <div className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-3">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">Canal</label>
              <select
                value={channel}
                onChange={(e) => setChannel(e.target.value as NotifyConfigView['channel'])}
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="webhook">Webhook JSON</option>
                <option value="gotify">Gotify</option>
                <option value="ntfy">ntfy</option>
                <option value="discord">Discord Webhook</option>
              </select>
            </div>
            <div className="sm:col-span-2">
              <label className="mb-1 block text-xs font-medium text-slate-300">
                URL de destination
              </label>
              <input
                type="url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder={
                  channel === 'gotify'
                    ? 'https://gotify.exemple.fr/message'
                    : channel === 'ntfy'
                      ? 'https://ntfy.sh/mon-topic-prive'
                      : 'https://...'
                }
                className={`w-full rounded-xl border bg-slate-950 px-3 py-2 text-xs text-white focus:outline-none ${
                  urlInvalid
                    ? 'border-rose-500/70 focus:border-rose-400'
                    : 'border-slate-700/90 focus:border-sky-500'
                }`}
              />
              {urlInvalid && (
                <p className="mt-1 text-[10px] text-rose-400">
                  L&apos;URL doit commencer par http:// ou https://.
                </p>
              )}
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-300">
                Jeton / Clé API (optionnel{hasToken ? ' · déjà enregistré' : ''})
              </label>
              <input
                type="password"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={
                  hasToken ? 'Laisser vide pour conserver le jeton' : 'Token Bearer / Gotify'
                }
                className="w-full rounded-xl border border-slate-700/90 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              />
            </div>

            <div className="flex items-end">
              <SettingsRow
                className="w-full"
                title="Alertes Antivirus (ClamAV)"
                description="Menaces bloquées et rapports de scans."
                control={
                  <SettingsSwitch
                    size="sm"
                    checked={alertAntivirus}
                    onChange={setAlertAntivirus}
                  />
                }
              />
            </div>
          </div>

          <SettingsRow
            title="Alertes d'échec de synchronisation"
            description="Prévenir lorsqu'une tâche de synchronisation (planifiée, auto ou manuelle) échoue."
            control={
              <SettingsSwitch
                size="sm"
                checked={alertSyncError}
                onChange={setAlertSyncError}
              />
            }
          />

          <div className="flex justify-end">
            <button
              type="button"
              disabled={testing || !url.trim() || urlInvalid}
              onClick={() => void handleTest()}
              className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3.5 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
            >
              <Send className="h-3.5 w-3.5 text-sky-400" />
              <span>{testing ? 'Envoi…' : 'Envoyer un test'}</span>
            </button>
          </div>
        </div>
      </SettingsCard>

      <DirtySaveBar
        dirty={isDirty}
        saving={saving}
        disabled={urlInvalid}
        onReset={handleReset}
        saveLabel="Enregistrer les notifications"
        isFormSubmit
      />
    </form>
  );
}
