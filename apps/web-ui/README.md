# Web UI

Frontend generated from [masb0ymas/vine](https://github.com/masb0ymas/vine) (`vite`).

## Scripts

- `pnpm --filter web-ui dev` starts the dev server (talks to `API_URL`, default `http://localhost:8080`).
- `pnpm --filter web-ui build` builds production output.
- `pnpm --filter web-ui preview` serves the built SPA locally.
- `pnpm --filter web-ui generate-routes` regenerates `src/routeTree.gen.ts`.

Environment variables are documented in `.env.example`.
