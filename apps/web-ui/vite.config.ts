import tailwindcss from '@tailwindcss/vite'
import { devtools } from '@tanstack/devtools-vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import viteReact from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

const config = defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')

  return {
    define: {
      'import.meta.env.API_URL': JSON.stringify(env.API_URL ?? ''),
    },
    resolve: { tsconfigPaths: true },
    plugins: [
      devtools(),
      tailwindcss(),
      tanstackRouter({ target: 'react', autoCodeSplitting: true }),
      viteReact(),
    ],
    build: {
      rolldownOptions: {
        // @lexkit/editor imports react-dom/server at the top of its one bundled file,
        // for code the mail editor never reaches. Without side effects assumed, the
        // unused import drops out: ~200 kB less in the editor chunk.
        treeshake: {
          moduleSideEffects: (id) =>
            !/node_modules\/react-dom\/(server|cjs\/react-dom-server)/.test(id),
        },
      },
    },
  }
})

export default config
