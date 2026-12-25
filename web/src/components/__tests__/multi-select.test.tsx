/*
 * eflow: MultiSelect (site-wide). Upstream capabilities ported to the cmdk
 * version — batch paste / typed separators with allowCreate, the create item,
 * hints, icons, capped chips, copy on chip click, disabled — plus the plain
 * usage of the existing call sites (groups, token model limits, deployment
 * locations, customer tiers, web group access), which pass no new props.
 * Adapted from upstream web/src/components/multi-select/__tests__/*.
 */
import { useState } from 'react'
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { MultiSelect, type Option } from '../multi-select'

afterEach(() => cleanup())

const letters: Option[] = [
  { value: 'a', label: 'a' },
  { value: 'c', label: 'c' },
]

function Fixture(props: {
  options?: Option[]
  initialSelected?: string[]
  allowCreate?: boolean
  disabled?: boolean
  maxVisibleChips?: number
  createLabel?: string
  placeholder?: string
}) {
  const [selected, setSelected] = useState(props.initialSelected ?? [])
  return (
    <>
      <MultiSelect
        options={props.options ?? letters}
        selected={selected}
        onChange={setSelected}
        allowCreate={props.allowCreate}
        disabled={props.disabled}
        maxVisibleChips={props.maxVisibleChips}
        createLabel={props.createLabel}
        placeholder={props.placeholder}
      />
      <output aria-label='Selected values'>{selected.join(',')}</output>
    </>
  )
}

function selectedValues() {
  return screen.getByLabelText('Selected values').textContent
}

function input() {
  return screen.getByRole('combobox') as HTMLInputElement
}

const CHIP_LABEL = '[data-slot=badge] span'

describe('multi-select batch input (allowCreate)', () => {
  for (const text of ['a,b,c', 'a，b，c', 'a\nb\nc', 'a\r\nb\r\nc']) {
    test(`adds every pasted value including the last one: ${JSON.stringify(text)}`, async () => {
      const user = userEvent.setup()
      render(<Fixture allowCreate />)
      await user.click(input())
      await user.paste(text)
      assert.equal(selectedValues(), 'a,b,c')
      assert.equal(input().value, '')
      assert.equal(document.activeElement, input())
    })
  }

  test('keeps existing values and skips duplicates, blanks and trailing separators', async () => {
    const user = userEvent.setup()
    render(<Fixture allowCreate initialSelected={['existing', 'a']} />)
    await user.click(input())
    await user.paste(' a,, b，b\r\nc, ')
    assert.equal(selectedValues(), 'existing,a,b,c')
    assert.equal(input().value, '')
  })

  test('a pasted batch replaces the selected draft text and keeps the text around it', async () => {
    const user = userEvent.setup()
    render(<Fixture allowCreate />)
    await user.type(input(), 'model-old-end')
    input().setSelectionRange(6, 9)
    await user.paste('a,b')
    assert.equal(selectedValues(), 'model-a,b-end')
    assert.equal(input().value, '')
  })

  test('the last typed value stays a draft until a separator is typed', async () => {
    const user = userEvent.setup()
    render(<Fixture allowCreate />)
    await user.type(input(), 'a,b,c')
    assert.equal(selectedValues(), 'a,b')
    assert.equal(input().value, 'c')
    await user.type(input(), ',')
    assert.equal(selectedValues(), 'a,b,c')
    assert.equal(input().value, '')
  })

  test('a single pasted value stays a search and can be picked from the list', async () => {
    const user = userEvent.setup()
    render(<Fixture allowCreate />)
    await user.click(input())
    await user.paste('c')
    assert.equal(selectedValues(), '')
    assert.equal(input().value, 'c')
    await user.click(screen.getByRole('option', { name: 'c' }))
    assert.equal(selectedValues(), 'c')
    assert.equal(input().value, '')
  })

  test('Enter adds a typed value that matches no option, through the create item', async () => {
    const user = userEvent.setup()
    render(<Fixture allowCreate createLabel='Add custom model "{{value}}"' />)
    await user.type(input(), 'my-model')
    assert.ok(
      screen.getByRole('option', { name: 'Add custom model "my-model"' })
    )
    await user.keyboard('{Enter}')
    assert.equal(selectedValues(), 'my-model')
    assert.equal(input().value, '')
  })

  test('without allowCreate pasted text is only a search and no create item shows', async () => {
    const user = userEvent.setup()
    render(<Fixture />)
    await user.click(input())
    await user.paste('a,b,c')
    assert.equal(selectedValues(), '')
    assert.equal(input().value, 'a,b,c')
    assert.equal(screen.queryByRole('option', { name: /Add/ }), null)
  })

  test('a disabled control adds nothing and cannot be removed from', async () => {
    const user = userEvent.setup()
    render(<Fixture allowCreate disabled initialSelected={['a']} />)
    assert.equal(input().disabled, true)
    await user.click(input())
    await user.paste('x,y')
    assert.equal(selectedValues(), 'a')
    assert.equal(
      (screen.getByRole('button', { name: 'Remove' }) as HTMLButtonElement)
        .disabled,
      true
    )
    assert.equal(screen.queryByRole('option'), null)
  })
})

