export type Status = 'connected' | 'auth' | 'failed' | 'pending' | 'unknown'
export type Kind = 'claude.ai' | 'plugin' | 'graphql' | 'http' | 'stdio'
export type Secret = {
  name: string
  // header for http/graphql, env var for stdio. Values never reach the pane.
  via: 'header' | 'env'
  isSet: boolean
}
export type Item = {
  id: string
  name: string
  kind: Kind
  status: Status
  isOn: boolean
  // URL, or the command line for stdio.
  target: string
  secrets?: Secret[]
  // GraphQL only.
  mutations?: 'ask' | 'block'
  // Made in the pane and not registered anywhere yet (graphql, or with secrets: both need the server).
  isDraft?: true
}

export type Draft = {
  kind: 'http' | 'stdio' | 'graphql'
  name: string
  target: string
  // Names only (headers or env vars), one per field. Values are never typed here.
  secrets: string[]
  mutations: 'ask' | 'block'
}

declare module 'claude-code' {
  interface PluginState {
    'connectors': {
      items: Shaped<Item[]>
      view: Shaped<'list' | 'add'>
      draft: Shaped<Draft>
    }
  }
}
