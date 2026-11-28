// "inplace" plugins render file content in-place, e.g. PDF viewer
// TODO: render plugin enhancements, not needed at the moment, leave the problems to the future when the problems actually come:
//  1. provide the prefetched file head bytes to let the plugin decide whether to render or not
//  2. multiple plugins can render the same file, so we should not assume only one plugin will render it

export type InplaceRenderPlugin = {
  name: string;
  canHandle: (filename: string, mimeType: string) => boolean;
  render: (container: HTMLElement, fileUrl: string) => Promise<boolean | void>;
};
