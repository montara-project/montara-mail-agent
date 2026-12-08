/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly API_URL?: string
  readonly VITE_APP_NAME?: string
  readonly VITE_EDITION?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

interface Window {
  __ENV__?: {
    API_URL?: string
  }
}
