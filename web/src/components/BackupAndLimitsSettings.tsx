import { FormEvent, useEffect, useRef, useState } from 'react';
import { Download, HardDrive, Lock, ShieldCheck, Upload } from 'lucide-react';
import { api, ConfigRestoreSummary, InstanceLimits } from '../api/client';

interface BackupAndLimitsProps {
  onMountsChanged: () => void;
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function InstanceLimitsCard({ onNotify, onApiError }: Omit<BackupAndLimitsProps, 'onMountsChanged'>) {
  const [limits, setLimits] = useState<InstanceLimits | null>(null);
  const [maxUploadMB, setMaxUploadMB] = useState('512');
  const [trashDays, setTrashDays] = useState('30');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api
      .adminGetLimits()
      .then((res) => {
        setLimits(res);
        setMaxUploadMB(String(res.maxUploadMB));
        setTrashDays(String(res.defaultTrashRetentionDays));
      })
      .catch(() => {});
  }, []);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    const upVal = Number(maxUploadMB);
    const trVal = Number(trashDays);
    if (!Number.isFinite(upVal) || upVal < 1 || upVal > 102400) {
      onNotify('err', 'Taille max d’envoi : entre 1 Mo et 102400 Mo (100 Go).');
      return;
    }
    if (!Number.isFinite(trVal) || trVal < 0 || trVal > 3650) {
      onNotify('err', 'Rétention corbeille : entre 0 et 3650 jours.');
      return;
    }
    setSaving(true);
    try {
      const updated = await api.adminUpdateLimits({
        maxUploadMB: Math.round(upVal),
        defaultTrashRetentionDays: Math.round(trVal),
      });
      setLimits(updated);
      onNotify('ok', 'Limites d’envoi et corbeille par défaut mises à jour.');
    } catch (err) {
      onApiError(err, 'Mise à jour des limites impossible.');
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="mb-4 flex items-center gap-2.5 border-b border-slate-800/80 pb-3.5">
        <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 text-sky-400">
          <HardDrive className="h-4 w-4" />
        </div>
        <div>
          <h2 className="text-sm font-semibold text-white">
            Limites d&apos;envoi &amp; Corbeille par défaut
          </h2>
          <p className="text-[11px] text-slate-400">
            Surcharge dynamiquement les valeurs du .env sans redémarrer le conteneur
          </p>
        </div>
      </div>

      <form onSubmit={handleSave} className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-300">
              Taille maximale par fichier envoyé (Mo)
            </label>
            <input
              type="number"
              min={1}
              max={102400}
              value={maxUploadMB}
              onChange={(e) => setMaxUploadMB(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            />
            <p className="mt-1 text-[10px] text-slate-500">
              Valeur .env : {limits ? `${limits.envMaxUploadMB} Mo` : '—'} · S&apos;applique aux
              envois locaux, S3, SFTP et WebDAV.
            </p>
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-slate-300">
              Rétention par défaut de la corbeille (jours)
            </label>
            <input
              type="number"
              min={0}
              max={3650}
              value={trashDays}
              onChange={(e) => setTrashDays(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
            />
            <p className="mt-1 text-[10px] text-slate-500">
              Valeur .env : {limits ? `${limits.envTrashRetentionDays} j` : '—'} · 0 = désactivé.
              Chaque utilisateur peut personnaliser sa propre corbeille.
            </p>
          </div>
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={saving}
            className="rounded-xl bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            {saving ? 'Enregistrement…' : 'Enregistrer les limites'}
          </button>
        </div>
      </form>
    </section>
  );
}

export function EncryptedConfigBackupCard({
  onMountsChanged,
  onNotify,
  onApiError,
}: BackupAndLimitsProps) {
  const [exportPass, setExportPass] = useState('');
  const [exportPass2, setExportPass2] = useState('');
  const [exporting, setExporting] = useState(false);

  const [restorePass, setRestorePass] = useState('');
  const [restoreFileName, setRestoreFileName] = useState('');
  const [restoreRaw, setRestoreRaw] = useState('');
  const [restoring, setRestoring] = useState(false);
  const [lastSummary, setLastSummary] = useState<ConfigRestoreSummary | null>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);

  async function handleExport(e: FormEvent) {
    e.preventDefault();
    if (exportPass.length < 8) {
      onNotify('err', 'Mot de passe de chiffrement : 8 caractères minimum.');
      return;
    }
    if (exportPass !== exportPass2) {
      onNotify('err', 'Les deux mots de passe ne correspondent pas.');
      return;
    }
    setExporting(true);
    try {
      const filename = await api.adminExportConfigBackup(exportPass);
      setExportPass('');
      setExportPass2('');
      onNotify('ok', `Sauvegarde chiffrée téléchargée (${filename}).`);
    } catch (err) {
      onApiError(err, 'Export de la sauvegarde chiffrée impossible.');
    } finally {
      setExporting(false);
    }
  }

  async function handleRestore(e: FormEvent) {
    e.preventDefault();
    if (!restoreRaw) {
      onNotify('err', 'Sélectionnez d’abord un fichier .fcbackup.');
      return;
    }
    if (restorePass.length < 8) {
      onNotify('err', 'Saisissez le mot de passe de déchiffrement (8 caractères min.).');
      return;
    }
    setRestoring(true);
    try {
      const res = await api.adminRestoreConfigBackup(restorePass, restoreRaw);
      setLastSummary(res.summary);
      setRestorePass('');
      setRestoreRaw('');
      setRestoreFileName('');
      onMountsChanged();
      onNotify('ok', 'Configuration restaurée avec succès.');
    } catch (err) {
      onApiError(err, 'Restauration impossible (mot de passe incorrect ou fichier invalide).');
    } finally {
      setRestoring(false);
    }
  }

  return (
    <section className="cloud-panel rounded-2xl border border-slate-800 bg-slate-900/70 p-5 shadow-lg">
      <div className="mb-4 flex items-center gap-2.5 border-b border-slate-800/80 pb-3.5">
        <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-400">
          <Lock className="h-4 w-4" />
        </div>
        <div>
          <h2 className="text-sm font-semibold text-white">
            Sauvegarde chiffrée &amp; Restauration (Paramètres + Base de données)
          </h2>
          <p className="text-[11px] text-slate-400">
            Exporte et restaure en un seul fichier chiffré AES-256-GCM (Argon2id) tous les
            paramètres, comptes, montages S3 / SFTP / WebDAV et un instantané cohérent de la base
            SQLite — sans les fichiers envoyés dans le cloud.
          </p>
        </div>
      </div>

      <div className="grid gap-5 lg:grid-cols-2">
        {/* Exporter */}
        <form
          onSubmit={handleExport}
          className="space-y-3 rounded-xl border border-slate-800 bg-slate-950/50 p-4"
        >
          <div className="flex items-center gap-2 text-xs font-semibold text-white">
            <Download className="h-3.5 w-3.5 text-sky-400" />
            <span>Exporter une sauvegarde chiffrée (.fcbackup)</span>
          </div>
          <input
            type="password"
            value={exportPass}
            onChange={(e) => setExportPass(e.target.value)}
            placeholder="Mot de passe de chiffrement (8 car. min.)"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
          />
          <input
            type="password"
            value={exportPass2}
            onChange={(e) => setExportPass2(e.target.value)}
            placeholder="Confirmer le mot de passe"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
          />
          <button
            type="submit"
            disabled={exporting}
            className="flex w-full items-center justify-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            <Download className="h-3.5 w-3.5" />
            <span>{exporting ? 'Chiffrement…' : 'Télécharger la sauvegarde chiffrée'}</span>
          </button>
        </form>

        {/* Restaurer */}
        <form
          onSubmit={handleRestore}
          className="space-y-3 rounded-xl border border-slate-800 bg-slate-950/50 p-4"
        >
          <div className="flex items-center gap-2 text-xs font-semibold text-white">
            <Upload className="h-3.5 w-3.5 text-emerald-400" />
            <span>Restaurer depuis un fichier .fcbackup</span>
          </div>
          <input
            ref={fileRef}
            type="file"
            accept=".fcbackup,.json"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (!f) return;
              setRestoreFileName(f.name);
              void f.text().then((txt) => setRestoreRaw(txt));
              e.target.value = '';
            }}
          />
          <button
            type="button"
            onClick={() => fileRef.current?.click()}
            className="flex w-full items-center justify-between rounded-xl border border-dashed border-slate-700 bg-slate-950 px-3 py-2 text-xs text-slate-300 hover:border-sky-500/60"
          >
            <span className="truncate">
              {restoreFileName || 'Choisir un fichier .fcbackup…'}
            </span>
            <Upload className="h-3.5 w-3.5 shrink-0 text-slate-400" />
          </button>
          <input
            type="password"
            value={restorePass}
            onChange={(e) => setRestorePass(e.target.value)}
            placeholder="Mot de passe de déchiffrement"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
          />
          <button
            type="submit"
            disabled={restoring || !restoreRaw}
            className="flex w-full items-center justify-center gap-1.5 rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-3.5 py-2 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-50"
          >
            <ShieldCheck className="h-3.5 w-3.5" />
            <span>{restoring ? 'Restauration…' : 'Restaurer la configuration'}</span>
          </button>
        </form>
      </div>

      {lastSummary && (
        <div className="mt-4 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-2.5 text-xs text-emerald-200">
          Restauration terminée : {lastSummary.settingsRestored} réglage(s),{' '}
          {lastSummary.usersRestored} compte(s), {lastSummary.s3Restored} S3,{' '}
          {lastSummary.sftpRestored} SFTP, {lastSummary.webdavRestored} WebDAV.
        </div>
      )}
    </section>
  );
}
