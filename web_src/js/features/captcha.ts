import {isDarkTheme} from '../utils.ts';
import {registerGlobalEventFunc} from '../modules/observer.ts';

export function initCaptcha() {
  registerGlobalEventFunc('click', 'onImageCaptchaReload', (img: HTMLImageElement) => {
    const url = new URL(img.src);
    url.searchParams.set('reload', String(Date.now()));
    img.src = url.href;
  });

  const captchaEl = document.querySelector('#captcha');
  if (!captchaEl) return;

  const siteKey = captchaEl.getAttribute('data-sitekey')!;
  const isDark = isDarkTheme();

  const params = {
    sitekey: siteKey,
    theme: isDark ? 'dark' : 'light',
  };

  if ((captchaEl.getAttribute('data-captcha-type') ?? '') === 'cf-turnstile' && window.turnstile) {
    window.turnstile.render(captchaEl, params);
  }
}
