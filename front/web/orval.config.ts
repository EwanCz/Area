import { defineConfig } from 'orval'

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
