import {initRepoFileView} from './file-view.ts';
import {initGlobalSelectorObserver} from '../modules/observer.ts';

vi.mock('pdfobject', () => ({
  default: {
    supportsPDFs: false,
    embed: vi.fn(),
  },
}));

test('initRepoFileView falls back cleanly when browser lacks inline PDF support', async () => {
  document.body.innerHTML = `
    <div class="file-view-container" data-global-init="initRepoFileView"
      data-raw-file-link="/owner/repo/paper/pdf/abc/paper.pdf" data-mime-type="application/pdf">
      <div class="file-view-render-container">
        <div class="file-view-raw-prompt"><a href="/owner/repo/paper/pdf/abc/paper.pdf?download=1">Download</a></div>
      </div>
    </div>
  `;

  initRepoFileView();
  initGlobalSelectorObserver(null);

  const renderContainer = document.querySelector<HTMLElement>('.file-view-render-container')!;
  await vi.waitFor(() => {
    expect(renderContainer.classList.contains('is-loading')).toBe(false);
    expect(renderContainer.hasAttribute('data-render-name')).toBe(false);
  });
  expect(renderContainer.querySelector('.file-view-raw-prompt')).toBeTruthy();
  expect(renderContainer.querySelector('.ui.error.message')).toBeNull();
});
