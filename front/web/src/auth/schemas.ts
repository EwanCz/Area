import * as z from 'zod/mini'

// The server counts characters as Unicode code points (utf8.RuneCountInString);
// String.length counts UTF-16 units, so one emoji would count twice.
const codePoints = (value: string) => Array.from(value).length

/**
 * The rules of `back/internal/users/validate.go`, checked before sending. The
 * email check is looser than the server's on purpose: the client never refuses
 * an address the server would accept, and the server's 422 says the rest.
 * Each message is a translation key.
 */
export const signUpSchema = z.object({
  username: z.string().check(z.trim(), z.regex(/^[A-Za-z0-9_.-]{3,32}$/, 'signup.username.rule')),
  email: z
    .string()
    .check(
      z.trim(),
      z.refine((email) => email.includes('@') && codePoints(email) <= 254, 'signup.email.rule'),
    ),
  password: z.string().check(
    z.refine((password) => {
      const length = codePoints(password)
      return length >= 8 && length <= 64
    }, 'signup.password.rule'),
  ),
})

export type SignUpValues = z.input<typeof signUpSchema>

/** Logging in checks nothing but presence: the server says whether it matches. */
export const logInSchema = z.object({
  username: z.string().check(z.trim(), z.minLength(1, 'login.username.required')),
  password: z.string().check(z.minLength(1, 'login.password.required')),
})

export type LogInValues = z.input<typeof logInSchema>

/** Asking for a new confirmation link takes the email, checked as at sign-up. */
export const resendSchema = z.object({ email: signUpSchema.shape.email })

export type ResendValues = z.input<typeof resendSchema>
