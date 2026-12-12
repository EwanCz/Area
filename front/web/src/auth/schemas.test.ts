import { describe, expect, it } from 'vitest'
import { logInSchema, signUpSchema } from './schemas'

const valid = { username: 'tristan', email: 'tristan@example.com', password: 'correct horse' }

const refusalOf = (values: Partial<typeof valid>, field: keyof typeof valid) => {
  const result = signUpSchema.safeParse({ ...valid, ...values })
  return result.success ? undefined : result.error.issues.find((issue) => issue.path[0] === field)?.message
}

// The bounds come from back/internal/users/validate.go.
describe('signUpSchema', () => {
  it.each([
    ['ab', 'signup.username.rule'],
    ['abc', undefined],
    ['a'.repeat(32), undefined],
    ['a'.repeat(33), 'signup.username.rule'],
    ['tristan.f-r_2', undefined],
    ['tristé', 'signup.username.rule'],
    ['tris tan', 'signup.username.rule'],
  ])('username %j → %s', (username, refusal) => {
    expect(refusalOf({ username }, 'username')).toBe(refusal)
  })

  it('removes the spaces around the username and the email, as the server does', () => {
    const result = signUpSchema.safeParse({ ...valid, username: '  ab_  ', email: ' a@b.c ' })
    expect(result.success && [result.data.username, result.data.email]).toEqual(['ab_', 'a@b.c'])
  })

  // An emoji is one code point for the server but two UTF-16 units for String.length.
  it.each([
    ['a'.repeat(7), 'signup.password.rule'],
    ['a'.repeat(8), undefined],
    ['a'.repeat(64), undefined],
    ['a'.repeat(65), 'signup.password.rule'],
    ['🔑'.repeat(7), 'signup.password.rule'],
    ['🔑'.repeat(8), undefined],
    ['🔑'.repeat(64), undefined],
    ['🔑'.repeat(65), 'signup.password.rule'],
  ])('password of %j → %s', (password, refusal) => {
    expect(refusalOf({ password }, 'password')).toBe(refusal)
  })

  it('keeps the spaces of the password', () => {
    const result = signUpSchema.safeParse({ ...valid, password: '  12345678  ' })
    expect(result.success && result.data.password).toBe('  12345678  ')
  })

  const emailOf = (length: number) => `${'a'.repeat(length - '@example.com'.length)}@example.com`

  it.each([
    [emailOf(254), undefined],
    [emailOf(255), 'signup.email.rule'],
    ['tristan.example.com', 'signup.email.rule'],
    ['', 'signup.email.rule'],
    // The server decides on what mail.ParseAddress accepts; the client lets it.
    ['"odd local"@example.com', undefined],
  ])('email %j → %s', (email, refusal) => {
    expect(refusalOf({ email }, 'email')).toBe(refusal)
  })
})

describe('logInSchema', () => {
  it('asks for both fields and nothing more', () => {
    expect(logInSchema.safeParse({ username: 'x', password: 'y' }).success).toBe(true)

    const empty = logInSchema.safeParse({ username: '   ', password: '' })
    expect(empty.success ? [] : empty.error.issues.map((issue) => issue.message)).toEqual([
      'login.username.required',
      'login.password.required',
    ])
  })
})
