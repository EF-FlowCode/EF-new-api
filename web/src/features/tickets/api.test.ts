import { AxiosError, AxiosHeaders, type AxiosAdapter } from 'axios'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { api, type ApiRequestConfig } from '@/lib/api'
import {
  assignTicket,
  exportTicketInvoices,
  fetchTickets,
  fetchTicketStaff,
} from './api'

const originalAdapter = api.defaults.adapter
afterEach(() => {
  api.defaults.adapter = originalAdapter
})

test('invoice title search uses server pagination, encoded input and owned cancellation', async () => {
  const controller = new AbortController()
  const seen: string[] = []
  const adapter: AxiosAdapter = async (config) => {
    seen.push(config.url || '')
    assert.equal(config.signal, controller.signal)
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      data: { success: true, data: { items: [], total: 0 } },
    }
  }
  api.defaults.adapter = adapter
  await fetchTickets(
    {
      page: 2,
      pageSize: 20,
      admin: true,
      type: 'invoice',
      companyName: ' 大学 & 医院 ',
    },
    controller.signal
  )
  const url = new URL(seen[0], 'http://test')
  assert.equal(url.pathname, '/api/ticket/admin')
  assert.equal(url.searchParams.get('company_name'), '大学 & 医院')
  assert.equal(url.searchParams.get('p'), '2')
  await fetchTickets(
    { page: 1, pageSize: 20, companyName: 'private' },
    controller.signal
  )
  assert.equal(
    new URL(seen[1], 'http://test').searchParams.has('company_name'),
    false
  )
})

function captureListUrls(): string[] {
  const seen: string[] = []
  api.defaults.adapter = async (config) => {
    seen.push(config.url || '')
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      data: { success: true, data: { items: [], total: 0 } },
    }
  }
  return seen
}

test('scope goes to the admin list only and is omitted for the role default', async () => {
  const seen = captureListUrls()
  await fetchTickets({
    page: 1,
    pageSize: 10,
    admin: true,
    scope: 'unassigned',
  })
  await fetchTickets({ page: 1, pageSize: 10, admin: true })
  await fetchTickets({ page: 1, pageSize: 10, scope: 'mine' })

  const adminUrl = new URL(seen[0], 'http://test')
  assert.equal(adminUrl.pathname, '/api/ticket/admin')
  assert.equal(adminUrl.searchParams.get('scope'), 'unassigned')
  assert.equal(new URL(seen[1], 'http://test').searchParams.has('scope'), false)
  const selfUrl = new URL(seen[2], 'http://test')
  assert.equal(selfUrl.pathname, '/api/ticket/self')
  assert.equal(selfUrl.searchParams.has('scope'), false)
})

test('keyword search is trimmed, encoded and sent to the admin list only', async () => {
  const seen = captureListUrls()
  await fetchTickets({
    page: 1,
    pageSize: 10,
    admin: true,
    keyword: ' 退款 & 123 ',
  })
  await fetchTickets({ page: 1, pageSize: 10, admin: true, keyword: '   ' })
  await fetchTickets({ page: 1, pageSize: 10, keyword: 'private' })

  assert.equal(
    new URL(seen[0], 'http://test').searchParams.get('keyword'),
    '退款 & 123'
  )
  assert.equal(
    new URL(seen[1], 'http://test').searchParams.has('keyword'),
    false
  )
  assert.equal(
    new URL(seen[2], 'http://test').searchParams.has('keyword'),
    false
  )
})

