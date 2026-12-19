import { ReactNode, useEffect, useLayoutEffect, useRef, useState } from 'react';

export interface ContextMenuItem {
  label: string;
  icon: ReactNode;
  danger?: boolean;
  dividerBefore?: boolean;
  href?: string;
  download?: string;
  onClick?: () => void;
}

interface ContextMenuProps {
  x: number;
  y: number;
  items: ContextMenuItem[];
  onClose: () => void;
}

export function ContextMenu({ x, y, items, onClose }: ContextMenuProps) {
  const ref = useRef<HTMLDivElement | null>(null);
  const [pos, setPos] = useState({ left: x, top: y });

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const pad = 12;
    const left = Math.max(pad, Math.min(x, window.innerWidth - rect.width - pad));
    const top = Math.max(pad, Math.min(y, window.innerHeight - rect.height - pad));
    setPos({ left, top });
  }, [x, y]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose();
    }
    function onDown(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        onClose();
      }
    }
    window.addEventListener('keydown', onKey);
    window.addEventListener('mousedown', onDown);
    window.addEventListener('scroll', onClose, true);
    return () => {
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('scroll', onClose, true);
    };
  }, [onClose]);

  return (
    <div
      ref={ref}
      role="menu"
      style={{ left: pos.left, top: pos.top }}
      className="cloud-panel cloud-menu-in fixed z-50 min-w-48 rounded-xl border p-1.5 shadow-2xl"
    >
      {items.map((item, idx) => (
        <div key={idx}>
          {item.dividerBefore && <div className="my-1 border-t border-slate-800/80" />}
          {item.href ? (
            <a
              href={item.href}
              download={item.download}
              onClick={onClose}
              role="menuitem"
              className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-xs font-medium text-slate-200 transition hover:bg-slate-800/80 hover:text-white"
            >
              <span className="text-slate-400">{item.icon}</span>
              <span>{item.label}</span>
            </a>
          ) : (
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                onClose();
                item.onClick?.();
              }}
              className={`flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-xs font-medium transition ${
                item.danger
                  ? 'text-rose-300 hover:bg-rose-500/15 hover:text-rose-200'
                  : 'text-slate-200 hover:bg-slate-800/80 hover:text-white'
              }`}
            >
              <span className={item.danger ? 'text-rose-400' : 'text-slate-400'}>{item.icon}</span>
              <span>{item.label}</span>
            </button>
          )}
        </div>
      ))}
    </div>
  );
}
