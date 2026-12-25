import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { isAccountPasswordLengthValid } from '@/lib/password-policy'
import {
  evaluatePasswordStrength,
  getPasswordConfirmationState,
} from './password-strength-utils'

describe('password length requirement (eflow 8–20)', () => {
  test('meter and submit validation agree on the 8–20 character limit', () => {
    for (const [password, accepted] of [
      ['a'.repeat(7), false],
      ['a'.repeat(8), true],
      ['a'.repeat(20), true],
      ['a'.repeat(21), false],
      ['🔒'.repeat(8), true],
      ['🔒'.repeat(20), true],
      ['🔒'.repeat(21), false],
      ['界'.repeat(20), true],
    ] as const) {
      assert.equal(
        evaluatePasswordStrength(password).meetsRequirements,
        accepted,
        password
      )
      assert.equal(isAccountPasswordLengthValid(password), accepted, password)
    }
  })

  test('counts an emoji as one character like the backend validator', () => {
    const result = evaluatePasswordStrength('🔒'.repeat(20))
    assert.equal(result.characterCount, 20)
    assert.equal(result.lengthState, 'valid')
    assert.equal(
      evaluatePasswordStrength('a'.repeat(21)).lengthState,
      'too-long'
    )
  })

  test('composition hints never block a password', () => {
    for (const password of ['alllowercase', 'ALLUPPERCASE', '12345678']) {
      assert.equal(evaluatePasswordStrength(password).meetsRequirements, true)
    }
  })
})

describe('password strength score', () => {
  test('empty and too-short passwords', () => {
    const empty = evaluatePasswordStrength('')
    assert.equal(empty.score, 0)
    assert.equal(empty.labelKey, 'Password strength empty')
    assert.ok(empty.rules.every((rule) => !rule.met))
    const short = evaluatePasswordStrength('Ab1!')
    assert.equal(short.score, 1)
    assert.equal(short.lengthState, 'too-short')
  })

  test('rates mainly by length', () => {
    for (const [password, label] of [
      ['moonlight', 'Password strength weak'],
      ['Moonlight', 'Password strength fair'],
      ['alllowercase', 'Password strength fair'],
      ['Forest7!Lake', 'Password strength good'],
      ['moonlightharbor', 'Password strength good'],
      ['xK9#q2345Lm!vT7pRz', 'Password strength strong'],
      ['correcthorsebatterys', 'Password strength strong'],
    ] as const) {
      const result = evaluatePasswordStrength(password)
      assert.equal(result.guessable, false, password)
      assert.equal(result.labelKey, label, password)
    }
  })

  test('whole-password guesses are weak, partial matches are not', () => {
    for (const password of [
      'Password123!',
      '12345678',
      'qwertyui',
      'aaaaaaaa',
      '87654321',
    ]) {
      const result = evaluatePasswordStrength(password)
      assert.equal(result.guessable, true, password)
      assert.equal(result.score, 1, password)
    }
    assert.equal(evaluatePasswordStrength('admin forest lake').guessable, false)
  })
})

test('password confirmation state', () => {
  assert.equal(getPasswordConfirmationState('secret12', ''), 'empty')
  assert.equal(getPasswordConfirmationState('secret12', 'secret12'), 'match')
  assert.equal(getPasswordConfirmationState('secret12', 'secret1'), 'mismatch')
})
