import { atom, read, update } from 'claude-code'
import type { Register } from 'claude-code'

import type { Draft, Item, Kind, Status } from '../types'

const PANE = 'connectors'
const ACCENT = '#d97757'
const FRAME = '#8a8a8a'

// Filled from `connectors ls`; the only rows kept across a refresh are the GraphQL drafts made here.
const items = atom({ plugin: 'connectors', key: 'items' } as const, [] as Item[], {
  shape: 'items-4',
})

const view = atom({ plugin: 'connectors', key: 'view' } as const, 'list' as 'list' | 'add', {
  shape: 'view-1',
})
const emptyDraft: Draft = {
  kind: 'graphql',
  name: '',
  target: '',
  secrets: [],
  mutations: 'block',
}
const draftAtom = atom({ plugin: 'connectors', key: 'draft' } as const, emptyDraft, {
  shape: 'draft-3',
})

type Host = Parameters<typeof read>[0] &
  Parameters<typeof update>[0] & {
    process: {
      run: (
        argv: readonly string[],
      ) => Promise<{ exitCode: number; stdout: string; stderr: string }>
    }
    store: {
      get: {
        (key: string): Promise<unknown>
        (key: string, options: { isVersioned: true }): Promise<{ value?: unknown; version: number }>
      }
      set: (key: string, value: unknown, options: { ifVersion: number }) => Promise<{ isSet: boolean }>
    }
    ui: { invalidate: (event: 'ui.render') => void }
  }

const DRAFTS = 'drafts'

// Drafts (made in the pane, registered nowhere) live in the plugin's store: it outlives sessions and
// reloads. The session's atoms do not: a new session starts them empty.
const loadDrafts = async ($: Host): Promise<Item[]> =>
  ((await $.store.get(DRAFTS)) as Item[] | undefined) ?? []

// Read-modify-write on the stored drafts; if another writer got in first, it reads again and retries.
const changeDrafts = async ($: Host, change: (list: Item[]) => Item[]): Promise<void> => {
  for (let tries = 0; tries < 5; tries++) {
    const held = await $.store.get(DRAFTS, { isVersioned: true })
    const next = change((held.value as Item[] | undefined) ?? [])
    if ((await $.store.set(DRAFTS, next, { ifVersion: held.version })).isSet) {
      $.ui.invalidate('ui.render')
      return
    }
  }
}

// Loads the real rows from `connectors ls` (it carries each graphql connector's secret state: names
// and set/not set, never values). Resolves false when the CLI could not be run (`$.process` is CLI only, so the desktop app lands here).
const sync = async ($: Host): Promise<boolean> => {
  let ok = true
  let real: Item[] | null = null
  try {
    const run = await $.process.run(['connectors', 'ls', '--json'])
    if (run.exitCode !== 0) throw new Error('exit ' + run.exitCode)
    const rows: {
      name: string
      kind: Kind
      status: Status
      target: string
      mutations?: 'ask' | 'block'
      secrets?: { name: string; isSet: boolean }[]
    }[] =
      JSON.parse(run.stdout).connectors
    real = rows.map(row => ({
      id: row.kind + ':' + row.name,
      name: row.name,
      kind: row.kind,
      status: row.status,
      isOn: true,
      target: row.target,
      mutations: row.mutations,
      secrets: row.secrets?.map(one => ({ name: one.name, via: 'header' as const, isSet: one.isSet })),
    }))
  } catch {
    ok = false
  }

  // An earlier build kept drafts in the session's list: move them to the store.
  const legacy = (await read($, items)).filter(i => i.isDraft)
  if (legacy.length > 0) {
    await changeDrafts($, list => [...legacy, ...list.filter(i => !legacy.some(old => old.id === i.id))])
  }

  // The session's list holds only the real rows; the merge runs on the list as it is now.
  await update($, items, current => real ?? current.filter(i => !i.isDraft))

  return ok
}

const COLOR: Record<Status, string> = {
  connected: 'green',
  auth: 'yellow',
  failed: 'red',
  pending: FRAME,
  unknown: FRAME,
}
const LABEL: Record<Status, string> = {
  connected: 'connected',
  auth: 'needs auth',
  failed: 'failed',
  pending: 'pending',
  unknown: 'unknown',
}

