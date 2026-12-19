export interface UploadEntry {
  file: File;
  relDirs: string[]; // ex. ["Vacances", "2026"] (vide si fichier déposé à plat)
}

const IGNORED_NAMES = new Set(['.DS_Store', 'Thumbs.db', 'desktop.ini']);

interface FSEntry {
  isFile: boolean;
  isDirectory: boolean;
  name: string;
}

interface FSFileEntry extends FSEntry {
  file: (success: (file: File) => void, error?: (err: DOMException) => void) => void;
}

interface FSDirReader {
  readEntries: (success: (entries: FSEntry[]) => void, error?: (err: DOMException) => void) => void;
}

interface FSDirEntry extends FSEntry {
  createReader: () => FSDirReader;
}

function readAllDirEntries(dir: FSDirEntry): Promise<FSEntry[]> {
  return new Promise((resolve) => {
    const reader = dir.createReader();
    const acc: FSEntry[] = [];
    function next() {
      reader.readEntries(
        (batch) => {
          if (batch.length === 0) {
            resolve(acc);
          } else {
            acc.push(...batch);
            next();
          }
        },
        () => resolve(acc),
      );
    }
    next();
  });
}

async function walkEntry(entry: FSEntry, dirPath: string[], out: UploadEntry[]): Promise<void> {
  if (entry.isFile) {
    if (IGNORED_NAMES.has(entry.name)) return;
    await new Promise<void>((resolve) => {
      (entry as FSFileEntry).file(
        (f) => {
          out.push({ file: f, relDirs: dirPath });
          resolve();
        },
        () => resolve(),
      );
    });
    return;
  }
  if (entry.isDirectory) {
    const children = await readAllDirEntries(entry as FSDirEntry);
    const nextPath = [...dirPath, entry.name];
    for (const child of children) {
      await walkEntry(child, nextPath, out);
    }
  }
}

/**
 * Parcourt les fichiers ET dossiers glissés-déposés depuis l'explorateur système.
 */
export async function collectDroppedEntries(dt: DataTransfer): Promise<UploadEntry[]> {
  const out: UploadEntry[] = [];
  const items = dt.items ? Array.from(dt.items) : [];
  const entries: FSEntry[] = [];

  for (const item of items) {
    if (item.kind !== 'file') continue;
    const withEntry = item as DataTransferItem & { webkitGetAsEntry?: () => FSEntry | null };
    if (typeof withEntry.webkitGetAsEntry === 'function') {
      const e = withEntry.webkitGetAsEntry();
      if (e) entries.push(e);
    }
  }

  if (entries.length > 0) {
    for (const e of entries) {
      await walkEntry(e, [], out);
    }
    return out;
  }

  // Repli navigateur sans webkitGetAsEntry
  for (const f of Array.from(dt.files ?? [])) {
    if (!IGNORED_NAMES.has(f.name)) {
      out.push({ file: f, relDirs: [] });
    }
  }
  return out;
}

/**
 * Parse un FileList issu d'un <input type="file" webkitdirectory multiple />.
 */
export function collectInputFolderEntries(list: FileList): UploadEntry[] {
  const out: UploadEntry[] = [];
  for (const file of Array.from(list)) {
    if (IGNORED_NAMES.has(file.name)) continue;
    const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || '';
    const parts = rel.split('/').filter(Boolean);
    const relDirs = parts.length > 1 ? parts.slice(0, -1) : [];
    out.push({ file, relDirs });
  }
  return out;
}
