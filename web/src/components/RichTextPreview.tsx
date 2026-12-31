import { Fragment, ReactNode, useMemo, useState } from 'react';
import { Search } from 'lucide-react';

const MAX_CSV_ROWS = 500;

function isSafeHttpUrl(raw: string): boolean {
  const trimmed = raw.trim();
  return trimmed.startsWith('https://') || trimmed.startsWith('http://');
}

function renderInline(text: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const tokenRe = /(`[^`]+`|\*\*[^*]+\*\*|~~[^~]+~~|\*[^*]+\*|\[[^\]]+\]\([^)]+\))/g;
  let lastIdx = 0;
  let match: RegExpExecArray | null;
  let key = 0;

  while ((match = tokenRe.exec(text)) !== null) {
    if (match.index > lastIdx) {
      nodes.push(text.slice(lastIdx, match.index));
    }
    const tok = match[0];
    if (tok.startsWith('`') && tok.endsWith('`')) {
      nodes.push(
        <code
          key={key++}
          className="rounded bg-slate-800/90 px-1.5 py-0.5 font-mono text-[11px] text-sky-300"
        >
          {tok.slice(1, -1)}
        </code>,
      );
    } else if (tok.startsWith('**') && tok.endsWith('**')) {
      nodes.push(
        <strong key={key++} className="font-semibold text-white">
          {tok.slice(2, -2)}
        </strong>,
      );
    } else if (tok.startsWith('~~') && tok.endsWith('~~')) {
      nodes.push(
        <del key={key++} className="text-slate-400">
          {tok.slice(2, -2)}
        </del>,
      );
    } else if (tok.startsWith('*') && tok.endsWith('*')) {
      nodes.push(
        <em key={key++} className="italic text-slate-200">
          {tok.slice(1, -1)}
        </em>,
      );
    } else if (tok.startsWith('[')) {
      const sep = tok.indexOf('](');
      const label = tok.slice(1, sep);
      const href = tok.slice(sep + 2, -1);
      if (isSafeHttpUrl(href)) {
        nodes.push(
          <a
            key={key++}
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            className="text-sky-400 underline decoration-sky-400/50 underline-offset-2 hover:text-sky-300"
          >
            {label}
          </a>,
        );
      } else {
        nodes.push(label);
      }
    }
    lastIdx = match.index + tok.length;
  }

  if (lastIdx < text.length) {
    nodes.push(text.slice(lastIdx));
  }
  return nodes;
}

function splitMdRow(line: string): string[] {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => c.trim());
}

function isMdTableSep(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed.includes('-')) return false;
  return /^\|?(\s*:?-{3,}:?\s*\|)+\s*:?-{3,}:?\s*\|?$/.test(trimmed);
}

export function MarkdownPreview({ content }: { content: string }) {
  const blocks = useMemo(() => {
    const lines = content.replace(/\r\n/g, '\n').split('\n');
    const out: ReactNode[] = [];
    let i = 0;
    let key = 0;

    while (i < lines.length) {
      const line = lines[i];

      if (!line.trim()) {
        i++;
        continue;
      }

      // Fenced code block
      if (line.trim().startsWith('```')) {
        const lang = line.trim().slice(3).trim();
        const codeLines: string[] = [];
        i++;
        while (i < lines.length && !lines[i].trim().startsWith('```')) {
          codeLines.push(lines[i]);
          i++;
        }
        if (i < lines.length) i++;
        out.push(
          <div key={key++} className="my-3 overflow-hidden rounded-xl border border-slate-800 bg-slate-950/90">
            {lang && (
              <div className="border-b border-slate-800/80 px-3 py-1 font-mono text-[10px] uppercase tracking-wider text-slate-400">
                {lang}
              </div>
            )}
            <pre className="overflow-x-auto p-3.5 font-mono text-xs leading-relaxed text-slate-200">
              {codeLines.join('\n')}
            </pre>
          </div>,
        );
        continue;
      }

      // Horizontal rule
      if (/^(\s*[-*_]\s*){3,}$/.test(line)) {
        out.push(<hr key={key++} className="my-4 border-slate-800" />);
        i++;
        continue;
      }

      // Heading
      const heading = /^(#{1,4})\s+(.+)$/.exec(line);
      if (heading) {
        const level = heading[1].length;
        const cls =
          level === 1
            ? 'mt-5 mb-2 border-b border-slate-800 pb-1.5 text-xl font-bold text-white'
            : level === 2
              ? 'mt-4 mb-2 text-lg font-semibold text-white'
              : level === 3
                ? 'mt-3 mb-1.5 text-base font-semibold text-slate-100'
                : 'mt-3 mb-1 text-sm font-semibold text-slate-200';
        out.push(
          <div key={key++} className={cls}>
            {renderInline(heading[2])}
          </div>,
        );
        i++;
        continue;
      }

      // Blockquote
      if (line.trim().startsWith('>')) {
        const quoteLines: string[] = [];
        while (i < lines.length && lines[i].trim().startsWith('>')) {
          quoteLines.push(lines[i].trim().replace(/^>\s?/, ''));
          i++;
        }
        out.push(
          <blockquote
            key={key++}
            className="my-3 border-l-2 border-sky-500/70 bg-sky-500/5 py-1.5 pr-3 pl-3.5 text-sm text-slate-300"
          >
            {quoteLines.map((ql, idx) => (
              <p key={idx} className={idx > 0 ? 'mt-1' : ''}>
                {renderInline(ql)}
              </p>
            ))}
          </blockquote>,
        );
        continue;
      }

      // Table
      if (line.includes('|') && i + 1 < lines.length && isMdTableSep(lines[i + 1])) {
        const headers = splitMdRow(line);
        const rows: string[][] = [];
        i += 2;
        while (i < lines.length && lines[i].includes('|') && lines[i].trim() !== '') {
          rows.push(splitMdRow(lines[i]));
          i++;
        }
        out.push(
          <div key={key++} className="my-3 overflow-x-auto rounded-xl border border-slate-800">
            <table className="w-full border-collapse text-left text-xs">
              <thead className="bg-slate-950/90 text-slate-300">
                <tr>
                  {headers.map((h, ci) => (
                    <th key={ci} className="border-b border-slate-800 px-3 py-2 font-semibold">
                      {renderInline(h)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70 text-slate-200">
                {rows.map((r, ri) => (
                  <tr key={ri} className="hover:bg-slate-800/30">
                    {headers.map((_, ci) => (
                      <td key={ci} className="px-3 py-2">
                        {renderInline(r[ci] ?? '')}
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

      // Unordered / task list
      if (/^\s*[-*+]\s+/.test(line)) {
        const items: ReactNode[] = [];
        while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i])) {
          const body = lines[i].replace(/^\s*[-*+]\s+/, '');
          const task = /^\[([ xX])\]\s+(.+)$/.exec(body);
          if (task) {
            const checked = task[1].toLowerCase() === 'x';
            items.push(
              <li key={items.length} className="flex items-start gap-2 list-none -ml-4">
                <span
                  className={`mt-1 inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded border text-[9px] font-bold ${
                    checked
                      ? 'border-emerald-500/60 bg-emerald-500/20 text-emerald-300'
                      : 'border-slate-600 bg-slate-950 text-transparent'
                  }`}
                >
                  ✓
                </span>
                <span className={checked ? 'text-slate-400 line-through' : ''}>
                  {renderInline(task[2])}
                </span>
              </li>,
            );
          } else {
            items.push(<li key={items.length}>{renderInline(body)}</li>);
          }
          i++;
        }
        out.push(
          <ul key={key++} className="my-2 list-disc space-y-1 pl-5 text-sm text-slate-200">
            {items}
          </ul>,
        );
        continue;
      }

      // Ordered list
      if (/^\s*\d+\.\s+/.test(line)) {
        const items: ReactNode[] = [];
        while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
          items.push(<li key={items.length}>{renderInline(lines[i].replace(/^\s*\d+\.\s+/, ''))}</li>);
          i++;
        }
        out.push(
          <ol key={key++} className="my-2 list-decimal space-y-1 pl-5 text-sm text-slate-200">
            {items}
          </ol>,
        );
        continue;
      }

      // Paragraph
      const para: string[] = [];
      while (
        i < lines.length &&
        lines[i].trim() !== '' &&
        !lines[i].trim().startsWith('```') &&
        !/^(#{1,4})\s+/.test(lines[i]) &&
        !lines[i].trim().startsWith('>') &&
        !/^\s*[-*+]\s+/.test(lines[i]) &&
        !/^\s*\d+\.\s+/.test(lines[i])
      ) {
        para.push(lines[i]);
        i++;
      }
      out.push(
        <p key={key++} className="my-2 text-sm leading-relaxed text-slate-200">
          {para.map((pl, idx) => (
            <Fragment key={idx}>
              {idx > 0 && <br />}
              {renderInline(pl)}
            </Fragment>
          ))}
        </p>,
      );
    }

    return out;
  }, [content]);

  return <div className="select-text space-y-0.5">{blocks}</div>;
}

function detectDelimiter(content: string, isTsv: boolean): string {
  if (isTsv) return '\t';
  const firstLine = content.split(/\r?\n/, 1)[0] ?? '';
  const candidates = [';', ',', '\t'];
  let best = ',';
  let bestCount = 0;
  for (const sep of candidates) {
    const count = firstLine.split(sep).length - 1;
    if (count > bestCount) {
      bestCount = count;
      best = sep;
    }
  }
  return best;
}

function parseDelimited(content: string, delimiter: string): { rows: string[][]; truncated: boolean } {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;
  let truncated = false;

  for (let i = 0; i < content.length; i++) {
    const ch = content[i];
    if (inQuotes) {
      if (ch === '"') {
        if (content[i + 1] === '"') {
          field += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
    } else if (ch === '"') {
      inQuotes = true;
    } else if (ch === delimiter) {
      row.push(field);
      field = '';
    } else if (ch === '\r' || ch === '\n') {
      if (ch === '\r' && content[i + 1] === '\n') i++;
      row.push(field);
      field = '';
      if (row.some((c) => c.trim() !== '')) {
        rows.push(row);
        if (rows.length > MAX_CSV_ROWS) {
          truncated = true;
          break;
        }
      }
      row = [];
    } else {
      field += ch;
    }
  }

  if (!truncated && (field !== '' || row.length > 0)) {
    row.push(field);
    if (row.some((c) => c.trim() !== '')) rows.push(row);
  }
  return { rows, truncated };
}

export function CsvTablePreview({ content, isTsv }: { content: string; isTsv: boolean }) {
  const [filter, setFilter] = useState('');
  const { headers, bodyRows, truncated, delimiter } = useMemo(() => {
    const sep = detectDelimiter(content, isTsv);
    const parsed = parseDelimited(content, sep);
    const [head = [], ...rest] = parsed.rows;
    return { headers: head, bodyRows: rest, truncated: parsed.truncated, delimiter: sep };
  }, [content, isTsv]);

  const filteredRows = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return bodyRows;
    return bodyRows.filter((r) => r.some((cell) => cell.toLowerCase().includes(q)));
  }, [bodyRows, filter]);

  if (headers.length === 0) {
    return <p className="text-sm text-slate-400">Fichier tabulaire vide.</p>;
  }

  const sepLabel = delimiter === '\t' ? 'TAB' : delimiter;

  return (
    <div className="flex select-text flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="relative flex-1 min-w-[180px] max-w-xs">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
          <input
            type="text"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Filtrer les lignes…"
            className="w-full rounded-lg border border-slate-700/80 bg-slate-950/90 py-1.5 pr-3 pl-8 text-xs text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
          />
        </div>
        <div className="flex items-center gap-2 text-[11px] text-slate-400">
          <span>{headers.length} col.</span>
          <span>·</span>
          <span>
            {filteredRows.length}
            {filter.trim() ? ` / ${bodyRows.length}` : ''} lignes
          </span>
          <span>·</span>
          <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[10px]">
            sép. {sepLabel}
          </span>
          {truncated && (
            <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">
              limité à {MAX_CSV_ROWS} lignes
            </span>
          )}
        </div>
      </div>

      <div className="max-h-[62vh] overflow-auto rounded-xl border border-slate-800">
        <table className="w-full border-collapse text-left text-xs">
          <thead className="sticky top-0 z-10 bg-slate-950 text-slate-200">
            <tr>
              {headers.map((h, ci) => (
                <th
                  key={ci}
                  className="border-b border-slate-800 px-3 py-2 font-semibold whitespace-nowrap"
                >
                  {h || `Col ${ci + 1}`}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800/60 text-slate-200">
            {filteredRows.map((r, ri) => (
              <tr key={ri} className="hover:bg-slate-800/35">
                {headers.map((_, ci) => (
                  <td key={ci} className="max-w-xs truncate px-3 py-1.5 font-mono text-[11px]">
                    {r[ci] ?? ''}
                  </td>
                ))}
              </tr>
            ))}
            {filteredRows.length === 0 && (
              <tr>
                <td colSpan={headers.length} className="px-3 py-6 text-center text-slate-500">
                  Aucune ligne correspondante.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
