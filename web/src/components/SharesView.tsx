import { FormEvent, useCallback, useEffect, useState } from 'react';
import {
  Check,
  CloudUpload,
  Copy,
  File as FileIcon,
  Folder as FolderIcon,
  Link2,
  Lock,
  Plus,
  Trash2,
  Users,
} from 'lucide-react';
import { api, DropLinkRecord, Folder, ShareRecord, UserShareRecord } from '../api/client';
import { formatBytes, formatDate } from '../utils/format';

interface SharesViewProps {
  onNotify: (type: 'ok' | 'err', text: string) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

export function SharesView({ onNotify, onApiError }: SharesViewProps) {
  const [tab, setTab] = useState<'shares' | 'drops' | 'users'>('shares');
  const [shares, setShares] = useState<ShareRecord[]>([]);
  const [drops, setDrops] = useState<DropLinkRecord[]>([]);
  const [userShares, setUserShares] = useState<UserShareRecord[]>([]);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [loading, setLoading] = useState(true);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  // Formulaire de création d'un lien de dépôt
  const [showCreateDrop, setShowCreateDrop] = useState(false);
  const [dropTitle, setDropTitle] = useState('');
  const [dropFolderId, setDropFolderId] = useState<string>('');
  const [dropPassword, setDropPassword] = useState('');
  const [dropExpiresHours, setDropExpiresHours] = useState<string>('168');
  const [dropMaxFiles, setDropMaxFiles] = useState<string>('');
  const [dropMaxTotalMB, setDropMaxTotalMB] = useState<string>('');
  const [creatingDrop, setCreatingDrop] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [sRes, dRes, uRes, fRes] = await Promise.all([
        api.listShares(),
        api.listDrops(),
        api.listUserSharesSent(),
        api.listAllFolders(),
      ]);
      setShares(sRes.shares ?? []);
      setDrops(dRes.drops ?? []);
      setUserShares(uRes.shares ?? []);
      setFolders(fRes.folders ?? []);
    } catch (err) {
      onApiError(err, 'Chargement des liens impossible.');
    } finally {
      setLoading(false);
    }
  }, [onApiError]);

  useEffect(() => {
    void load();
  }, [load]);

  function copyUrl(id: string, url: string) {
    void navigator.clipboard.writeText(url).then(() => {
      setCopiedId(id);
      onNotify('ok', 'Lien copié dans le presse-papiers.');
      window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 2000);
    });
  }

  async function revokeShare(s: ShareRecord) {
    try {
      await api.deleteShare(s.id);
      onNotify('ok', `Lien de partage pour « ${s.itemName} » révoqué.`);
      await load();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

  async function revokeDrop(d: DropLinkRecord) {
    try {
      await api.deleteDrop(d.id);
      onNotify('ok', `Lien de dépôt « ${d.title} » révoqué.`);
      await load();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

  async function toggleUserSharePerm(us: UserShareRecord) {
    const next = us.permission === 'write' ? 'read' : 'write';
    try {
      await api.updateUserSharePermission(us.id, next);
      onNotify(
        'ok',
        `Permission pour ${us.recipientUsername} passée en ${next === 'write' ? 'lecture & écriture' : 'lecture seule'}.`,
      );
      await load();
    } catch (err) {
      onApiError(err, 'Modification de permission impossible.');
    }
  }

  async function revokeUserShare(us: UserShareRecord) {
    try {
      await api.deleteUserShare(us.id);
      onNotify('ok', `Partage interne de « ${us.itemName} » avec ${us.recipientUsername} révoqué.`);
      await load();
    } catch (err) {
      onApiError(err, 'Révocation impossible.');
    }
  }

  async function handleCreateDrop(e: FormEvent) {
    e.preventDefault();
    setCreatingDrop(true);
    try {
      const expiresInHours = dropExpiresHours ? Number(dropExpiresHours) : null;
      const maxFiles = dropMaxFiles ? Number(dropMaxFiles) : null;
      const maxTotalBytes = dropMaxTotalMB ? Math.round(Number(dropMaxTotalMB) * 1024 * 1024) : null;

      const created = await api.createDrop({
        folderId: dropFolderId || null,
        title: dropTitle.trim() || 'Dépôt de fichiers',
        password: dropPassword.trim() || undefined,
        expiresInHours: expiresInHours && expiresInHours > 0 ? expiresInHours : null,
        maxFiles: maxFiles && maxFiles > 0 ? maxFiles : null,
        maxTotalBytes: maxTotalBytes && maxTotalBytes > 0 ? maxTotalBytes : null,
      });

      setDropTitle('');
      setDropPassword('');
      setDropMaxFiles('');
      setDropMaxTotalMB('');
      setShowCreateDrop(false);
      await load();
      copyUrl(created.id, `${window.location.origin}/d/${created.token}`);
    } catch (err) {
      onApiError(err, 'Création du lien de dépôt impossible.');
    } finally {
      setCreatingDrop(false);
    }
  }

  const now = Math.floor(Date.now() / 1000);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold text-white">Liens publics</h1>
          <p className="text-xs text-slate-400">
            Gérez vos liens de téléchargement et vos liens de dépôt en aveugle.
          </p>
        </div>

        <div className="inline-flex rounded-xl border border-slate-800 bg-slate-900/70 p-1 text-xs">
          <button
            type="button"
            onClick={() => setTab('shares')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-medium transition ${
              tab === 'shares' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Link2 className="h-3.5 w-3.5" />
            <span>Téléchargement ({shares.length})</span>
          </button>
          <button
            type="button"
            onClick={() => setTab('drops')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-medium transition ${
              tab === 'drops' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <CloudUpload className="h-3.5 w-3.5" />
            <span>Dépôt ({drops.length})</span>
          </button>
          <button
            type="button"
            onClick={() => setTab('users')}
            className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-medium transition ${
              tab === 'users' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Users className="h-3.5 w-3.5" />
            <span>Utilisateurs ({userShares.length})</span>
          </button>
        </div>
      </div>

      {tab === 'shares' ? (
        <div className="cloud-panel overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/50">
          {loading ? (
            <div className="py-16 text-center text-sm text-slate-400">Chargement…</div>
          ) : shares.length === 0 ? (
            <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
                <Link2 className="h-6 w-6" />
              </div>
              <div className="text-sm font-medium text-slate-200">Aucun lien de partage actif</div>
              <p className="max-w-sm text-xs text-slate-400">
                Cliquez sur l&apos;icône de partage sur n&apos;importe quel fichier ou dossier pour
                générer un lien public sécurisé.
              </p>
            </div>
          ) : (
            <div className="divide-y divide-slate-800/70">
              {shares.map((s) => {
                const expired = s.expiresAt !== null && now >= s.expiresAt;
                const exhausted = s.maxDownloads !== null && s.downloads >= s.maxDownloads;
                return (
                  <div
                    key={s.id}
                    className="flex flex-col justify-between gap-3 px-4 py-3.5 transition hover:bg-slate-800/40 sm:flex-row sm:items-center"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      {s.kind === 'folder' ? (
                        <FolderIcon className="h-5 w-5 shrink-0 fill-sky-500/20 text-sky-400" />
                      ) : (
                        <FileIcon className="h-5 w-5 shrink-0 text-sky-400" />
                      )}
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="truncate text-sm font-medium text-slate-100">
                            {s.itemName}
                          </span>
                          {s.hasPassword && (
                            <span className="inline-flex items-center gap-1 rounded-md bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-300">
                              <Lock className="h-2.5 w-2.5" />
                              Mot de passe
                            </span>
                          )}
                          {(expired || exhausted) && (
                            <span className="rounded-md bg-rose-500/15 px-1.5 py-0.5 text-[10px] font-medium text-rose-300">
                              {expired ? 'Expiré' : 'Limite atteinte'}
                            </span>
                          )}
                        </div>
                        <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-slate-500">
                          <span>
                            {s.downloads}
                            {s.maxDownloads ? ` / ${s.maxDownloads}` : ''} téléchargement
                            {s.downloads > 1 ? 's' : ''}
                          </span>
                          <span>·</span>
                          <span>
                            {s.expiresAt ? `Expire le ${formatDate(s.expiresAt)}` : 'Sans expiration'}
                          </span>
                        </div>
                      </div>
                    </div>

                    <div className="flex items-center gap-1.5 self-end sm:self-auto">
                      <button
                        type="button"
                        onClick={() => copyUrl(s.id, `${window.location.origin}/s/${s.token}`)}
                        className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                      >
                        {copiedId === s.id ? (
                          <Check className="h-3.5 w-3.5 text-emerald-400" />
                        ) : (
                          <Copy className="h-3.5 w-3.5 text-sky-400" />
                        )}
                        <span>{copiedId === s.id ? 'Copié' : 'Copier le lien'}</span>
                      </button>
                      <button
                        type="button"
                        title="Révoquer le lien"
                        onClick={() => revokeShare(s)}
                        className="rounded-lg p-2 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      ) : tab === 'users' ? (
        <div className="cloud-panel overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/50">
          {loading ? (
            <div className="py-16 text-center text-sm text-slate-400">Chargement…</div>
          ) : userShares.length === 0 ? (
            <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
                <Users className="h-6 w-6" />
              </div>
              <div className="text-sm font-medium text-slate-200">Aucun partage interne actif</div>
              <p className="max-w-sm text-xs text-slate-400">
                Partagez un dossier ou un fichier depuis « Mes fichiers » en choisissant l&apos;onglet
                « Avec un utilisateur ».
              </p>
            </div>
          ) : (
            <div className="divide-y divide-slate-800/70">
              {userShares.map((us) => (
                <div
                  key={us.id}
                  className="flex flex-col justify-between gap-3 px-4 py-3.5 transition hover:bg-slate-800/40 sm:flex-row sm:items-center"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    {us.kind === 'folder' ? (
                      <FolderIcon className="h-5 w-5 shrink-0 fill-sky-500/20 text-sky-400" />
                    ) : (
                      <FileIcon className="h-5 w-5 shrink-0 text-sky-400" />
                    )}
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="truncate text-sm font-medium text-slate-100">
                          {us.itemName}
                        </span>
                        <span className="rounded-md bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                          → {us.recipientUsername}
                        </span>
                        <span
                          className={`rounded-md px-1.5 py-0.5 text-[10px] font-medium ${
                            us.permission === 'write'
                              ? 'bg-emerald-500/15 text-emerald-300'
                              : 'bg-slate-800 text-slate-400'
                          }`}
                        >
                          {us.permission === 'write' ? 'Lecture & écriture' : 'Lecture seule'}
                        </span>
                      </div>
                      <div className="text-[11px] text-slate-500">
                        Partagé le {formatDate(us.createdAt)}
                      </div>
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 self-end sm:self-auto">
                    {us.kind === 'folder' && (
                      <button
                        type="button"
                        onClick={() => void toggleUserSharePerm(us)}
                        className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                      >
                        {us.permission === 'write' ? 'Passer en lecture' : 'Autoriser écriture'}
                      </button>
                    )}
                    <button
                      type="button"
                      title="Révoquer le partage interne"
                      onClick={() => void revokeUserShare(us)}
                      className="rounded-lg p-2 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-4">
          <div className="flex justify-end">
            <button
              type="button"
              onClick={() => setShowCreateDrop((v) => !v)}
              className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-400"
            >
              <Plus className="h-4 w-4" />
              <span>{showCreateDrop ? 'Fermer le formulaire' : 'Nouveau lien de dépôt'}</span>
            </button>
          </div>

          {showCreateDrop && (
            <form
              onSubmit={handleCreateDrop}
              className="cloud-panel space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4"
            >
              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-xs text-slate-400">Titre affiché</label>
                  <input
                    type="text"
                    value={dropTitle}
                    onChange={(e) => setDropTitle(e.target.value)}
                    placeholder="Ex. Photos mariage, Factures Q4…"
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs text-slate-400">Dossier de destination</label>
                  <select
                    value={dropFolderId}
                    onChange={(e) => setDropFolderId(e.target.value)}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  >
                    <option value="">Racine (Mes fichiers)</option>
                    {folders.map((f) => (
                      <option key={f.id} value={f.id}>
                        {f.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs text-slate-400">
                    Mot de passe (optionnel)
                  </label>
                  <input
                    type="password"
                    value={dropPassword}
                    onChange={(e) => setDropPassword(e.target.value)}
                    placeholder="Laisser vide pour accès libre"
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs text-slate-400">Expiration</label>
                  <select
                    value={dropExpiresHours}
                    onChange={(e) => setDropExpiresHours(e.target.value)}
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white focus:border-sky-500 focus:outline-none"
                  >
                    <option value="24">24 heures</option>
                    <option value="168">7 jours</option>
                    <option value="720">30 jours</option>
                    <option value="">Sans expiration</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs text-slate-400">
                    Nombre max de fichiers (optionnel)
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={10000}
                    value={dropMaxFiles}
                    onChange={(e) => setDropMaxFiles(e.target.value)}
                    placeholder="Illimité"
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs text-slate-400">
                    Volume max total en Mo (optionnel)
                  </label>
                  <input
                    type="number"
                    min={1}
                    value={dropMaxTotalMB}
                    onChange={(e) => setDropMaxTotalMB(e.target.value)}
                    placeholder="Illimité (dans votre quota)"
                    className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                </div>
              </div>
              <div className="flex justify-end gap-2 pt-1">
                <button
                  type="button"
                  onClick={() => setShowCreateDrop(false)}
                  className="rounded-xl border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
                >
                  Annuler
                </button>
                <button
                  type="submit"
                  disabled={creatingDrop}
                  className="rounded-xl bg-sky-500 px-4 py-1.5 text-xs font-medium text-white hover:bg-sky-400 disabled:opacity-50"
                >
                  {creatingDrop ? 'Création…' : 'Créer et copier le lien'}
                </button>
              </div>
            </form>
          )}

          <div className="cloud-panel overflow-hidden rounded-2xl border border-slate-800 bg-slate-900/50">
            {loading ? (
              <div className="py-16 text-center text-sm text-slate-400">Chargement…</div>
            ) : drops.length === 0 ? (
              <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
                <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-800/80 text-slate-500">
                  <CloudUpload className="h-6 w-6" />
                </div>
                <div className="text-sm font-medium text-slate-200">Aucun lien de dépôt actif</div>
                <p className="max-w-sm text-xs text-slate-400">
                  Créez un lien de dépôt pour recevoir des fichiers de tiers directement dans un
                  dossier, sans leur donner accès au reste de votre cloud.
                </p>
              </div>
            ) : (
              <div className="divide-y divide-slate-800/70">
                {drops.map((d) => {
                  const expired = d.expiresAt !== null && now >= d.expiresAt;
                  const fullFiles = d.maxFiles !== null && d.uploadedFiles >= d.maxFiles;
                  const fullBytes = d.maxTotalBytes !== null && d.uploadedBytes >= d.maxTotalBytes;
                  return (
                    <div
                      key={d.id}
                      className="flex flex-col justify-between gap-3 px-4 py-3.5 transition hover:bg-slate-800/40 sm:flex-row sm:items-center"
                    >
                      <div className="flex min-w-0 items-center gap-3">
                        <CloudUpload className="h-5 w-5 shrink-0 text-sky-400" />
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="truncate text-sm font-medium text-slate-100">
                              {d.title}
                            </span>
                            <span className="rounded-md bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                              → {d.folderName || 'Racine'}
                            </span>
                            {d.hasPassword && (
                              <span className="inline-flex items-center gap-1 rounded-md bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-300">
                                <Lock className="h-2.5 w-2.5" />
                                Mot de passe
                              </span>
                            )}
                            {(expired || fullFiles || fullBytes) && (
                              <span className="rounded-md bg-rose-500/15 px-1.5 py-0.5 text-[10px] font-medium text-rose-300">
                                {expired ? 'Expiré' : 'Limite atteinte'}
                              </span>
                            )}
                          </div>
                          <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-slate-500">
                            <span>
                              {d.uploadedFiles}
                              {d.maxFiles ? ` / ${d.maxFiles}` : ''} fichier
                              {d.uploadedFiles > 1 ? 's' : ''}
                            </span>
                            <span>·</span>
                            <span>
                              {formatBytes(d.uploadedBytes)}
                              {d.maxTotalBytes ? ` / ${formatBytes(d.maxTotalBytes)}` : ''}
                            </span>
                            <span>·</span>
                            <span>
                              {d.expiresAt
                                ? `Expire le ${formatDate(d.expiresAt)}`
                                : 'Sans expiration'}
                            </span>
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center gap-1.5 self-end sm:self-auto">
                        <button
                          type="button"
                          onClick={() => copyUrl(d.id, `${window.location.origin}/d/${d.token}`)}
                          className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                        >
                          {copiedId === d.id ? (
                            <Check className="h-3.5 w-3.5 text-emerald-400" />
                          ) : (
                            <Copy className="h-3.5 w-3.5 text-sky-400" />
                          )}
                          <span>{copiedId === d.id ? 'Copié' : 'Copier le lien'}</span>
                        </button>
                        <button
                          type="button"
                          title="Révoquer le lien de dépôt"
                          onClick={() => revokeDrop(d)}
                          className="rounded-lg p-2 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