test('assign sends the new and the expected assignee and returns the updated ticket', async () => {
  const configs: ApiRequestConfig[] = []
  api.defaults.adapter = async (config) => {
    configs.push(config as ApiRequestConfig)
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      data: { success: true, data: { ticket: { id: 7, assignee_id: 22 } } },
    }
  }

  const ticket = await assignTicket(7, 22, 0)
  // 取消指派：新负责人为 0，期望值是页面上看到的当前负责人
  await assignTicket(7, 0, 22)

  assert.equal(ticket?.assignee_id, 22)
  assert.equal(configs[0]?.method, 'put')
  assert.equal(configs[0]?.url, '/api/ticket/admin/7/assign')
  assert.deepEqual(JSON.parse(String(configs[0]?.data)), {
    assignee_id: 22,
    expected_assignee_id: 0,
  })
  assert.deepEqual(JSON.parse(String(configs[1]?.data)), {
    assignee_id: 0,
    expected_assignee_id: 22,
  })
  // 失败提示由调用方负责，不走全局拦截器
  assert.equal(configs[0]?.skipBusinessError, true)
  assert.equal(configs[0]?.skipErrorNotification, true)
})

test('assign rejects with the backend message when the ticket was taken first', async () => {
  api.defaults.adapter = async (config) => ({
    config,
    status: 200,
    statusText: 'OK',
    headers: new AxiosHeaders(),
    data: {
      success: false,
      message: 'Ticket has already been assigned by another staff',
    },
  })

  await assert.rejects(assignTicket(7, 22, 0), /already been assigned/)
})

test('staff list comes from the staff endpoint and an empty body is an empty list', async () => {
  const configs: ApiRequestConfig[] = []
  let data: unknown = [{ id: 22, username: 'cs_bob', role: 5 }]
  api.defaults.adapter = async (config) => {
    configs.push(config as ApiRequestConfig)
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      data: { success: true, data },
    }
  }

  assert.deepEqual(await fetchTicketStaff(), [
    { id: 22, username: 'cs_bob', role: 5 },
  ])
  data = null
  assert.deepEqual(await fetchTicketStaff(), [])

  assert.equal(configs[0]?.method, 'get')
  assert.equal(configs[0]?.url, '/api/ticket/admin/staff')
  assert.equal(configs[0]?.skipBusinessError, true)
  assert.equal(configs[0]?.skipErrorNotification, true)
})

test('export sends selected IDs once and accepts only a nonempty XLSX response', async () => {
  let calls = 0
  const blob = new Blob(['fixture'], {
    type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  })
  api.defaults.adapter = async (config) => {
    calls++
    assert.equal(config.method, 'post')
    assert.equal(config.url, '/api/ticket/admin/invoice-export')
    assert.deepEqual(JSON.parse(config.data), { ids: [2, 7] })
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders({
        'content-type': blob.type,
        'content-disposition':
          'attachment; filename="invoice-requests-20260928-120000.xlsx"',
      }),
      data: blob,
    }
  }
  const result = await exportTicketInvoices([2, 7])
  assert.equal(calls, 1)
  assert.equal(result.blob, blob)
  assert.equal(result.filename, 'invoice-requests-20260928-120000.xlsx')
})

test('JSON errors, HTTP failures and HTML fallbacks are never downloaded as invoices', async () => {
  for (const status of [200, 400]) {
    api.defaults.adapter = async (config) => {
      const response = {
        config,
        status,
        statusText: 'error',
        headers: new AxiosHeaders({ 'content-type': 'application/json' }),
        data: new Blob(
          [
            JSON.stringify({
              success: false,
              message:
                'Selected invoices are missing or incomplete; refresh the list and try again',
            }),
          ],
          { type: 'application/json' }
        ),
      }
      if (status >= 400)
        throw new AxiosError('failed', '', config, undefined, response)
      return response
    }
    await assert.rejects(
      exportTicketInvoices([1]),
      /Selected invoices are missing/
    )
  }
  api.defaults.adapter = async (config) => ({
    config,
    status: 200,
    statusText: 'OK',
    headers: new AxiosHeaders({ 'content-type': 'text/html' }),
    data: new Blob(['<html>fallback</html>'], { type: 'text/html' }),
  })
  await assert.rejects(exportTicketInvoices([1]), /Failed to export invoices/)
})
