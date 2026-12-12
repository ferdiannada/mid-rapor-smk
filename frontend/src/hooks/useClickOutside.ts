import { useEffect, useRef, RefObject } from 'react';

export const useClickOutside = (
  ref: RefObject<HTMLElement | null> | Array<RefObject<HTMLElement | null>>,
  handler: (event: MouseEvent | TouchEvent) => void,
  active = true
) => {
  const refHolder = useRef(ref);
  const handlerRef = useRef(handler);

  useEffect(() => {
    refHolder.current = ref;
    handlerRef.current = handler;
  });

  useEffect(() => {
    if (!active) return;

    const listener = (event: MouseEvent | TouchEvent) => {
      const target = event.target as Node;
      const currentRef = refHolder.current;
      if (Array.isArray(currentRef)) {
        const isInside = currentRef.some((r) => r.current && r.current.contains(target));
        if (isInside) return;
      } else {
        const el = currentRef?.current;
        if (!el || el.contains(target)) {
          return;
        }
      }
      handlerRef.current(event);
    };

    document.addEventListener('mousedown', listener);
    document.addEventListener('touchstart', listener, { passive: true });

    return () => {
      document.removeEventListener('mousedown', listener);
      document.removeEventListener('touchstart', listener);
    };
  }, [active]);
};
