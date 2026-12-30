import { useCallback, useEffect, useState } from 'react';
import { Activity, RefreshCw } from 'lucide-react';
import { api, AuditEntry, User } from '../../api/client';
import { formatDate } from '../../utils/format';
import { AUDIT_LABELS } from '../../utils/auditLabels';
import { SectionHeader, SettingsCard } from './SettingsPrimitives';

interface ActivitySettingsProps {
  user: User;
  onApiError: (err: unknown, fallback: string) => void;
}

export function ActivitySettings({ user, onApiError }: ActivitySettingsProps) {
  const [auditScope, setAuditScope] = useState<'self' | 'all'>(
    user.role === 'admin' ? 'all' : 'self',
  );
  const [auditEntries, setAuditEntries] = useState<AuditEntry[]>([]);
  const [trashRetentionDays, setTrashRetentionDays] = useState<number>(30);
  const [loadingAudit, setLoadingAudit] = useState(true);

  const loadAudit = useCallback(
    async (scope: 'self' | 'all') => {
      setLoadingAudit(true);
      try {
        const res = await api.listAudit(scope, 80);
        setAuditEntries(res.entries ?? []);
        setTrashRetentionDays(res.trashRetentionDays ?? 0);
      } catch (err) {
        onApiError(err, 'Chargement du journal impossible.');
      } finally {
        setLoadingAudit(false);
      }
    },
    [onApiError],
  );

  useEffect(() => {
    void loadAudit(auditScope);
  }, [auditScope, loadAudit]);

  return (
    <div className="space-y-5">
      <SectionHeader
        title="Journal d’activité"
        description="Consultez l’historique des connexions, partages, modifications et opérations de sécurité."
      />

      <SettingsCard
        icon={<Activity className="h-4 w-4" />}
        iconBgClass="bg-emerald-500/12 text-emerald-400"
        title="Événements récents"
        description={
          trashRetentionDays > 0
            ? `Purge automatique de la corbeille : après ${trashRetentionDays} jours.`
            : 'Purge automatique de la corbeille : désactivée.'
        }
        headerRight={
          <div className="flex items-center gap-2">
            {user.role === 'admin' && (
              <div className="flex rounded-xl border border-slate-800 bg-slate-950 p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setAuditScope('all')}
                  className={`rounded-lg px-2.5 py-1 transition ${
                    auditScope === 'all'
                      ? 'bg-slate-800 font-medium text-white'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  Serveur
                </button>
                <button
                  type="button"
                  onClick={() => setAuditScope('self')}
                  className={`rounded-lg px-2.5 py-1 transition ${
                    auditScope === 'self'
                      ? 'bg-slate-800 font-medium text-white'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  Mon compte
                </button>
              </div>
            )}
            <button
              type="button"
              onClick={() => void loadAudit(auditScope)}
              title="Actualiser"
              className="rounded-xl border border-slate-800 bg-slate-950 p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loadingAudit ? 'animate-spin' : ''}`} />
            </button>
          </div>
        }
      >
        {loadingAudit ? (
          <div className="py-8 text-center text-xs text-slate-400">Chargement…</div>
        ) : auditEntries.length === 0 ? (
          <div className="py-8 text-center text-xs text-slate-500">
            Aucun événement enregistré pour le moment.
          </div>
        ) : (
          <div className="max-h-[28rem] divide-y divide-slate-800/70 overflow-auto pr-1">
            {auditEntries.map((ev) => (
              <div
                key={ev.id}
                className="flex flex-col justify-between gap-1 py-2.5 text-xs sm:flex-row sm:items-center"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <span
                    className={`h-2 w-2 shrink-0 rounded-full ${
                      ev.ok ? 'bg-emerald-400' : 'bg-rose-500'
                    }`}
                  />
                  <span className="shrink-0 font-medium text-slate-200">
                    {AUDIT_LABELS[ev.action] ?? ev.action}
                  </span>
                  {auditScope === 'all' && ev.username && (
                    <span className="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                      {ev.username}
                    </span>
                  )}
                  {ev.target && (
                    <span className="truncate text-slate-400" title={ev.target}>
                      {ev.target}
                    </span>
                  )}
                </div>
                <div className="flex shrink-0 items-center gap-2 pl-4 text-[11px] text-slate-500 sm:pl-0">
                  {ev.ip && <span className="font-mono">{ev.ip}</span>}
                  <span>{formatDate(ev.createdAt)}</span>
                </div>
              </div>
            ))}
          </div>
        )}
      </SettingsCard>
    </div>
  );
}
