import type {InplaceRenderPlugin} from '../plugin.ts';

export function newInplacePluginPdfViewer(): InplaceRenderPlugin {
  return {
    name: 'pdf-viewer',

    canHandle: (filename: string, _mimeType: string): boolean => filename.toLowerCase().endsWith('.pdf'),

    async render(container: HTMLElement, fileUrl: string): Promise<boolean> {
      const PDFObject = await import('pdfobject');
      if (!PDFObject.default.supportsPDFs) return false;
      return Boolean(PDFObject.default.embed(fileUrl, container));
    },
  };
}
