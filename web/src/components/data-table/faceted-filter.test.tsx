import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { I18nextProvider } from 'react-i18next'
import { DataTableFacetedFilter } from './faceted-filter'

afterEach(cleanup)

test('business labels remain searchable verbatim even when they are translation keys', async () => {
  const i18n = createInstance()
  await i18n.init({
    lng: 'zh',
    resources: { zh: { translation: { Time: '时间' } } },
  })
  const user = userEvent.setup()
  render(
    <I18nextProvider i18n={i18n}>
      <DataTableFacetedFilter
        title='Group'
        translateOptionLabels={false}
        options={[{ value: 'Time', label: 'Time' }]}
      />
    </I18nextProvider>
  )
  await user.click(screen.getByRole('button', { name: 'Group' }))
  await user.type(screen.getByPlaceholderText('Group'), 'Time')
  assert.equal(screen.getByTitle('Time').textContent, 'Time')
  assert.equal(screen.queryByText('时间'), null)
})
