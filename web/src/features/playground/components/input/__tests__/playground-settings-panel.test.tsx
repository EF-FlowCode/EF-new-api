import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../../../constants'
import type { ParameterEnabled } from '../../../types'
import { PlaygroundSettingsPanel } from '../playground-settings-panel'

function renderPanel(
  options: {
    systemPrompt?: string
    parameterEnabled?: ParameterEnabled
    onSystemPromptChange?: (value: string) => void
    onParameterEnabledChange?: (key: string, value: boolean) => void
  } = {}
) {
  return render(
    <PlaygroundSettingsPanel
      config={DEFAULT_CONFIG}
      onConfigChange={() => undefined}
      onParameterEnabledChange={
        options.onParameterEnabledChange ?? (() => undefined)
      }
      onSystemPromptChange={options.onSystemPromptChange ?? (() => undefined)}
      parameterEnabled={options.parameterEnabled ?? DEFAULT_PARAMETER_ENABLED}
      systemPrompt={options.systemPrompt ?? ''}
    />
  )
}

afterEach(() => {
  cleanup()
})

describe('PlaygroundSettingsPanel', () => {
  test('one entry holds the system prompt (default tab) and the parameters', async () => {
    const user = userEvent.setup()
    const prompts: string[] = []
    const toggles: Array<[string, boolean]> = []
    renderPanel({
      onSystemPromptChange: (value) => prompts.push(value),
      onParameterEnabledChange: (key, value) => toggles.push([key, value]),
    })

    await user.click(screen.getByRole('button', { name: 'Settings' }))
    const textarea = await screen.findByRole('textbox', {
      name: 'System prompt',
    })
    await user.type(textarea, 'B')
    assert.deepEqual(prompts, ['B'])

    await user.click(screen.getByRole('tab', { name: 'Parameters' }))
    const temperature = await screen.findByRole('switch', {
      name: 'Enable Temperature',
    })
    assert.equal(temperature.getAttribute('aria-checked'), 'false')
    await user.click(temperature)
    assert.deepEqual(toggles, [['temperature', true]])
  })

  test('the trigger shows the number of enabled parameters', () => {
    renderPanel({
      systemPrompt: 'Be brief',
      parameterEnabled: {
        ...DEFAULT_PARAMETER_ENABLED,
        temperature: true,
        seed: true,
      },
    })
    const trigger = screen.getByRole('button', { name: 'Settings' })
    assert.equal(trigger.textContent, '2')
  })

  test('without enabled parameters the trigger has no count badge', () => {
    renderPanel({ systemPrompt: 'Be brief' })
    const trigger = screen.getByRole('button', { name: 'Settings' })
    assert.equal(trigger.textContent, '')
  })
})
