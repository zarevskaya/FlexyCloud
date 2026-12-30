export type PreviewKind = 'image' | 'video' | 'audio' | 'pdf' | 'text' | null;

const SAFE_IMAGE_MIMES = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
  'image/avif',
]);
const SAFE_VIDEO_MIMES = new Set(['video/mp4', 'video/webm', 'video/ogg']);
const SAFE_AUDIO_MIMES = new Set([
  'audio/mpeg',
  'audio/mp4',
  'audio/ogg',
  'audio/wav',
  'audio/x-wav',
  'audio/webm',
  'audio/flac',
  'audio/aac',
]);
const TEXT_EXTS = new Set([
  '.txt', '.md', '.markdown', '.csv', '.tsv', '.json', '.yaml', '.yml', '.toml',
  '.ini', '.conf', '.env', '.log', '.go', '.ts', '.tsx', '.js', '.jsx', '.mjs',
  '.cjs', '.py', '.rs', '.sh', '.bash', '.zsh', '.sql', '.css', '.scss', '.c',
  '.h', '.cpp', '.java', '.php', '.rb', '.dockerfile', '.gitignore',
]);

const THUMB_MIMES = new Set(['image/jpeg', 'image/png', 'image/gif', 'image/webp']);

export function hasThumbnail(file: { mimeType: string }): boolean {
  return THUMB_MIMES.has((file.mimeType || '').toLowerCase());
}

const EDITABLE_EXTRA_EXTS = new Set(['.html', '.htm', '.xml', '.svg']);
export const MAX_EDITABLE_BYTES = 2 * 1024 * 1024;

export function isEditableText(file: { name: string; mimeType: string; size?: number }): boolean {
  if (file.size !== undefined && file.size > MAX_EDITABLE_BYTES) return false;
  const mime = (file.mimeType || '').toLowerCase();
  const dot = file.name.lastIndexOf('.');
  const ext = dot >= 0 ? file.name.slice(dot).toLowerCase() : '';
  return (
    mime.startsWith('text/') ||
    mime === 'application/json' ||
    mime === 'application/xml' ||
    TEXT_EXTS.has(ext) ||
    EDITABLE_EXTRA_EXTS.has(ext)
  );
}

export function getPreviewKind(file: { name: string; mimeType: string }): PreviewKind {
  const mime = (file.mimeType || '').toLowerCase();
  const dot = file.name.lastIndexOf('.');
  const ext = dot >= 0 ? file.name.slice(dot).toLowerCase() : '';

  if (
    mime === 'text/html' ||
    mime === 'application/xhtml+xml' ||
    mime === 'image/svg+xml' ||
    ext === '.html' ||
    ext === '.htm' ||
    ext === '.svg'
  ) {
    return null;
  }
  if (SAFE_IMAGE_MIMES.has(mime)) return 'image';
  if (SAFE_VIDEO_MIMES.has(mime)) return 'video';
  if (SAFE_AUDIO_MIMES.has(mime)) return 'audio';
  if (mime === 'application/pdf' || (ext === '.pdf' && (mime === '' || mime === 'application/octet-stream'))) return 'pdf';
  if (
    mime === 'text/plain' ||
    mime === 'text/markdown' ||
    mime === 'text/csv' ||
    mime === 'application/json' ||
    TEXT_EXTS.has(ext)
  ) {
    return 'text';
  }
  return null;
}
