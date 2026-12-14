interface Request<T> {
  data: T | undefined
  error: unknown
  mutate: () => unknown
}

/**
 * Two requests a screen shows only together: their data once both arrived, the
 * error of the first one still missing (the first request's wins), and a retry
 * of both.
 */
export const together = <A, B>(a: Request<A>, b: Request<B>) => ({
  data: a.data !== undefined && b.data !== undefined ? ([a.data, b.data] as const) : undefined,
  error: a.data === undefined ? a.error : b.data === undefined ? b.error : undefined,
  retry: () => {
    void a.mutate()
    void b.mutate()
  },
})
