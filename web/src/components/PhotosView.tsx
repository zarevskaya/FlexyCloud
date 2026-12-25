import { useCallback, useEffect, useMemo, useState } from 'react';
import { Film, Image as ImageIcon, Images, Play, RefreshCw } from 'lucide-react';
import { api, FileRecord, PhotoItem } from '../api/client';
import { formatBytes } from '../utils/format';

interface PhotosViewProps {
  onPreview: (file: FileRecord, gallery: FileRecord[]) => void;
  onApiError: (err: unknown, fallback: string) => void;
}

const MONTH_FORMAT = new Intl.DateTimeFormat('fr-FR', {
  month: 'long',
  year: 'numeric',
});

const DAY_FORMAT = new Intl.DateTimeFormat('fr-FR', {
  day: '2-digit',
  month: 'short',
  year: 'numeric',
});

function monthKey(ts: number): string {
  const d = new Date(ts * 1000);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

function monthLabel(ts: number): string {
  const raw = MONTH_FORMAT.format(new Date(ts * 1000));
  return raw.charAt(0).toUpperCase() + raw.slice(1);
}

export function PhotosView({ onPreview, onApiError }: PhotosViewProps) {
  const [kind, setKind] = useState<'' | 'image' | 'video'>('');
  const [items, setItems] = useState<PhotoItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);

  const load = useCallback(
    async (offset = 0, append = false) => {
      if (append) setLoadingMore(true);
      else setLoading(true);
      try {
        const res = await api.listPhotos(kind, 180, offset);
        setTotal(res.total);
        setItems((prev) => (append ? [...prev, ...res.items] : res.items));
      } catch (err) {
        onApiError(err, 'Chargement de la galerie impossible.');
      } finally {
        setLoading(false);
        setLoadingMore(false);
      }
    },
    [kind, onApiError],
  );

  useEffect(() => {
    void load(0, false);
  }, [load]);

  const groups = useMemo(() => {
    const map = new Map<string, { label: string; items: PhotoItem[] }>();
    for (const item of items) {
      const ts = item.takenAt || item.createdAt;
      const key = monthKey(ts);
      const existing = map.get(key);
      if (existing) {
        existing.items.push(item);
      } else {
        map.set(key, { label: monthLabel(ts), items: [item] });
      }
    }
    return Array.from(map.entries()).map(([key, g]) => ({ key, ...g }));
  }, [items]);

  const hasMore = items.length < total;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-semibold text-white">
            <Images className="h-5 w-5 text-sky-400" />
            Photos &amp; vidéos
          </h1>
          <p className="text-xs text-slate-400">
            Galerie chronologique par date de prise de vue (EXIF) · {total} média{total > 1 ? 's' : ''}
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="flex items-center rounded-xl border border-slate-700/70 bg-slate-950/60 p-0.5 text-xs">
            {(
              [
                ['', 'Tout', Images],
                ['image', 'Photos', ImageIcon],
                ['video', 'Vidéos', Film],
              ] as const
            ).map(([val, label, Icon]) => (
              <button
                key={val || 'all'}
                type="button"
                onClick={() => setKind(val)}
                className={`inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] font-medium transition ${
                  kind === val
                    ? 'bg-sky-500/20 text-sky-300'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                <Icon className="h-3.5 w-3.5" />
                <span>{label}</span>
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={() => void load(0, false)}
            title="Actualiser"
            className="rounded-xl border border-slate-700/70 bg-slate-950/60 p-2 text-slate-400 transition hover:bg-slate-800 hover:text-white"
          >
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {loading ? (
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
          {Array.from({ length: 12 }).map((_, i) => (
            <div
              key={i}
              className="aspect-square animate-pulse rounded-xl border border-slate-800/70 bg-slate-900/60"
            />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="cloud-panel flex flex-col items-center justify-center gap-3 rounded-2xl border px-6 py-16 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-sky-500/10 text-sky-400">
            <Images className="h-6 w-6" />
          </div>
          <div className="text-sm font-medium text-white">Aucun média trouvé</div>
          <p className="max-w-md text-xs text-slate-400">
            Importez des photos ou des vidéos dans vos dossiers : elles apparaîtront automatiquement ici, classées par mois.
          </p>
        </div>
      ) : (
        <div className="space-y-6">
          {groups.map((g) => (
            <section key={g.key} className="space-y-2.5">
              <div className="flex items-baseline justify-between border-b border-slate-800/70 pb-1.5">
                <h2 className="text-sm font-semibold text-white">{g.label}</h2>
                <span className="text-[11px] text-slate-500">
                  {g.items.length} élément{g.items.length > 1 ? 's' : ''}
                </span>
              </div>

              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
                {g.items.map((item) => {
                  const isVideo = item.mediaKind === 'video';
                  const ts = item.takenAt || item.createdAt;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => onPreview(item, items)}
                      title={`${item.name} · ${DAY_FORMAT.format(new Date(ts * 1000))} · ${formatBytes(item.size)}`}
                      className="group relative aspect-square overflow-hidden rounded-xl border border-slate-800/80 bg-slate-950/70 text-left transition hover:border-sky-500/50 focus:outline-none focus:ring-2 focus:ring-sky-500/50"
                    >
                      {isVideo ? (
                        <div className="flex h-full w-full flex-col items-center justify-center gap-2 bg-gradient-to-br from-slate-900 via-slate-950 to-violet-950/40 text-violet-300">
                          <div className="flex h-11 w-11 items-center justify-center rounded-full bg-violet-500/20 ring-1 ring-violet-400/30 transition group-hover:scale-110">
                            <Play className="h-5 w-5 fill-current" />
                          </div>
                          <span className="max-w-[85%] truncate px-2 text-[10px] text-slate-300">
                            {item.name}
                          </span>
                        </div>
                      ) : (
                        <img
                          src={api.thumbUrl(item.id)}
                          alt={item.name}
                          loading="lazy"
                          className="h-full w-full object-cover transition duration-300 group-hover:scale-105"
                        />
                      )}

                      <div className="pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-slate-950/90 via-slate-950/40 to-transparent px-2 pb-1.5 pt-5 opacity-0 transition group-hover:opacity-100">
                        <div className="truncate text-[10px] font-medium text-white">
                          {item.name}
                        </div>
                        <div className="text-[9px] text-slate-300">
                          {DAY_FORMAT.format(new Date(ts * 1000))}
                        </div>
                      </div>

                      {isVideo && (
                        <span className="pointer-events-none absolute right-1.5 top-1.5 rounded-md bg-slate-950/80 px-1.5 py-0.5 text-[9px] font-semibold text-violet-300">
                          VIDÉO
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            </section>
          ))}

          {hasMore && (
            <div className="flex justify-center pt-2">
              <button
                type="button"
                disabled={loadingMore}
                onClick={() => void load(items.length, true)}
                className="rounded-xl border border-slate-700 bg-slate-900/80 px-4 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800 disabled:opacity-50"
              >
                {loadingMore
                  ? 'Chargement…'
                  : `Charger plus (${items.length} / ${total})`}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
