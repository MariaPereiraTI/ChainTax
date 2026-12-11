/**
 * Ledger colors for places Tailwind classes do not reach (navigation header, status bar,
 * activity indicator, placeholder text). Keep in sync with the @theme block in global.css.
 */
export const colors = {
  ink: '#0f1f1a',
  rule: '#24402f',
  paper: '#e8efe9',
  faint: '#7d948a',
  brass: '#d4b35a',
} as const;

/** Font faces loaded in the root layout; Tailwind exposes them as font-plex, font-plex-medium and font-plex-semibold. */
export const fontFaces = {
  regular: 'IBMPlexSans_400Regular',
  medium: 'IBMPlexSans_500Medium',
  semibold: 'IBMPlexSans_600SemiBold',
} as const;
