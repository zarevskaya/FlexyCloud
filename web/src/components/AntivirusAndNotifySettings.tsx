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
import { formatDate } from '../utils/format';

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
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-slate-800/80 pb-3.5">
        <div className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-400">
            <ShieldCheck className="h-4 w-4" />
          </div>
          <div>
            <h2 className="text-sm font-semibold text-white">Antivirus ClamAV (Optionnel)</h2>
            <p className="text-[11px] text-slate-400">
              Activation en 1 clic — 0 Mo de RAM au repos. Les signatures sont téléchargées
              automatiquement à l&apos;activation.
            </p>
          </div>
        </div>
        <button
          type="button"
          disabled={saving}
          onClick={() => void handleToggleEnabled(!cfg.enabled)}
          className={`flex items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-semibold transition disabled:opacity-50 ${
            cfg.enabled
              ? 'bg-emerald-500 text-slate-950 hover:bg-emerald-400'
              : 'border border-slate-700 bg-slate-950 text-slate-200 hover:bg-slate-800'
          }`}
        >
          <ShieldCheck className="h-3.5 w-3.5" />
          <span>{cfg.enabled ? 'Activé' : 'Activer ClamAV'}</span>
        </button>
      </div>

      <form onSubmit={handleSave} className="space-y-4">
        {/* Sélecteur de mode : Intégré (1-clic) vs Serveur clamd externe */}
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs text-slate-300">Mode de fonctionnement</label>
            <select
              value={cfg.mode}
              onChange={(e) =>
                setCfg((c) => ({ ...c, mode: e.target.value as AntivirusConfig['mode'] }))
              }
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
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
                  {data?.localAvailable ? data.localVersion || 'ClamAV prêt' : 'Moteur ClamAV absent hors Docker'}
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
              <label className="mb-1 block text-xs text-slate-300">Adresse du démon clamd (TCP)</label>
              <div className="flex gap-2">
                <input
                  type="text"
                  value={cfg.host}
                  onChange={(e) => setCfg((c) => ({ ...c, host: e.target.value }))}
                  placeholder="clamav:3310"
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                />
                <button
                  type="button"
                  disabled={testing}
                  onClick={() => void handleTest()}
                  className="flex shrink-0 items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
                >
                  <Wifi className="h-3.5 w-3.5 text-sky-400" />
                  <span>{testing ? 'Test…' : 'Tester'}</span>
                </button>
              </div>
            </div>
          )}
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="grid grid-cols-2 gap-2 sm:col-span-2">
            <div>
              <label className="mb-1 block text-xs text-slate-300">Scans programmés</label>
              <select
                value={cfg.schedule}
                onChange={(e) =>
                  setCfg((c) => ({
                    ...c,
                    schedule: e.target.value as AntivirusConfig['schedule'],
                  }))
                }
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
              >
                <option value="off">Désactivé</option>
                <option value="daily">Quotidien</option>
                <option value="weekly">Hebdomadaire</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-slate-300">Heure du scan</label>
              <select
                disabled={cfg.schedule === 'off'}
                value={cfg.scheduleHour}
                onChange={(e) => setCfg((c) => ({ ...c, scheduleHour: Number(e.target.value) }))}
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none disabled:opacity-50"
              >
                {Array.from({ length: 24 }).map((_, h) => (
                  <option key={h} value={h}>
                    {String(h).padStart(2, '0')}:00
                  </option>
                ))}
              </select>
            </div>
          </div>
        </div>

        <div className="grid gap-2.5 sm:grid-cols-3">
          <label className="flex items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/50 px-3 py-2.5 text-xs text-slate-200">
            <span>Analyser à l&apos;envoi</span>
            <input
              type="checkbox"
              checked={cfg.scanOnUpload}
              onChange={(e) => setCfg((c) => ({ ...c, scanOnUpload: e.target.checked }))}
              className="h-4 w-4 accent-sky-500"
            />
          </label>
          <label className="flex items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/50 px-3 py-2.5 text-xs text-slate-200">
            <span>Alerter si menace</span>
            <input
              type="checkbox"
              checked={cfg.notifyOnThreat}
              onChange={(e) => setCfg((c) => ({ ...c, notifyOnThreat: e.target.checked }))}
              className="h-4 w-4 accent-sky-500"
            />
          </label>
          <label className="flex items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/50 px-3 py-2.5 text-xs text-slate-200">
            <span>Rapport scan sain</span>
            <input
              type="checkbox"
              checked={cfg.notifyOnScanSummary}
              onChange={(e) => setCfg((c) => ({ ...c, notifyOnScanSummary: e.target.checked }))}
              className="h-4 w-4 accent-sky-500"
            />
          </label>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={!cfg.enabled || scanning || data?.running}
              onClick={() => void handleTriggerScan()}
              className="flex items-center gap-1.5 rounded-xl border border-emerald-500/35 bg-emerald-500/12 px-3 py-2 text-xs font-medium text-emerald-300 hover:bg-emerald-500/20 disabled:opacity-50"
            >
              <Play className="h-3.5 w-3.5" />
              <span>{data?.running ? 'Scan en cours…' : 'Lancer un scan maintenant'}</span>
            </button>
            <button
              type="button"
              onClick={() => void load()}
              title="Actualiser le rapport"
              className="rounded-xl border border-slate-700 p-2 text-slate-400 hover:bg-slate-800 hover:text-white"
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </button>
          </div>
          <button
            type="submit"
            disabled={saving}
            className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            {saving ? 'Enregistrement…' : 'Enregistrer ClamAV'}
          </button>
        </div>
      </form>

      {/* Dernier rapport de scan */}
      {report && (report.lastScanAt > 0 || report.error) && (
        <div className="mt-4 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 text-xs">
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
    </section>
  );
}