describe('multi-select options', () => {
  test('hinted options show the hint in the list and mark their chip without renaming it', async () => {
    const user = userEvent.setup()
    render(
      <MultiSelect
        options={[
          { value: 'alias', label: 'alias', hint: 'Redirects to upstream' },
          { value: 'plain', label: 'plain' },
        ]}
        selected={['alias', 'plain']}
        onChange={() => undefined}
        copyChipOnClick
      />
    )
    assert.ok(screen.getByRole('button', { name: 'alias' }))
    const markers = screen.getAllByTitle('Redirects to upstream')
    assert.equal(markers.length, 1)
    assert.equal(markers[0].getAttribute('aria-hidden'), 'true')

    await user.click(input())
    const alias = screen.getByRole('option', { name: /^alias/ })
    assert.match(alias.textContent ?? '', /Redirects to upstream/)
    const plain = screen.getByRole('option', { name: 'plain' })
    assert.doesNotMatch(plain.textContent ?? '', /Redirects to upstream/)
  })

  test('option icons show on chips and in the list without changing names', async () => {
    const user = userEvent.setup()
    render(
      <MultiSelect
        options={[
          {
            value: 'doubao',
            label: 'Doubao',
            icon: <span data-testid='icon-doubao' />,
          },
          { value: 'plain', label: 'plain' },
        ]}
        selected={['doubao']}
        onChange={() => undefined}
      />
    )
    const chipIcon = screen.getByTestId('icon-doubao')
    assert.equal(chipIcon.parentElement?.getAttribute('aria-hidden'), 'true')
    assert.ok(screen.getByText('Doubao'))

    await user.click(input())
    const option = screen.getByRole('option', { name: 'Doubao' })
    assert.ok(within(option).getByTestId('icon-doubao'))
    assert.equal(
      within(screen.getByRole('option', { name: 'plain' })).queryByTestId(
        /icon-/
      ),
      null
    )
  })

  test('maxVisibleChips hides the rest behind "+N more" and can collapse again', async () => {
    const user = userEvent.setup()
    const options = ['m1', 'm2', 'm3', 'm4', 'm5'].map((value) => ({
      value,
      label: value,
    }))
    render(
      <Fixture
        options={options}
        initialSelected={options.map((option) => option.value)}
        maxVisibleChips={2}
      />
    )
    assert.ok(screen.getByText('m2'))
    assert.equal(screen.queryByText('m3'), null)
    await user.click(screen.getByRole('button', { name: '+3 more' }))
    assert.ok(screen.getByText('m5'))
    await user.click(screen.getByRole('button', { name: 'Collapse' }))
    assert.equal(screen.queryByText('m5'), null)

    // A hidden value can still be removed from the list.
    await user.click(input())
    await user.click(screen.getByRole('option', { name: 'm5' }))
    assert.equal(selectedValues(), 'm1,m2,m3,m4')
  })
})

describe('multi-select plain usage of the existing call sites', () => {
  const groups: Option[] = [
    { value: 'default', label: 'default' },
    { value: 'vip', label: 'vip' },
    { value: 'svip', label: 'svip' },
  ]

  test('picks options from the list, marks them and toggles them off again', async () => {
    const user = userEvent.setup()
    render(<Fixture options={groups} placeholder='Select groups' />)
    assert.equal(input().getAttribute('placeholder'), 'Select groups')
    // The placeholder also names the input (FormLabel is not linked to it).
    assert.equal(
      screen.getByRole('combobox', { name: 'Select groups' }),
      input()
    )

    await user.click(input())
    await user.click(screen.getByRole('option', { name: 'vip' }))
    await user.click(screen.getByRole('option', { name: 'default' }))
    assert.equal(selectedValues(), 'vip,default')
    assert.equal(
      screen.getByRole('option', { name: 'vip' }).getAttribute('data-checked'),
      'true'
    )
    assert.equal(input().getAttribute('placeholder'), '')

    await user.click(screen.getByRole('option', { name: 'vip' }))
    assert.equal(selectedValues(), 'default')
  })

  test('chip remove buttons and Backspace on an empty input remove values', async () => {
    const user = userEvent.setup()
    render(
      <Fixture options={groups} initialSelected={['default', 'vip', 'svip']} />
    )
    await user.click(screen.getAllByRole('button', { name: 'Remove' })[0])
    assert.equal(selectedValues(), 'vip,svip')
    await user.click(input())
    await user.keyboard('{Backspace}')
    assert.equal(selectedValues(), 'vip')
  })

  test('searches by label as well as by value and shows the label on chips', async () => {
    const user = userEvent.setup()
    render(
      <Fixture
        options={[
          { value: 'us-east', label: 'Virginia (US)' },
          { value: 'eu-west', label: 'Dublin (EU)' },
        ]}
      />
    )
    await user.type(input(), 'dublin')
    assert.equal(screen.queryByRole('option', { name: 'Virginia (US)' }), null)
    await user.keyboard('{Enter}')
    assert.equal(selectedValues(), 'eu-west')
    assert.ok(screen.getByText('Dublin (EU)', { selector: CHIP_LABEL }))
  })

  test('a selected value that is not an option still shows as a chip and in the list', async () => {
    const user = userEvent.setup()
    render(<Fixture options={groups} initialSelected={['legacy']} />)
    assert.ok(screen.getByText('legacy', { selector: CHIP_LABEL }))
    await user.click(input())
    assert.ok(screen.getByRole('option', { name: 'legacy' }))
  })

  test('a search that matches nothing says so and Enter adds nothing', async () => {
    const user = userEvent.setup()
    render(<Fixture options={groups} />)
    await user.type(input(), 'zzz')
    assert.ok(screen.getByText('No matching items'))
    await user.keyboard('{Enter}')
    assert.equal(selectedValues(), '')
  })

  test('a parent that ignores onChange keeps the selection unchanged', async () => {
    const user = userEvent.setup()
    render(
      <MultiSelect
        options={groups}
        selected={['default']}
        onChange={() => undefined}
      />
    )
    await user.click(input())
    await user.click(screen.getByRole('option', { name: 'vip' }))
    assert.equal(screen.getAllByRole('button', { name: 'Remove' }).length, 1)
    assert.equal(
      screen.getByRole('option', { name: 'vip' }).getAttribute('data-checked'),
      null
    )
  })
})
