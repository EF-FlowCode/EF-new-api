import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import {
  channelFixture,
  installFakeApi,
} from './drawers/__tests__/channel-drawer-harness'
import { Sub2Dialog } from './sub2-dialog'

let restore: (() => void) | undefined
afterEach(() => {
  cleanup()
  restore?.()
  restore = undefined
})

const chat = '/v1/chat/completions'
const responses = '/v1/responses'

async function openDialog(type = 1) {
  const calls: {
    action: string
    path: string
    proofs: Record<string, unknown>
  }[] = []
  let edits = 0
  const fake = installFakeApi({
    routes: {
      'post /api/channel/902/sub2api': (config) => {
        const body = JSON.parse(config.data)
        calls.push(body)
        if (body.action === 'preview')
          return {
            success: true,
            data: {
              version: 'fixture',
              routing: {
                default: 'reject',
                routes: [chat, responses, '/v1/models'].map((path) => ({
                  mode: 'proxy',
                  incoming_path: path,
                  upstream_path: path,
                  converter: 'none',
                })),
              },
            },
          }
        if (body.action === 'test')
          return {
            success: true,
            data: {
              signature: body.path,
              expires: Math.floor(Date.now() / 1000) + 900,
            },
          }
        return { success: true }
      },
    },
  })
  restore = fake.restore
  // The row owns the dialog in the React tree, while its DOM lives in a portal.
  render(
    <QueryClientProvider client={new QueryClient()}>
      <table>
        <tbody>
          <tr
            onClick={(e) => {
              if (
                !(e.target as HTMLElement).closest(
                  'button,a,input,[role="checkbox"],[role="menuitem"]'
                )
              )
                edits++
            }}
          >
            <td>
              <Sub2Dialog
                channel={channelFixture({
                  id: 902,
                  type,
                  models: 'first,second',
                })}
                close={() => {}}
              />
            </td>
          </tr>
        </tbody>
      </table>
    </QueryClientProvider>
  )
  const select = await screen.findByLabelText('Chat Completions Model')
  return { select, calls, edits: () => edits }
}

test('selecting a test model stays in the Sub2API dialog without editing the parent channel', async () => {
  const { select, calls, edits } = await openDialog()
  fireEvent.click(select)
  fireEvent.change(select, { target: { value: 'second' } })
  fireEvent.click(screen.getByText('Chat Completions'))
  assert.equal(edits(), 0)
  assert.equal((select as HTMLSelectElement).value, 'second')
  assert.ok(screen.getByRole('dialog'))
  assert.deepEqual(
    calls.map((c) => c.action),
    ['preview']
  )
})

test('only the changed model needs retesting before confirming a migration', async () => {
  const { select, calls } = await openDialog()
  for (const count of [1, 2]) {
    fireEvent.click(screen.getAllByRole('button', { name: 'Channel test' })[0])
    await waitFor(() =>
      assert.equal(screen.getAllByText(/✓ Success/).length, count)
    )
  }
  fireEvent.change(select, { target: { value: 'second' } })
  assert.equal(screen.queryAllByText(/✓ Success/).length, 1)
  const save = screen.getByRole('button', {
    name: 'Save changes',
  }) as HTMLButtonElement
  assert.ok(save.disabled)
  fireEvent.click(screen.getByRole('button', { name: 'Channel test' }))
  await waitFor(() => assert.equal(save.disabled, false))
  fireEvent.click(save)
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))
  await waitFor(() => assert.equal(calls.at(-1)?.action, 'apply'))
  assert.deepEqual(
    calls.filter((c) => c.action === 'test').map((c) => c.path),
    [chat, responses, chat]
  )
  assert.deepEqual(Object.keys(calls.at(-1)!.proofs).sort(), [chat, responses])
})

test('changing a protocol route still invalidates all route-bound tests', async () => {
  const { edits } = await openDialog(59)
  fireEvent.click(screen.getAllByRole('button', { name: 'Channel test' })[0])
  await screen.findByText(/✓ Success/)
  const route = screen.getByLabelText('Responses')
  fireEvent.click(route)
  fireEvent.change(route, { target: { value: chat } })
  assert.equal(edits(), 0)
  assert.equal(screen.queryAllByText(/✓ Success/).length, 0)
})
