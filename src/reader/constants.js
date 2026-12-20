/**
 * Language catalogs and default E-Ink reader settings ported from bilingual-reader.
 */

export var RTL_LANGUAGES = ['ar', 'he', 'fa', 'ur', 'ug', 'ps', 'yi', 'sd'];

export var LANGUAGE_NAMES = {
  en: 'English', eng: 'English',
  de: 'German', ger: 'German', deu: 'German',
  fr: 'French', fre: 'French', fra: 'French',
  es: 'Spanish', spa: 'Spanish',
  pt: 'Portuguese', por: 'Portuguese',
  nl: 'Dutch', dut: 'Dutch', nld: 'Dutch',
  it: 'Italian', ita: 'Italian',
  sv: 'Swedish', swe: 'Swedish',
  da: 'Danish', dan: 'Danish',
  hu: 'Hungarian', hun: 'Hungarian',
  fi: 'Finnish', fin: 'Finnish',
  zh: 'Chinese', chi: 'Chinese', zho: 'Chinese',
  pl: 'Polish', pol: 'Polish',
  ca: 'Catalan', cat: 'Catalan',
  ru: 'Russian', rus: 'Russian',
  tr: 'Turkish', tur: 'Turkish',
  ja: 'Japanese', jpn: 'Japanese',
  el: 'Greek', gre: 'Greek', ell: 'Greek',
  ro: 'Romanian', rum: 'Romanian', ron: 'Romanian',
  nb: 'Norwegian', no: 'Norwegian', nor: 'Norwegian',
  id: 'Indonesian', ind: 'Indonesian',
  th: 'Thai', tha: 'Thai',
  ar: 'Arabic', ara: 'Arabic',
  hi: 'Hindi', hin: 'Hindi',
  hr: 'Croatian', hrv: 'Croatian',
  vi: 'Vietnamese', vie: 'Vietnamese',
  cs: 'Czech', cze: 'Czech', ces: 'Czech',
  he: 'Hebrew', iw: 'Hebrew', heb: 'Hebrew',
};

export var FONT_CHOICES = [
  { id: 'bookerly', label: 'Bookerly / Serif', css: 'Bookerly, Georgia, "Times New Roman", serif' },
  { id: 'ember', label: 'Amazon Ember / Sans', css: '"Amazon Ember", Helvetica, Arial, sans-serif' },
  { id: 'caecilia', label: 'Caecilia / Classic', css: '"PMN Caecilia", Georgia, serif' },
  { id: 'arabic', label: 'Arabic Naskh / Serif', css: '"Traditional Arabic", "Noto Naskh Arabic", "Geeza Pro", serif' },
];

export function getDefaultFontPx() {
  if (typeof window !== 'undefined' && window.innerWidth >= 1600) return 38;
  if (typeof window !== 'undefined' && window.innerWidth >= 1000) return 32; // KT6 300 PPI (1072px wide)
  return 22; // Older 167-212 PPI Kindles & desktop compact window
}

export function getDefaultReaderSettings() {
  return {
    fontSizePx: getDefaultFontPx(),
    lineHeight: 1.55,
    marginPx: typeof window !== 'undefined' && window.innerWidth >= 1000 ? 44 : 24,
    fontId: 'bookerly',
    darkMode: false,
    interlinear: false,
    rtlOverride: 'auto', // 'auto' | 'rtl' | 'ltr'
    fullRefreshEvery: 8, // 0 = off, else trigger quick inverse flash every N turns to clear E-Ink ghosting
    openRouterApiKey: '',
  };
}
