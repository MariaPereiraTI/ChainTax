import { Text as NativeText, type TextProps } from 'react-native';

const FONT_FAMILY_CLASS = /(^|\s)font-plex/;

/**
 * Text in the app's typeface. React Native has no global default font, so every screen uses
 * this component instead of the built-in Text. A font-plex-* class in className picks the weight.
 */
export function Text({ className = '', ...props }: TextProps) {
  const withFamily = FONT_FAMILY_CLASS.test(className) ? className : `font-plex ${className}`;
  return <NativeText className={withFamily} {...props} />;
}
