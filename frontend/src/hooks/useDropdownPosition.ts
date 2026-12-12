import { useState, useLayoutEffect, useCallback, useRef, RefObject } from 'react';

export interface DropdownPositionStyle {
  position: 'fixed';
  top?: string;
  bottom?: string;
  left: string;
  width: string;
  maxHeight: string;
  zIndex: number;
  transformOrigin?: string;
}

export interface UseDropdownPositionOptions {
  minWidth?: number;
  offset?: number;
  ignoreRef?: RefObject<HTMLElement | null>;
}

function isSameStyle(
  a: DropdownPositionStyle | null,
  b: DropdownPositionStyle | null
): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.top === b.top &&
    a.bottom === b.bottom &&
    a.left === b.left &&
    a.width === b.width &&
    a.maxHeight === b.maxHeight &&
    a.transformOrigin === b.transformOrigin
  );
}

export const useDropdownPosition = (
  triggerRef: RefObject<HTMLElement | null>,
  isOpen: boolean,
  options?: UseDropdownPositionOptions
): DropdownPositionStyle | null => {
  const minWidth = options?.minWidth ?? 280;
  const offset = options?.offset ?? 6;
  const ignoreRef = options?.ignoreRef;
  const ignoreRefCurrent = useRef(ignoreRef);

  useLayoutEffect(() => {
    ignoreRefCurrent.current = ignoreRef;
  }, [ignoreRef]);

  const calculatePosition = useCallback((): DropdownPositionStyle | null => {
    if (!triggerRef.current) return null;
    const rect = triggerRef.current.getBoundingClientRect();
    const viewportHeight = window.innerHeight;
    const viewportWidth = window.innerWidth;

    // Trigger is completely offscreen
    if (rect.bottom < 0 || rect.top > viewportHeight) {
      return null;
    }

    const spaceBelow = viewportHeight - rect.bottom;
    const spaceAbove = rect.top;

    // Prefer opening downwards, but flip upwards if space below is too tight (< 220px)
    // and space above provides more room
    const openUpwards = spaceBelow < 220 && spaceAbove > spaceBelow;

    const availableHeight = openUpwards
      ? Math.max(160, Math.min(320, spaceAbove - offset - 16))
      : Math.max(160, Math.min(320, spaceBelow - offset - 16));

    const computedWidth = Math.max(rect.width, Math.min(minWidth, viewportWidth - 16));
    let left = rect.left;
    if (left + computedWidth > viewportWidth - 8) {
      left = Math.max(8, viewportWidth - computedWidth - 8);
    }

    return {
      position: 'fixed',
      left: `${Math.round(left)}px`,
      width: `${Math.round(Math.min(computedWidth, viewportWidth - 16))}px`,
      ...(openUpwards
        ? {
            bottom: `${Math.round(viewportHeight - rect.top + offset)}px`,
            top: 'auto',
            transformOrigin: 'bottom',
          }
        : {
            top: `${Math.round(rect.bottom + offset)}px`,
            bottom: 'auto',
            transformOrigin: 'top',
          }),
      maxHeight: `${Math.round(availableHeight)}px`,
      zIndex: 9999,
    };
  }, [triggerRef, minWidth, offset]);

  const [dropdownStyle, setDropdownStyle] = useState<DropdownPositionStyle | null>(null);

  useLayoutEffect(() => {
    if (!isOpen) {
      return;
    }

    const applyPosition = () => {
      const pos = calculatePosition();
      if (pos) {
        setDropdownStyle((prev) => (isSameStyle(prev, pos) ? prev : pos));
      }
    };

    // Synchronously calculate position before browser paint
    applyPosition();

    let rafId: number | null = null;
    const scheduleUpdate = (event?: Event) => {
      // Ignore internal scrolls inside the dropdown listbox itself
      const ignoredEl = ignoreRefCurrent.current?.current;
      if (event && event.type === 'scroll' && ignoredEl && event.target instanceof Node) {
        if (ignoredEl === event.target || ignoredEl.contains(event.target)) {
          return;
        }
      }
      if (rafId !== null) return;
      rafId = window.requestAnimationFrame(() => {
        rafId = null;
        applyPosition();
      });
    };

    window.addEventListener('resize', scheduleUpdate, { passive: true });
    window.addEventListener('scroll', scheduleUpdate, { capture: true, passive: true });

    return () => {
      if (rafId !== null) {
        window.cancelAnimationFrame(rafId);
      }
      window.removeEventListener('resize', scheduleUpdate);
      window.removeEventListener('scroll', scheduleUpdate, true);
    };
  }, [isOpen, calculatePosition]);

  return isOpen ? dropdownStyle : null;
};
