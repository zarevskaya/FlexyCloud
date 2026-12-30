import { KeyboardEvent as ReactKeyboardEvent, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Bold,
  Check,
  CheckSquare,
  Code,
  Columns2,
  Eye,
  FilePenLine,
  Heading2,
  Italic,
  List as ListIcon,
  Save,
  X,
} from 'lucide-react';
import { api, ApiError, FileRecord } from '../api/client';
import { formatBytes } from '../utils/format';

interface TextEditorModalProps {
  /** null = création d'un nouveau fichier dans folderId */
  file: FileRecord | null;
  folderId: string | null;
  onSaved: (record: FileRecord, created: boolean) => void;
  onClose: () => void;
}

type EditorPane = 'write' | 'split' | 'preview';

function isMarkdownName(name: string): boolean {
  const low = name.trim().toLowerCase();
  return low.endsWith('.md') || low.endsWith('.markdown') || !low.includes('.');
}

/* ---------- Mini moteur Markdown 100% React pur (zéro dangerouslySetInnerHTML) ---------- */

function renderInline(text: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const tokenRe = /(`[^`]+`|\*\*[^*]+\*\*|~~[^~]+~~|\*[^*]+\*|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\))/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let key = 0;

  while ((m = tokenRe.exec(text)) !== null) {
    if (m.index > last) {
      nodes.push(text.slice(last, m.index));
    }
    const tok = m[0];
    if (tok.startsWith('`')) {
      nodes.push(
        <code
          key={key++}
          className="rounded bg-slate-800/90 px-1.5 py-0.5 font-mono text-[12px] text-sky-300"
        >
          {tok.slice(1, -1)}
        </code>,
      );
    } else if (tok.startsWith('**')) {
      nodes.push(
        <strong key={key++} className="font-semibold text-white">
          {tok.slice(2, -2)}
        </strong>,
      );
    } else if (tok.startsWith('~~')) {
      nodes.push(
        <del key={key++} className="text-slate-500 line-through">
          {tok.slice(2, -2)}
        </del>,
      );
    } else if (tok.startsWith('*')) {
      nodes.push(
        <em key={key++} className="italic text-slate-200">
          {tok.slice(1, -1)}
        </em>,
      );
    } else if (m[2] && m[3]) {
      nodes.push(
        <a
          key={key++}
          href={m[3]}
          target="_blank"
          rel="noopener noreferrer"
          className="text-sky-400 underline decoration-sky-400/50 hover:text-sky-300"
        >
          {m[2]}
        </a>,
      );
    }
    last = m.index + tok.length;
  }
  if (last < text.length) {
    nodes.push(text.slice(last));
  }
  return nodes;
}

