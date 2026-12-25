import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Channel } from '../types'
import {
  buildSettingJSON,
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  CONTENT_DOWNLOAD_MESSAGES,
  isValidContentConnections,
  isValidContentHost,
  transformChannelToFormDefaults,
} from './channel-form'

// Same cases as dto.ChannelSettings.ValidateContentDownload (Go url.Parse).
test('content_host accepts only http(s)://host[:port]', () => {
  for (const value of [
    '',
    '   ',
    'https://203.0.113.10:8443',
    'http://cdn.example.com',
    'https://cdn.example.com/',
    'HTTPS://CDN.example.com',
    'https://[2001:db8::1]:8443',
    'https://cdn.example.com:',
    'https://cdn.example.com?',
    'https://cdn.example.com#',
    ' https://cdn.example.com ',
  ]) {
    assert.equal(isValidContentHost(value), true, value)
  }
  for (const value of [
    'cdn.example.com',
    'ftp://cdn.example.com',
    'https://',
    'https://:8443',
    'https://cdn.example.com/path',
    'https://cdn.example.com/?a=1',
    'https://cdn.example.com#frag',
    'https://user:pass@cdn.example.com',
    'https://@cdn.example.com',
    'https://cdn.example.com:84a3',
    'https://cdn example.com',
    'https:cdn.example.com',
    'https://[]',
  ]) {
    assert.equal(isValidContentHost(value), false, value)
  }
})

test('content_connections is a whole number from 0 to 16', () => {
  for (const value of [undefined, 0, 1, 8, 16]) {
    assert.equal(isValidContentConnections(value), true, String(value))
  }
  for (const value of [-1, 17, 2.5, Number.NaN]) {
    assert.equal(isValidContentConnections(value), false, String(value))
  }
  const base = { ...CHANNEL_FORM_DEFAULT_VALUES, name: 'n', models: 'm' }
  const result = channelFormSchema.safeParse({
    ...base,
    content_host: 'https://h/x',
    content_connections: 17,
  })
  assert.equal(result.success, false)
  const messages = result.success
    ? []
    : result.error.issues.map((issue) => [issue.path[0], issue.message])
  assert.deepEqual(messages, [
    ['content_host', CONTENT_DOWNLOAD_MESSAGES.INVALID_HOST],
    ['content_connections', CONTENT_DOWNLOAD_MESSAGES.INVALID_CONNECTIONS],
  ])
})

test('content download settings are loaded from and written to setting', () => {
  const channel = {
    setting: JSON.stringify({
      content_host: 'https://cdn.example.com',
      content_connections: 4,
      backend_only_key: 'keep',
    }),
    settings: '{}',
    channel_info: { multi_key_mode: 'random' },
  } as unknown as Channel
  const form = transformChannelToFormDefaults(channel)
  assert.equal(form.content_host, 'https://cdn.example.com')
  assert.equal(form.content_connections, 4)

  const unchanged = JSON.parse(buildSettingJSON(form))
  assert.equal(unchanged.content_host, 'https://cdn.example.com')
  assert.equal(unchanged.content_connections, 4)
  assert.equal(unchanged.backend_only_key, 'keep')

  const edited = JSON.parse(
    buildSettingJSON({
      ...form,
      content_host: ' http://10.0.0.2:8080/ ',
      content_connections: 1,
    })
  )
  assert.equal(edited.content_host, 'http://10.0.0.2:8080/')
  assert.equal(edited.content_connections, 1)

  // Cleared: both keys are removed, other keys stay.
  const cleared = JSON.parse(
    buildSettingJSON({ ...form, content_host: '', content_connections: 0 })
  )
  assert.equal('content_host' in cleared, false)
  assert.equal('content_connections' in cleared, false)
  assert.equal(cleared.backend_only_key, 'keep')
})