export function NotificationsSettingsCard({ onNotify, onApiError }: AntivirusAndNotifyProps) {
  const [enabled, setEnabled] = useState(false);
  const [channel, setChannel] = useState<NotifyConfigView['channel']>('webhook');
  const [url, setUrl] = useState('');
  const [token, setToken] = useState('');
  const [hasToken, setHasToken] = useState(false);
  const [alertAntivirus, setAlertAntivirus] = useState(true);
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
      })
      .catch(() => {});
  }, []);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      const patch: Parameters<typeof api.adminUpdateNotifications>[0] = {
        enabled,
        channel,
        url,
        alertAntivirus,
      };
      if (token.trim() !== '') {
        patch.token = token.trim();
      }
      const res = await api.adminUpdateNotifications(patch);
      setHasToken(res.hasToken);
      setToken('');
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
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-slate-800/80 pb-3.5">
        <div className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-amber-500/15 text-amber-400">
            <Bell className="h-4 w-4" />
          </div>
          <div>
            <h2 className="text-sm font-semibold text-white">Alertes &amp; Notifications</h2>
            <p className="text-[11px] text-slate-400">
              Recevez des alertes externes via Webhook, Gotify, ntfy ou Discord
            </p>
          </div>
        </div>
        <label className="flex items-center gap-2 text-xs font-medium text-slate-200">
          <span>Activer</span>
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
            className="h-4 w-4 accent-sky-500"
          />
        </label>
      </div>

      <form onSubmit={handleSave} className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-3">
          <div>
            <label className="mb-1 block text-xs text-slate-300">Canal</label>
            <select
              value={channel}
              onChange={(e) => setChannel(e.target.value as NotifyConfigView['channel'])}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            >
              <option value="webhook">Webhook JSON</option>
              <option value="gotify">Gotify</option>
              <option value="ntfy">ntfy</option>
              <option value="discord">Discord Webhook</option>
            </select>
          </div>
          <div className="sm:col-span-2">
            <label className="mb-1 block text-xs text-slate-300">URL de destination</label>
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
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            />
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs text-slate-300">
              Jeton / Clé API (optionnel{hasToken ? ' · déjà enregistré' : ''})
            </label>
            <input
              type="password"
              value={token}
              onChange={(e) => setToken(e.target.value)}
              placeholder={hasToken ? 'Laisser vide pour conserver le jeton' : 'Token Bearer / Gotify'}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            />
          </div>

          <label className="flex items-center justify-between gap-3 self-end rounded-xl border border-slate-800 bg-slate-950/50 px-3.5 py-2.5 text-xs text-slate-200">
            <div>
              <div className="font-medium">Alertes Antivirus (ClamAV)</div>
              <div className="text-[10px] text-slate-400">
                Menaces bloquées et rapports de scans programmés
              </div>
            </div>
            <input
              type="checkbox"
              checked={alertAntivirus}
              onChange={(e) => setAlertAntivirus(e.target.checked)}
              className="h-4 w-4 shrink-0 accent-sky-500"
            />
          </label>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2">
          <button
            type="button"
            disabled={testing || !url.trim()}
            onClick={() => void handleTest()}
            className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3.5 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
          >
            <Send className="h-3.5 w-3.5 text-sky-400" />
            <span>{testing ? 'Envoi…' : 'Envoyer un test'}</span>
          </button>
          <button
            type="submit"
            disabled={saving}
            className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            {saving ? 'Enregistrement…' : 'Enregistrer'}
          </button>
        </div>
      </form>
    </section>
  );
}
