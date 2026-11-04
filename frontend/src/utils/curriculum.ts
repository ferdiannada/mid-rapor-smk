/**
 * Utility functions for Kurikulum Merdeka grading and descriptions.
 */

/**
 * Removes redundant teacher assessment prefixes and normalizes sentence casing
 * for smooth narrative synthesis.
 */
export function cleanTpDescription(raw: string): string {
  let desc = (raw || '').trim().replace(/\.+$/, '');
  const lower = desc.toLowerCase();

  const prefixes = [
    'menunjukkan penguasaan yang sangat baik dalam ',
    'menunjukkan penguasaan yang baik dalam ',
    'menunjukkan penguasaan dalam ',
    'peserta didik mampu ',
    'siswa mampu ',
    'dapat ',
    'mampu ',
  ];

  for (const prefix of prefixes) {
    if (lower.startsWith(prefix)) {
      desc = desc.substring(prefix.length).trim();
      break;
    }
  }

  if (!desc) return '';

  const words = desc.split(/\s+/);
  if (words.length > 0) {
    const firstWord = words[0];
    const isAllUpper =
      firstWord.length >= 2 &&
      firstWord.split('').every((char) => (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9'));
    if (!isAllUpper && desc.length > 1) {
      desc = desc[0].toLowerCase() + desc.slice(1);
    }
  }

  return desc;
}
