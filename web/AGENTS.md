# Frontend Rules (`web/`)

- Stack: React 19 + React Compiler 1.0 (`@rolldown/plugin-babel` + `reactCompilerPreset`), TypeScript 5, Vite 8 (Rolldown), Tailwind CSS v4, Radix UI, `lucide-react`, TanStack Router, TanStack Query v5, `openapi-typescript` + `openapi-fetch`, `@dnd-kit/react`, CodeMirror 6 (lazy-loaded), `react-markdown` + `remark-gfm` + `rehype-sanitize`, Zod v4.
- Keep production runtime deps strictly MIT-compatible. Do not add `zustand`, `cmdk`, `recharts`, TipTap, or `@xyflow/react`; use React Context + `useReducer`, Radix Dialog, and responsive SVG charts.
- Never edit `web/src/gen/api.d.ts` by hand; regenerate via `go run ./tools/build gen`.
- Vite dev server proxies `/api` to `http://127.0.0.1:8080` with `changeOrigin: false` so `CrossOriginProtection` sees same-origin requests.
- Render Markdown strictly with raw HTML disabled; convert `user:<uuid>` mention links via a `remark` plugin before `rehype-sanitize`.
- Use original clean-room design tokens only (no Atlassian/Jira icons, tokens, or naming). Auto-reload gracefully on dynamic chunk `404` after deployments.
