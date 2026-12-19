import {
  File as FileIcon,
  FileArchive,
  FileAudio,
  FileCode,
  FileImage,
  FileText,
  FileVideo,
} from 'lucide-react';

export function fileIconVisual(mimeType: string) {
  if (mimeType.startsWith('image/')) {
    return { Icon: FileImage, color: 'text-emerald-400', bg: 'bg-emerald-500/12' };
  }
  if (mimeType.startsWith('video/')) {
    return { Icon: FileVideo, color: 'text-violet-400', bg: 'bg-violet-500/12' };
  }
  if (mimeType.startsWith('audio/')) {
    return { Icon: FileAudio, color: 'text-amber-400', bg: 'bg-amber-500/12' };
  }
  if (
    mimeType.includes('zip') ||
    mimeType.includes('tar') ||
    mimeType.includes('gzip') ||
    mimeType.includes('7z')
  ) {
    return { Icon: FileArchive, color: 'text-orange-400', bg: 'bg-orange-500/12' };
  }
  if (
    mimeType.startsWith('text/') ||
    mimeType === 'application/pdf' ||
    mimeType.includes('document')
  ) {
    return { Icon: FileText, color: 'text-sky-400', bg: 'bg-sky-500/12' };
  }
  if (mimeType.includes('json') || mimeType.includes('javascript') || mimeType.includes('xml')) {
    return { Icon: FileCode, color: 'text-cyan-400', bg: 'bg-cyan-500/12' };
  }
  return { Icon: FileIcon, color: 'text-slate-400', bg: 'bg-slate-500/12' };
}

export function FileIconBadge({
  mimeType,
  size = 'sm',
}: {
  mimeType: string;
  size?: 'sm' | 'lg';
}) {
  const { Icon, color, bg } = fileIconVisual(mimeType);
  if (size === 'lg') {
    return (
      <div className={`flex h-16 w-16 items-center justify-center rounded-2xl ${bg}`}>
        <Icon className={`h-8 w-8 ${color}`} />
      </div>
    );
  }
  return (
    <div className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${bg}`}>
      <Icon className={`h-4 w-4 ${color}`} />
    </div>
  );
}
