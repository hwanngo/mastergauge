---
name: next-standards
description: Use when building a Next.js (App Router) app in a mastergauge repo — server/client components, data fetching/caching, Server Actions, routing. Triggers on `next` in package.json, app/ directory, route.ts. Component rules live in the react skill; language rules in the typescript skill.
license: MIT
metadata:
  version: 0.3.0
  author: mastergauge
---

# Next.js (meta-framework)

Full standard: **`standards/frameworks/next.md`** ([online](https://github.com/hwanngo/mastergauge/blob/main/standards/frameworks/next.md)) (builds on `../../standards/frameworks/react.md` + `standards/languages/typescript.md`).
Choose Next over a Vite SPA when you need SSR/SSG/streaming/SEO/edge. Rules:

## Always
- **Server Components by default**; `'use client'` only at interactive leaves; never pass secrets/server-only code across the client boundary (it's a real trust boundary).
- **Auth = a Data Access Layer + `verifySession()`**, checked in the DAL/page, NOT in `proxy.ts` (Next 16's name for `middleware.ts`). **Neither is authorization** (CVE-2025-29927).
- **Server Actions** order: verify session → validate input (Zod) → authorize → mutate. Treat each as a public endpoint.
- **Caching is opt-in** (`fetch` and GET route handlers are uncached by default); set `revalidate`/tags deliberately. `revalidateTag` takes a second `cacheLife` argument; use `updateTag` when the user must see their own write.
- **Request APIs are async** (`params`, `searchParams`, `cookies()`, `headers()`), and every parallel-route slot needs a `default.tsx`.

## Defer
- Components/hooks/state → `../../standards/frameworks/react.md`; API contract → `../../standards/design/api-design.md`; authN/authZ → `../../standards/practices/app-security.md`; language/tsconfig → `../../standards/languages/typescript.md`.

## Done
biome/tsc/test/build green · server/client boundary clean · actions authorized · no secrets in client. See the doc.
