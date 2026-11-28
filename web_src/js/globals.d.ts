interface Element {
  _tippy: import('tippy.js').Instance;
}

interface Window {
  config: {
    appUrl: string,
    appSubUrl: string,
    assetUrlPrefix: string,
    sharedWorkerUri: string,
    runModeIsProd: boolean,
    customEmojis: Record<string, string>,
    pageData: {
      adminUserListSearchForm?: {
        SortType: string,
        StatusFilterMap: Record<string, string>,
      },
      prReview?: {
        numberOfFiles: number,
        numberOfViewedFiles: number,
      },
      DiffFileTree?: import('./modules/diff-file.ts').DiffFileTreeData,
      FolderIcon?: string,
      FolderOpenIcon?: string,
      repoLink?: string,
      repoActivityTopAuthors?: Array<{
        avatar_link: string,
        commits: number,
        home_link: string,
        login: string,
        name: string,
      }>,
      projectWorkflows?: import('./components/ProjectWorkflowStore.ts').ProjectWorkflowData,
    },
    notificationSettings: {
      MinTimeout: number,
      TimeoutStep: number,
      MaxTimeout: number,
    },
    mermaidMaxSourceCharacters: number,
    i18n: Record<string, string>,
    frontendInited: boolean,
  },
  _globalHandlerErrors: Array<ErrorEvent & PromiseRejectionEvent> & {
    _inited: boolean,
    push: (e: ErrorEvent & PromiseRejectionEvent) => void | number,
  },
  localUserSettings: typeof import('./modules/user-settings.ts').localUserSettings,

  // do not add more properties here unless it is a must
}
