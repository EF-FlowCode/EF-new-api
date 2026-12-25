import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  CHANNEL_EDITOR_SECTIONS,
  CHANNEL_FORM_FIELD_SECTION,
  firstInvalidField,
  getChannelEditorSectionStatus,
  sectionOfField,
} from './channel-editor-sections'
import { CHANNEL_FORM_DEFAULT_VALUES, channelFormSchema } from './channel-form'

describe('channel editor sections', () => {
  test('every form field belongs to a tab', () => {
    const shape =
      (channelFormSchema as unknown as { _def: { schema?: { shape: object } } })
        ._def.schema?.shape ??
      (channelFormSchema as unknown as { shape: object }).shape
    for (const field of Object.keys(shape)) {
      assert.ok(
        CHANNEL_EDITOR_SECTIONS.includes(
          CHANNEL_FORM_FIELD_SECTION[
            field as keyof typeof CHANNEL_FORM_FIELD_SECTION
          ]
        ),
        field
      )
    }
  })

  test('the first invalid field follows tab order, then on-screen order', () => {
    assert.equal(
      firstInvalidField({ remark: {}, model_mapping: {}, models: {} }),
      'models'
    )
    assert.equal(
      firstInvalidField({ remark: {}, status_code_mapping: {} }),
      'status_code_mapping'
    )
    assert.equal(firstInvalidField({ proxy: {}, tag: {} }), 'proxy')
    assert.equal(firstInvalidField({}), undefined)
    assert.equal(sectionOfField('rate_limit'), 'routing')
  })

  test('status: errors first, then incomplete connection, then configured tabs', () => {
    const values = {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'n',
      models: 'm',
      key: 'k',
    }
    let status = getChannelEditorSectionStatus(values, {}, false)
    assert.equal(status.connection.state, 'configured')
    assert.equal(status.routing.state, 'default')
    assert.equal(status.other.state, 'default')

    status = getChannelEditorSectionStatus({ ...values, key: '' }, {}, false)
    assert.equal(status.connection.state, 'incomplete')
    // Editing keeps the saved key, so an empty key box is complete.
    status = getChannelEditorSectionStatus({ ...values, key: '' }, {}, true)
    assert.equal(status.connection.state, 'configured')

    status = getChannelEditorSectionStatus(
      { ...values, tag: 'x', proxy: 'bad' },
      { proxy: { message: 'invalid' } },
      true
    )
    assert.equal(status.other.state, 'error')
    assert.equal(status.other.errorCount, 1)
    status = getChannelEditorSectionStatus({ ...values, tag: 'x' }, {}, true)
    assert.equal(status.other.state, 'configured')
  })
})
