import { isKindleMesquite } from './KindleBridge';

export function isKindleDevice() {
  if (isKindleMesquite()) return true;
  if (typeof navigator !== 'undefined' && /KINDLE|SILK|MESQUITE/i.test(navigator.userAgent || '')) {
    return true;
  }
  return false;
}

/**
 * Always true in BE_Reader_Kindle so monochrome, zero-animation E-Ink UI is active
 * both on Kindle hardware and when testing in desktop browsers.
 */
export function isEinkActive() {
  return true;
}