function MarkdownPreview({
  content,
  onToggleTask,
}: {
  content: string;
  onToggleTask: (lineIndex: number) => void;
}) {
  const lines = content.split('\n');
  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Bloc de code clôturé ```
    if (line.trimStart().startsWith('```')) {
      const codeLines: string[] = [];
      const startIdx = i;
      i++;
      while (i < lines.length && !lines[i].trimStart().startsWith('```')) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++;
      blocks.push(
        <pre
          key={`code-${startIdx}`}
          className="my-3 overflow-x-auto rounded-xl border border-slate-800 bg-slate-950/90 p-3.5 font-mono text-xs leading-relaxed text-slate-200"
        >
          <code>{codeLines.join('\n')}</code>
        </pre>,
      );
      continue;
    }

    if (line.trim() === '') {
      i++;
      continue;
    }

    if (/^---+$/.test(line.trim()) || /^\*\*\*+$/.test(line.trim())) {
      blocks.push(<hr key={`hr-${i}`} className="my-4 border-slate-800" />);
      i++;
      continue;
    }

    const hMatch = line.match(/^(#{1,3})\s+(.*)$/);
    if (hMatch) {
      const level = hMatch[1].length;
      const cls =
        level === 1
          ? 'mt-4 mb-2 border-b border-slate-800 pb-1.5 text-xl font-bold text-white'
          : level === 2
            ? 'mt-4 mb-2 text-base font-semibold text-white'
            : 'mt-3 mb-1.5 text-sm font-semibold text-slate-100';
      blocks.push(
        <div key={`h-${i}`} className={cls}>
          {renderInline(hMatch[2])}
        </div>,
      );
      i++;
      continue;
    }

    if (line.startsWith('> ')) {
      blocks.push(
        <blockquote
          key={`q-${i}`}
          className="my-2 border-l-2 border-sky-500/60 bg-sky-500/5 py-1.5 pl-3 text-xs italic text-slate-300"
        >
          {renderInline(line.slice(2))}
        </blockquote>,
      );
      i++;
      continue;
    }

    // Liste à puces ou cases à cocher
    if (/^\s*[-*]\s+/.test(line)) {
      const listItems: ReactNode[] = [];
      const startIdx = i;
      while (i < lines.length && /^\s*[-*]\s+/.test(lines[i])) {
        const idx = i;
        const cur = lines[i];
        const taskMatch = cur.match(/^\s*[-*]\s+\[([ xX])\]\s*(.*)$/);
        if (taskMatch) {
          const checked = taskMatch[1].toLowerCase() === 'x';
          listItems.push(
            <li key={`li-${idx}`} className="flex items-start gap-2">
              <input
                type="checkbox"
                checked={checked}
                onChange={() => onToggleTask(idx)}
                className="mt-1 h-3.5 w-3.5 cursor-pointer rounded accent-sky-500"
              />
              <span className={checked ? 'text-slate-500 line-through' : 'text-slate-200'}>
                {renderInline(taskMatch[2])}
              </span>
            </li>,
          );
        } else {
          const text = cur.replace(/^\s*[-*]\s+/, '');
          listItems.push(
            <li key={`li-${idx}`} className="flex items-start gap-2 text-slate-200">
              <span className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-sky-400" />
              <span>{renderInline(text)}</span>
            </li>,
          );
        }
        i++;
      }
      blocks.push(
        <ul key={`ul-${startIdx}`} className="my-2 space-y-1.5 text-sm">
          {listItems}
        </ul>,
      );
      continue;
    }

    // Liste numérotée (1. 2. 3.)
    if (/^\s*\d+\.\s+/.test(line)) {
      const olItems: ReactNode[] = [];
      const startIdx = i;
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        const idx = i;
        const text = lines[i].replace(/^\s*\d+\.\s+/, '');
        olItems.push(
          <li key={`oli-${idx}`} className="text-slate-200">
            {renderInline(text)}
          </li>,
        );
        i++;
      }
      blocks.push(
        <ol key={`ol-${startIdx}`} className="my-2 list-decimal space-y-1 pl-5 text-sm">
          {olItems}
        </ol>,
      );
      continue;
    }

    // Tableau Markdown (| Col 1 | Col 2 |)
    if (line.trim().startsWith('|') && i + 1 < lines.length && /^\|?[\s:-]+\|/.test(lines[i + 1].trim())) {
      const parseRow = (row: string) =>
        row
          .trim()
          .replace(/^\|/, '')
          .replace(/\|$/, '')
          .split('|')
          .map((c) => c.trim());
      const headers = parseRow(line);
      const startIdx = i;
      i += 2; // saute l'en-tête et le séparateur
      const bodyRows: string[][] = [];
      while (i < lines.length && lines[i].trim().startsWith('|')) {
        bodyRows.push(parseRow(lines[i]));
        i++;
      }
      blocks.push(
        <div key={`tbl-${startIdx}`} className="my-3 overflow-x-auto rounded-xl border border-slate-800">
          <table className="w-full border-collapse text-left text-xs">
            <thead className="bg-slate-900/80 text-slate-300">
              <tr>
                {headers.map((h, ci) => (
                  <th key={ci} className="border-b border-slate-800 px-3 py-2 font-semibold">
                    {renderInline(h)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {bodyRows.map((r, ri) => (
                <tr key={ri} className="hover:bg-slate-900/40">
                  {r.map((cell, ci) => (
                    <td key={ci} className="px-3 py-2 text-slate-200">
                      {renderInline(cell)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      continue;
    }

    blocks.push(
      <p key={`p-${i}`} className="my-2 text-sm leading-relaxed text-slate-200">
        {renderInline(line)}
      </p>,
    );
    i++;
  }

  if (blocks.length === 0) {
    return <p className="text-xs italic text-slate-500">Aucun contenu à prévisualiser.</p>;
  }
  return <div className="space-y-1">{blocks}</div>;
}

export function TextEditorModal({ file, folderId, onSaved, onClose }: TextEditorModalProps) {
  const [activeFile, setActiveFile] = useState<FileRecord | null>(file);
  const [fileName, setFileName] = useState<string>(file ? file.name : 'note.md');
  const [content, setContent] = useState<string>('');
  const [savedContent, setSavedContent] = useState<string>('');
  const [loading, setLoading] = useState<boolean>(file !== null);
  const [saving, setSaving] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);
  const [justSaved, setJustSaved] = useState<boolean>(false);

  const isMd = isMarkdownName(activeFile ? activeFile.name : fileName);
  const [pane, setPane] = useState<EditorPane>(() => (isMd ? 'split' : 'write'));

  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const dirty = activeFile === null ? content.length > 0 : content !== savedContent;

  const fileId = file?.id ?? null;

  useEffect(() => {
    if (!fileId) {
      setLoading(false);
      return;
    }
    let mounted = true;
    setLoading(true);
    setError(null);
    api
      .fetchTextContent(fileId)
      .then((txt) => {
        if (!mounted) return;
        setContent(txt);
        setSavedContent(txt);
      })
      .catch((err) => {
        if (mounted) {
          setError(err instanceof ApiError ? err.message : 'Chargement du fichier impossible.');
        }
      })
      .finally(() => {
        if (mounted) setLoading(false);
      });
    return () => {
      mounted = false;
    };
  }, [fileId]);

  const handleSave = useCallback(async () => {
    if (saving || loading) return;
    setError(null);
    setSaving(true);
    try {
      if (activeFile === null) {
        const trimmedName = fileName.trim();
        if (!trimmedName) {
          setError('Indiquez un nom de fichier.');
          setSaving(false);
          return;
        }
        const rec = await api.createTextFile(folderId, trimmedName, content);
        setActiveFile(rec);
        setFileName(rec.name);
        setSavedContent(content);
        setJustSaved(true);
        window.setTimeout(() => setJustSaved(false), 1800);
        onSaved(rec, true);
      } else {
        const rec = await api.updateFileContent(activeFile.id, content);
        setActiveFile(rec);
        setSavedContent(content);
        setJustSaved(true);
        window.setTimeout(() => setJustSaved(false), 1800);
        onSaved(rec, false);
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Enregistrement impossible.');
    } finally {
      setSaving(false);
    }
  }, [activeFile, content, fileName, folderId, loading, onSaved, saving]);

  const requestClose = useCallback(() => {
    if (dirty && !window.confirm('Vous avez des modifications non enregistrées. Fermer quand même ?')) {
      return;
    }
    onClose();
  }, [dirty, onClose]);

  // Raccourcis clavier Ctrl+S / Cmd+S et Échap
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault();
        void handleSave();
      } else if (e.key === 'Escape') {
        e.preventDefault();
        requestClose();
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [handleSave, requestClose]);

  function handleTextareaKeyDown(e: ReactKeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Tab') {
      e.preventDefault();
      const el = e.currentTarget;
      const start = el.selectionStart;
      const end = el.selectionEnd;
      const next = content.slice(0, start) + '  ' + content.slice(end);
      setContent(next);
      window.requestAnimationFrame(() => {
        el.selectionStart = el.selectionEnd = start + 2;
      });
    }
  }

  function insertSnippet(before: string, after = '', placeholder = '') {
    const el = textareaRef.current;
    if (!el) {
      setContent((prev) => prev + before + placeholder + after);
      return;
    }
    const start = el.selectionStart;
    const end = el.selectionEnd;
    const selected = content.slice(start, end) || placeholder;
    const next = content.slice(0, start) + before + selected + after + content.slice(end);
    setContent(next);
    window.requestAnimationFrame(() => {
      el.focus();
      const pos = start + before.length;
      el.selectionStart = pos;
      el.selectionEnd = pos + selected.length;
    });
  }

  function toggleTaskAtLine(lineIdx: number) {
    const lines = content.split('\n');
    if (!lines[lineIdx]) return;
    if (/^\s*[-*]\s+\[ \]/.test(lines[lineIdx])) {
      lines[lineIdx] = lines[lineIdx].replace(/\[ \]/, '[x]');
    } else if (/^\s*[-*]\s+\[[xX]\]/.test(lines[lineIdx])) {
      lines[lineIdx] = lines[lineIdx].replace(/\[[xX]\]/, '[ ]');
    }
    setContent(lines.join('\n'));
  }

  const stats = useMemo(() => {
    const lines = content ? content.split('\n').length : 0;
    const words = content.trim() ? content.trim().split(/\s+/).length : 0;
    const bytes = new TextEncoder().encode(content).length;
    return { lines, words, bytes };
  }, [content]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-2 backdrop-blur-sm sm:p-5"
      onClick={(e) => {
        if (e.target === e.currentTarget) requestClose();
      }}
    >
      <div className="cloud-panel cloud-modal-in flex h-[90vh] w-full max-w-6xl flex-col overflow-hidden rounded-2xl border shadow-2xl">
        {/* Barre supérieure */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-800/80 px-4 py-3 sm:px-5">
          <div className="flex min-w-0 flex-1 items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
              <FilePenLine className="h-4 w-4" />
            </div>
            {activeFile === null ? (
              <input
                type="text"
                autoFocus
                value={fileName}
                onChange={(e) => setFileName(e.target.value)}
                placeholder="nom-de-la-note.md"
                className="w-full max-w-xs rounded-lg border border-slate-700 bg-slate-950/80 px-2.5 py-1 text-sm font-medium text-white focus:border-sky-500 focus:outline-none"
              />
            ) : (
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate text-sm font-semibold text-white">
                    {activeFile.name}
                  </span>
                  {dirty && (
                    <span className="h-2 w-2 shrink-0 rounded-full bg-amber-400" title="Modifications non enregistrées" />
                  )}
                </div>
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {/* Bascule Écrire / Côte à côte / Aperçu (Markdown) */}
            {isMd && (
              <div className="flex items-center rounded-xl border border-slate-800 bg-slate-950/60 p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setPane('write')}
                  className={`flex items-center gap-1 rounded-lg px-2 py-1 transition ${
                    pane === 'write' ? 'bg-slate-800 font-medium text-white' : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <FilePenLine className="h-3 w-3" />
                  <span className="hidden sm:inline">Écrire</span>
                </button>
                <button
                  type="button"
                  onClick={() => setPane('split')}
                  className={`hidden items-center gap-1 rounded-lg px-2 py-1 transition md:flex ${
                    pane === 'split' ? 'bg-slate-800 font-medium text-white' : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <Columns2 className="h-3 w-3" />
                  <span>Côte à côte</span>
                </button>
                <button
                  type="button"
                  onClick={() => setPane('preview')}
                  className={`flex items-center gap-1 rounded-lg px-2 py-1 transition ${
                    pane === 'preview' ? 'bg-slate-800 font-medium text-white' : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <Eye className="h-3 w-3" />
                  <span className="hidden sm:inline">Aperçu</span>
                </button>
              </div>
            )}

            <button
              type="button"
              disabled={saving || loading}
              onClick={() => void handleSave()}
              className="flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-60"
            >
              {justSaved ? <Check className="h-3.5 w-3.5" /> : <Save className="h-3.5 w-3.5" />}
              <span>{saving ? 'Enregistrement…' : justSaved ? 'Enregistré' : 'Enregistrer'}</span>
            </button>

            <button
              type="button"
              onClick={requestClose}
              title="Fermer (Échap)"
              className="rounded-xl border border-slate-800 bg-slate-900/70 p-2 text-slate-300 transition hover:bg-slate-800 hover:text-white"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Barre de mise en forme rapide (Markdown en mode édition) */}
        {isMd && pane !== 'preview' && (
          <div className="flex flex-wrap items-center gap-1 border-b border-slate-800/60 bg-slate-950/35 px-4 py-1.5 text-slate-400">
            <button
              type="button"
              title="Titre"
              onClick={() => insertSnippet('## ', '', 'Titre')}
              className="rounded-lg p-1.5 hover:bg-slate-800 hover:text-white"
            >
              <Heading2 className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              title="Gras"
              onClick={() => insertSnippet('**', '**', 'texte')}
              className="rounded-lg p-1.5 hover:bg-slate-800 hover:text-white"
            >
              <Bold className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              title="Italique"
              onClick={() => insertSnippet('*', '*', 'texte')}
              className="rounded-lg p-1.5 hover:bg-slate-800 hover:text-white"
            >
              <Italic className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              title="Liste"
              onClick={() => insertSnippet('- ', '', 'élément')}
              className="rounded-lg p-1.5 hover:bg-slate-800 hover:text-white"
            >
              <ListIcon className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              title="Case à cocher"
              onClick={() => insertSnippet('- [ ] ', '', 'tâche')}
              className="rounded-lg p-1.5 hover:bg-slate-800 hover:text-white"
            >
              <CheckSquare className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              title="Code"
              onClick={() => insertSnippet('`', '`', 'code')}
              className="rounded-lg p-1.5 hover:bg-slate-800 hover:text-white"
            >
              <Code className="h-3.5 w-3.5" />
            </button>
          </div>
        )}

        {error && (
          <div className="border-b border-rose-500/30 bg-rose-500/10 px-4 py-2 text-xs text-rose-200">
            {error}
          </div>
        )}

        {/* Zone d'édition / aperçu */}
        <div className="flex min-h-0 flex-1 overflow-hidden">
          {loading ? (
            <div className="flex flex-1 items-center justify-center text-sm text-slate-400">
              Chargement du fichier…
            </div>
          ) : (
            <>
              {(pane === 'write' || pane === 'split' || !isMd) && (
                <textarea
                  ref={textareaRef}
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  onKeyDown={handleTextareaKeyDown}
                  spellCheck={isMd}
                  placeholder={
                    isMd
                      ? '# Ma note\n\nÉcrivez en Markdown…\n- [ ] Première tâche'
                      : 'Saisissez votre texte…'
                  }
                  className={`h-full resize-none bg-transparent p-5 font-mono text-xs leading-relaxed text-slate-100 placeholder-slate-500 focus:outline-none ${
                    isMd && pane === 'split' ? 'w-1/2 border-r border-slate-800/80' : 'w-full'
                  }`}
                />
              )}

              {isMd && (pane === 'preview' || pane === 'split') && (
                <div
                  className={`h-full overflow-auto bg-slate-950/30 p-5 ${
                    pane === 'split' ? 'w-1/2' : 'w-full'
                  }`}
                >
                  <MarkdownPreview content={content} onToggleTask={toggleTaskAtLine} />
                </div>
              )}
            </>
          )}
        </div>

        {/* Pied de statut */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-800/80 bg-slate-950/40 px-4 py-2 text-[11px] text-slate-500">
          <div className="flex items-center gap-3">
            <span>{stats.lines} ligne{stats.lines > 1 ? 's' : ''}</span>
            <span>·</span>
            <span>{stats.words} mot{stats.words > 1 ? 's' : ''}</span>
            <span>·</span>
            <span>{formatBytes(stats.bytes)}</span>
          </div>
          <div className="flex items-center gap-3">
            <span className={dirty ? 'text-amber-400' : 'text-emerald-400'}>
              {dirty ? 'Modifications non enregistrées' : 'À jour'}
            </span>
            <span className="hidden sm:inline">Ctrl+S pour enregistrer</span>
          </div>
        </div>
      </div>
    </div>
  );
}
