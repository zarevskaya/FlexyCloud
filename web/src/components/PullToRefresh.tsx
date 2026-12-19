import { useEffect, useState } from 'react';
import { ArrowDown, Loader2 } from 'lucide-react';

const THRESHOLD = 74;
const MAX_PULL = 112;
const IGNORE_SELECTOR =
  '[role="dialog"],.fixed.inset-0,input,textarea,select,[contenteditable]';

function isAtTop(target: EventTarget | null): boolean {
  if ((window.scrollY || document.documentElement.scrollTop || 0) > 2) return false;
  let node = target instanceof Element ? target : null;
  while (node && node !== document.body && node !== document.documentElement) {
    const style = window.getComputedStyle(node);
    const oy = style.overflowY;
    if (
      (oy === 'auto' || oy === 'scroll') &&
      node.scrollHeight > node.clientHeight + 2 &&
      node.scrollTop > 2
    ) {
      return false;
    }
    node = node.parentElement;
  }
  return true;
}

export function PullToRefresh() {
  const [pull, setPull] = useState(0);
  const [state, setState] = useState<'idle' | 'pulling' | 'ready' | 'loading'>('idle');

  useEffect(() => {
    if (
      typeof window === 'undefined' ||
      !('ontouchstart' in window || navigator.maxTouchPoints > 0)
    ) {
      return;
    }

    let startX = 0;
    let startY = 0;
    let active = false;
    let pulling = false;
    let ready = false;
    let reloading = false;

    const reset = () => {
      active = false;
      pulling = false;
      ready = false;
      setPull(0);
      setState('idle');
    };

    const onTouchStart = (e: TouchEvent) => {
      if (reloading || e.touches.length !== 1) return;
      const target = e.target;
      if (target instanceof Element && target.closest(IGNORE_SELECTOR)) return;
      if (!isAtTop(target)) return;
      startX = e.touches[0].clientX;
      startY = e.touches[0].clientY;
      active = true;
      pulling = false;
      ready = false;
    };

    const onTouchMove = (e: TouchEvent) => {
      if (!active || reloading || e.touches.length !== 1) return;
      const dx = e.touches[0].clientX - startX;
      const dy = e.touches[0].clientY - startY;
      if (!pulling) {
        if (dy < 10) return;
        if (dy <= Math.abs(dx) * 1.35 || !isAtTop(e.target)) {
          active = false;
          return;
        }
        pulling = true;
      }
      if (dy <= 0) {
        reset();
        return;
      }
      if (e.cancelable) e.preventDefault();
      const dist = Math.min(MAX_PULL, dy * 0.5);
      ready = dy >= THRESHOLD;
      setPull(Math.round(dist));
      setState(ready ? 'ready' : 'pulling');
    };

    const onTouchEnd = () => {
      if (!pulling || reloading) {
        active = false;
        return;
      }
      if (ready) {
        reloading = true;
        setPull(56);
        setState('loading');
        window.setTimeout(() => window.location.reload(), 140);
      } else {
        reset();
      }
    };

    document.addEventListener('touchstart', onTouchStart, { passive: true });
    document.addEventListener('touchmove', onTouchMove, { passive: false });
    document.addEventListener('touchend', onTouchEnd, { passive: true });
    document.addEventListener('touchcancel', reset, { passive: true });
    return () => {
      document.removeEventListener('touchstart', onTouchStart);
      document.removeEventListener('touchmove', onTouchMove);
      document.removeEventListener('touchend', onTouchEnd);
      document.removeEventListener('touchcancel', reset);
    };
  }, []);

  if (state === 'idle' && pull === 0) return null;

  return (
    <div
      aria-live="polite"
      className={`cloud-ptr ${state === 'loading' ? 'is-loading' : ''} ${
        state === 'ready' ? 'is-ready' : ''
      } ${state === 'pulling' ? 'is-pulling' : ''}`}
      style={{ transform: `translate3d(-50%, ${pull}px, 0)` }}
    >
      {state === 'loading' ? (
        <Loader2 className="cloud-ptr-spin h-4 w-4 text-sky-400" />
      ) : (
        <ArrowDown
          className="h-4 w-4 text-sky-400 transition-transform duration-150"
          style={{
            transform: `rotate(${state === 'ready' ? 180 : Math.round((pull / (THRESHOLD * 0.5)) * 160)}deg)`,
          }}
        />
      )}
      <span>
        {state === 'loading'
          ? 'Actualisation…'
          : state === 'ready'
            ? 'Relâcher pour rafraîchir'
            : 'Tirer pour rafraîchir'}
      </span>
    </div>
  );
}