export const register: Register = on => {
  on('session.start', async ($, e, next) => {
    await $.command.register({
      name: 'connectors',
      description: 'Open the connectors pane (prototype)',
    })

    return next(e)
  })

  on('command.run', { command: 'connectors' }, async $ => {
    await $.ui.open({ id: PANE, title: 'Connectors' })
    void sync($)

    return { text: 'Connectors pane opened.' }
  })

  on('ui.render', { component: 'Pane', requestId: PANE }, async ($, e) => {
    const { Box, Text, Button, Input } = $.ui.resolve(e)
    const real = (await read($, items)).filter(i => !i.isDraft)
    // A draft is a leftover once the same name is registered for real.
    const drafts = (await loadDrafts($)).filter(d => !real.some(r => r.name === d.name))
    const list = [...drafts, ...real]
    const count = (status: Status) =>
      list.filter(i => i.isOn && i.status === status).length
    const offCount = list.filter(i => !i.isOn).length

    if ((await read($, view)) === 'add') {
      const draft = await read($, draftAtom)
      const set = (patch: Partial<Draft>) =>
        update($, draftAtom, d => ({ ...d, ...patch }))
      const kinds: Draft['kind'][] = ['http', 'stdio', 'graphql']
      const isStdio = draft.kind === 'stdio'
      const secretRows = draft.secrets.length > 0 ? draft.secrets : ['']
      const names = secretRows.map(one => one.trim()).filter(Boolean)
      const name = draft.name.trim() || '<name>'
      const target = draft.target.trim() || (isStdio ? '<command>' : '<url>')
      const preview =
        'connectors add ' +
        draft.kind +
        ' ' +
        name +
        (isStdio ? ' -- ' + target : ' --url ' + target) +
        names.map(one => (isStdio ? ' --env ' : ' --header ') + one).join('')
      const canCreate = draft.name.trim() !== '' && draft.target.trim() !== ''

      const create = () => {
        if (!canCreate) {
          void $.ui.toast('A name and a ' + (isStdio ? 'command' : 'url') + ' are needed')
          return
        }
        const added = draft.name.trim()
        const where = draft.target.trim()
        void update($, draftAtom, () => emptyDraft)
        void update($, view, () => 'list')

        // http/stdio with secrets cannot be registered: those stay drafts. graphql registers for real.
        if (draft.kind !== 'graphql' && names.length > 0) {
          const made: Item = {
            id: 'draft:' + added,
            name: added,
            kind: draft.kind,
            status: 'pending',
            isOn: true,
            target: where,
            isDraft: true,
            secrets: names.map(one => ({ name: one, via: isStdio ? 'env' : 'header', isSet: false })),
          }
          void changeDrafts($, all => [made, ...all.filter(i => i.id !== made.id)]).then(() => sync($))
          void $.ui.toast('Saved ' + added + ' as a draft: set its secrets; it is not registered yet')
          return
        }

        const argv =
          draft.kind === 'graphql'
            ? [
                'connectors', 'add', 'graphql', added, '--url', where,
                '--mutations', draft.mutations,
                ...names.flatMap(one => ['--header', one]),
              ]
            : isStdio
              ? ['connectors', 'add', 'stdio', added, '--', ...where.split(/\s+/)]
              : ['connectors', 'add', 'http', added, where]
        void (async () => {
          try {
            const run = await $.process.run(argv)
            void $.ui.toast(
              run.exitCode === 0
                ? 'Registered ' +
                  added +
                  (names.length > 0
                    ? ': now run `connectors secret set ' + added + ' <header>` in a terminal'
                    : ': restart Claude Code sessions to load it')
                : 'Could not add ' + added + ': ' + (run.stderr.trim() || run.stdout.trim()),
            )
          } catch {
            void $.ui.toast('Could not run `connectors` here')
          }
          await sync($)
        })()
      }

      // A field: its label above, the bordered input below.
      const box = (input: unknown) => (
        <Box borderStyle="round" borderColor={FRAME} paddingX={1}>
          {input as never}
        </Box>
      )
      const field = (
        label: string,
        key: string,
        placeholder: string,
        value: string,
        onInput: (value: string) => void,
      ) => (
        <Box key={'field-' + key} flexDirection="column">
          <Text dimColor>{label}</Text>
          {box(
            <Input
              key={key}
              placeholder={placeholder}
              value={value}
              onInput={onInput}
              onSubmit={() => undefined}
            />,
          )}
        </Box>
      )

      const panel = (title: string, children: unknown) => (
        <Box
          flexDirection="column"
          borderStyle="round"
          borderColor={FRAME}
          paddingX={1}
          marginTop={1}
        >
          <Text bold color={ACCENT}>{title}</Text>
          {children as never}
        </Box>
      )

      return (
        <Box flexDirection="column">
          <Box justifyContent="space-between">
            <Text>
              <Text bold color={ACCENT}>{'◆ '}</Text>
              <Text bold>New connector</Text>
            </Text>
            <Button key="back" plain hotkey="b" onPress={() => update($, view, () => 'list')}>
              back
            </Button>
          </Box>
          {panel(
            'Type',
            <Box flexDirection="column">
              <Box gap={1}>
                {kinds.map((one, n) => (
                  <Button
                    key={'kind-' + one}
                    hotkey={String(n + 1)}
                    variant={draft.kind === one ? 'primary' : 'secondary'}
                    onPress={() => set({ kind: one })}
                  >
                    {one}
                  </Button>
                ))}
              </Box>
              <Text dimColor>
                {draft.kind === 'http'
                  ? 'A remote MCP server over HTTP.'
                  : draft.kind === 'stdio'
                    ? 'A local program that speaks MCP.'
                    : 'Any GraphQL API: schema, query and mutate tools.'}
              </Text>
            </Box>,
          )}
          {panel(
            'Details',
            <Box flexDirection="column" gap={1}>
              {field('Name', 'name', 'kanvas', draft.name, value => set({ name: value }))}
              {field(
                isStdio ? 'Command' : 'URL',
                'target',
                isStdio ? 'npx -y some-mcp-server' : 'https://api.example.com/graphql',
                draft.target,
                value => set({ target: value }),
              )}
              <Box flexDirection="column">
                <Box justifyContent="space-between">
                  <Text dimColor>{isStdio ? 'Environment variables' : 'Headers'}</Text>
                  <Button
                    key="add-secret"
                    plain
                    hotkey="h"
                    onPress={() => set({ secrets: [...secretRows, ''] })}
                  >
                    {isStdio ? '+ variable' : '+ header'}
                  </Button>
                </Box>
                {secretRows.map((one, n) => (
                  <Box key={'secret-' + n} gap={1}>
                    <Box flexGrow={1}>
                      {box(
                        <Input
                          key={'secret-input-' + n}
                          placeholder={
                            isStdio
                              ? n === 0 ? 'API_KEY' : 'TOKEN'
                              : n === 0 ? 'Authorization' : 'X-Api-Key'
                          }
                          value={one}
                          onInput={value =>
                            set({ secrets: secretRows.map((x, m) => (m === n ? value : x)) })
                          }
                          onSubmit={() => undefined}
                        />,
                      )}
                    </Box>
                    <Button
                      key={'remove-secret-' + n}
                      plain
                      dimColor
                      onPress={() => {
                        const left = secretRows.filter((_x, m) => m !== n)
                        return set({ secrets: left.length > 0 ? left : [''] })
                      }}
                    >
                      ×
                    </Button>
                  </Box>
                ))}
                <Text dimColor>names only: values are never typed here</Text>
              </Box>
              {draft.kind === 'graphql' && (
                <Box flexDirection="column">
                  <Text dimColor>Mutations</Text>
                  <Box gap={1}>
                    {(['ask', 'block'] as const).map(one => (
                      <Button
                        key={'mut-' + one}
                        variant={draft.mutations === one ? 'primary' : 'secondary'}
                        onPress={() => set({ mutations: one })}
                      >
                        {one}
                      </Button>
                    ))}
                  </Box>
                  <Text dimColor>
                    {draft.mutations === 'ask'
                      ? 'a mutate tool is exposed; Claude Code asks before each call'
                      : 'no mutate tool: mutations are refused'}
                  </Text>
                </Box>
              )}
            </Box>,
          )}
          {panel(
            'What happens',
            <Box flexDirection="column">
              <Text dimColor>1. registers the connector</Text>
              <Text color={ACCENT}>{preview}</Text>
              {names.length > 0 && (
                <Box flexDirection="column" marginTop={1}>
                  <Text dimColor>2. you enter each value in your terminal:</Text>
                  {names.map(one => (
                    <Text key={'cmd-' + one} color="yellow">
                      {'! connectors secret set ' + name + ' ' + one}
                    </Text>
                  ))}
                  <Text dimColor>They go to Keychain. Claude never sees them.</Text>
                </Box>
              )}
            </Box>,
          )}
          <Box marginTop={1} gap={2}>
            <Button key="create" variant="primary" onPress={create}>
              Create
            </Button>
            <Button key="cancel" onPress={() => update($, view, () => 'list')}>
              Cancel
            </Button>
          </Box>
        </Box>
      )
    }

    // `claude mcp` has no disable, so a press cannot switch anything off yet.
    const toggle = (_id: string) => () =>
      $.ui.toast('Switching a connector off is not built yet: claude mcp has no disable')

    // Layout is flexbox, not padded spaces: the desktop app draws a
    // proportional font, where spaces never line columns up.
    const secret = (one: NonNullable<Item['secrets']>[number]) => (
      <Box key={one.name} justifyContent="space-between" gap={2}>
        <Text wrap="truncate-end">
          <Text dimColor>{one.via + '  '}</Text>
          {one.name}
        </Text>
        {one.isSet ? (
          <Text color="green">
            {'●●●●●●●●'}
            <Text dimColor>{' keychain'}</Text>
          </Text>
        ) : (
          <Text color="yellow">{'○ not set'}</Text>
        )}
      </Box>
    )

    const detail = (i: Item) => (
      <Box flexDirection="column" paddingLeft={3} marginBottom={1}>
        <Text dimColor wrap="truncate-end">{i.target}</Text>
        {(i.secrets ?? []).map(secret)}
        {i.kind === 'graphql' && (
          <Box justifyContent="space-between" gap={2}>
            <Text dimColor>mutations</Text>
            <Text color={i.mutations === 'block' ? 'red' : 'yellow'}>
              {i.mutations ?? 'block'}
            </Text>
          </Box>
        )}
        {i.isDraft && (
          <Button
            key={'drop-' + i.id}
            plain
            dimColor
            onPress={() => changeDrafts($, all => all.filter(x => x.id !== i.id))}
          >
            remove draft
          </Button>
        )}
        {i.isDraft && (
          <Text color="yellow" dimColor wrap="truncate-end">
            {'! connectors add ' + i.kind + ' ' + i.name + ' --url ' + i.target +
              (i.secrets ?? []).map(one => ' --header ' + one.name).join('')}
          </Text>
        )}
        {!i.isDraft && (i.secrets ?? [])
          .filter(one => !one.isSet)
          .map(one => (
            <Text key={'fix-' + one.name} color="yellow" dimColor wrap="truncate-end">
              {'! connectors secret set ' + i.name + ' ' + one.name}
            </Text>
          ))}
      </Box>
    )

    const row = (i: Item) => {
      const badge = i.isDraft ? 'draft' : i.isOn ? LABEL[i.status] : 'off'
      const isCustom = i.kind !== 'claude.ai' && i.kind !== 'plugin'

      return (
        <Box key={'box-' + i.id} flexDirection="column">
          <Box justifyContent="space-between" gap={2}>
            <Button key={i.id} plain onPress={toggle(i.id)}>
              <Text color={i.isOn ? COLOR[i.status] : undefined} dimColor={!i.isOn}>
                {i.isOn ? '● ' : '○ '}
              </Text>
              <Text dimColor={!i.isOn} bold={i.isOn}>{i.name}</Text>
              {isCustom && <Text dimColor>{'  ' + i.kind}</Text>}
            </Button>
            <Text color={i.isOn ? COLOR[i.status] : undefined} dimColor={!i.isOn}>
              {badge}
            </Text>
          </Box>
          {i.isOn && isCustom && detail(i)}
        </Box>
      )
    }

    const card = (title: string, note: string, kinds: Kind[], empty: string) => {
      const rows = list.filter(i => kinds.includes(i.kind))

      return (
        <Box
          flexDirection="column"
          borderStyle="round"
          borderColor={FRAME}
          paddingX={1}
          marginTop={1}
        >
          <Text>
            <Text bold color={ACCENT}>{title}</Text>
            <Text dimColor>{'  ' + rows.length + ' · ' + note}</Text>
          </Text>
          {rows.length === 0 ? <Text dimColor>{empty}</Text> : rows.map(row)}
        </Box>
      )
    }

    return (
      <Box flexDirection="column">
        <Text>
          <Text bold color={ACCENT}>{'◆ '}</Text>
          {list.map(i => (
            <Text
              key={'bar-' + i.id}
              color={i.isOn ? COLOR[i.status] : undefined}
              dimColor={!i.isOn}
            >
              {i.isOn ? '■' : '□'}
            </Text>
          ))}
        </Text>
        <Text>
          <Text color="green">{count('connected') + ' on'}</Text>
          <Text dimColor>{'  ·  '}</Text>
          <Text color="yellow">{count('auth') + ' need auth'}</Text>
          <Text dimColor>{'  ·  '}</Text>
          <Text color="red">{count('failed') + ' failed'}</Text>
          <Text dimColor>{'  ·  ' + offCount + ' off'}</Text>
        </Text>
        {list.length === 0 && (
          <Text dimColor>Loading connectors… (r to retry)</Text>
        )}
        {card('Custom', 'added here · secrets in Keychain', ['graphql', 'http', 'stdio'], 'Nothing added yet. Press a to add one.')}
        {card('claude.ai', 'account connectors', ['claude.ai'], 'No claude.ai connectors.')}
        {card('Plugins', 'from installed plugins', ['plugin'], 'No plugin connectors.')}
        <Box marginTop={1}>
          <Button key="add" plain hotkey="a" onPress={() => update($, view, () => 'add')}>
            add
          </Button>
          <Text dimColor>{'   '}</Text>
          <Button key="refresh" plain hotkey="r" onPress={async () => {
            const ok = await sync($)
            void $.ui.toast(ok ? 'Secrets refreshed from the Keychain' : 'Could not run `connectors` here')
          }}>
            refresh
          </Button>
        </Box>
      </Box>
    )
  })
}
