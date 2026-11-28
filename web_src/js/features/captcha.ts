import {registerGlobalEventFunc} from '../modules/observer.ts';

export function initCaptcha() {
  registerGlobalEventFunc('click', 'onImageCaptchaReload', (img: HTMLImageElement) => {
    const url = new URL(img.src);
    url.searchParams.set('reload', String(Date.now()));
    img.src = url.href;
  });
}
