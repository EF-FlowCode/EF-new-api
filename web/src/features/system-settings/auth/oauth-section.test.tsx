/* eflow: 参照上游 33320407f 的 oauth-settings.test.tsx，改写为 bun test + node:assert。 */
import type { ComponentProps } from 'react'
import axios from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, beforeEach, describe, test } from 'node:test'
import { api } from '@/lib/api'
import { OAuthSection } from './oauth-section'

type Defaults = ComponentProps<typeof OAuthSection>['defaultValues']
type Option = { key: string; value: unknown }

const SAVED_URL = 'https://old.example.com/discovery'
const NEW_URL = 'https://new.example.com/discovery'
const ENDPOINTS = {
  'oidc.authorization_endpoint': 'https://old.example.com/authorize',
  'oidc.token_endpoint': 'https://old.example.com/token',
  'oidc.user_info_endpoint': 'https://old.example.com/userinfo',
}
const DISCOVERED = {
  authorization_endpoint: 'https://new.example.com/authorize',
  token_endpoint: 'https://new.example.com/token',
  userinfo_endpoint: 'https://new.example.com/userinfo',
}

const defaults: Defaults = {
  GitHubOAuthEnabled: false,
  'discord.enabled': false,
  'oidc.enabled': false,
  TelegramOAuthEnabled: false,
  LinuxDOOAuthEnabled: false,
  WeChatAuthEnabled: false,
}

const originalCreate = axios.create
const originalPut = api.put
let requested: string[] = []
let saves: Option[][] = []
let discover: () => Promise<{ data: unknown }>

beforeEach(() => {
  requested = []
  saves = []
  discover = () => Promise.reject(new Error('OIDC unavailable'))
  axios.create = (() => ({
    get: (url: string) => {
      requested.push(url)
      return discover()
    },
  })) as unknown as typeof axios.create
  api.put = ((_path: string, body: { options: Option[] }) => {
    saves.push(body.options)
    return Promise.resolve({ data: { success: true } })
  }) as unknown as typeof api.put
})

afterEach(() => {
  cleanup()
  axios.create = originalCreate
  api.put = originalPut
})

function renderSection(values: Partial<Defaults>) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <OAuthSection defaultValues={{ ...defaults, ...values }} />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

type User = ReturnType<typeof userEvent.setup>

const save = (user: User) =>
  user.click(screen.getByRole('button', { name: 'Save' }))
const openOidc = (user: User) =>
  user.click(screen.getByRole('tab', { name: 'OIDC' }))
const toggleOidc = (user: User) =>
  user.click(screen.getByRole('switch', { name: 'Enable OIDC' }))

async function changeUrl(user: User, url: string) {
  const input = screen.getByLabelText('Well-Known URL')
  await user.clear(input)
  await user.type(input, url)
}

describe('OAuth settings and OIDC discovery', () => {
  for (const url of [SAVED_URL, 'old.example.com/discovery']) {
    test(`saving GitHub does not touch OIDC discovery (${url})`, async () => {
      const user = renderSection({
        'oidc.enabled': true,
        'oidc.well_known': url,
        ...ENDPOINTS,
      })
      await user.type(screen.getByLabelText('Client ID'), 'gh')
      await save(user)
      await waitFor(() => assert.equal(saves.length, 1))
      assert.deepEqual(saves[0], [{ key: 'GitHubClientId', value: 'gh' }])
      assert.deepEqual(requested, [])
    })
  }

  test('OIDC can be disabled while its provider is down', async () => {
    const user = renderSection({
      'oidc.enabled': true,
      'oidc.well_known': SAVED_URL,
      ...ENDPOINTS,
    })
    await openOidc(user)
    await toggleOidc(user)
    await save(user)
    await waitFor(() => assert.equal(saves.length, 1))
    assert.deepEqual(saves[0], [{ key: 'oidc.enabled', value: false }])
    assert.deepEqual(requested, [])
  })

  test('enabling OIDC discovers missing endpoints and refuses to save without them', async () => {
    const user = renderSection({ 'oidc.well_known': NEW_URL })
    await openOidc(user)
    await toggleOidc(user)
    await save(user)
    await waitFor(() => assert.deepEqual(requested, [NEW_URL]))

    // A reachable address that is not a discovery document is no better.
    discover = () => Promise.resolve({ data: '<html></html>' })
    await save(user)
    await waitFor(() => assert.equal(requested.length, 2))
    assert.equal(saves.length, 0)

    discover = () => Promise.resolve({ data: DISCOVERED })
    await save(user)
    await waitFor(() => assert.equal(saves.length, 1))
    assert.deepEqual(
      Object.fromEntries(saves[0].map((o) => [o.key, o.value])),
      {
        'oidc.enabled': true,
        'oidc.authorization_endpoint': DISCOVERED.authorization_endpoint,
        'oidc.token_endpoint': DISCOVERED.token_endpoint,
        'oidc.user_info_endpoint': DISCOVERED.userinfo_endpoint,
      }
    )
  })

  test('enabling OIDC with saved endpoints needs no discovery', async () => {
    const user = renderSection({ 'oidc.well_known': SAVED_URL, ...ENDPOINTS })
    await openOidc(user)
    await toggleOidc(user)
    await save(user)
    await waitFor(() => assert.equal(saves.length, 1))
    assert.deepEqual(requested, [])
  })

  test('a changed address is checked before anything is saved', async () => {
    const user = renderSection({
      'oidc.enabled': true,
      'oidc.well_known': SAVED_URL,
      ...ENDPOINTS,
    })
    await openOidc(user)
    await changeUrl(user, 'new.example.com/discovery')
    await save(user)
    await changeUrl(user, NEW_URL)
    await save(user)
    await waitFor(() => assert.deepEqual(requested, [NEW_URL]))
    assert.equal(saves.length, 0)

    discover = () => Promise.resolve({ data: DISCOVERED })
    await save(user)
    await waitFor(() => assert.equal(saves.length, 1))
    assert.equal(
      saves[0].find((option) => option.key === 'oidc.well_known')?.value,
      NEW_URL
    )
    assert.equal(saves[0].length, 4)
  })
})
