import { defineConfig } from 'orval'

// Same options as front/web/orval.config.ts: the generated client is the same
// code on both clients, only the mutator differs.
export default defineConfig({
  area: {
    input: '../../back/openapi.yaml',
    output: {
      mode: 'tags-split',
      target: 'src/api/generated',
      client: 'swr',
      httpClient: 'fetch',
      clean: true,
      baseUrl: { getBaseUrlFromSpecification: true },
      override: {
        fetch: { includeHttpResponseReturnType: false },
        mutator: {
          path: 'src/api/fetcher.ts',
          name: 'apiFetch',
        },
      },
    },
  },
})
