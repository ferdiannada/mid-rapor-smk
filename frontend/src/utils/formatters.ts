/**
 * Common formatting utility functions.
 */

/**
 * Extracts up to 2 initial letters from a person's name, stripping common academic titles.
 */
export const getInitials = (name?: string): string => {
  if (!name) return 'GT';
  return (
    name
      .replace(/^(Dra\.|Drs\.|Dr\.|Hj\.|H\.|Prof\.)\s*/i, '')
      .split(' ')
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase() || '')
      .join('') || 'GT'
  );
};
