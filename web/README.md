# Aegis Web

React + Vite + TypeScript frontend foundation for Aegis.

## Stack

- React 19 + Vite + TypeScript
- Tailwind CSS v4 + shadcn/ui + Lucide icons
- TanStack Query
- React Router
- Firebase Authentication (Web SDK)
- Recharts

## Setup

```sh
cd web
npm install
cp .env.example .env.local
# Fill in VITE_FIREBASE_* values from Firebase Console
npm run dev
```

Never place server secrets in `VITE_*` variables—Vite embeds them in the client bundle. Firebase Web config values (`apiKey`, `authDomain`, `projectId`, `appId`) are public client identifiers protected by Firebase Auth settings and Authorized Domains.

## Environment Variables

- `VITE_API_BASE_URL`: API base URL used by browser requests (defaults to `/api` for the Vite dev proxy).
- `API_PROXY_TARGET`: Server-only target for the Vite `/api` dev proxy (defaults to `http://127.0.0.1:8080`).
- `VITE_FIREBASE_API_KEY`: Firebase Web app API key.
- `VITE_FIREBASE_AUTH_DOMAIN`: Firebase Auth domain (e.g., `<project-id>.firebaseapp.com`).
- `VITE_FIREBASE_PROJECT_ID`: Firebase / Google Cloud project ID (should match `GOOGLE_CLOUD_PROJECT` on the backend).
- `VITE_FIREBASE_APP_ID`: Firebase Web app ID.

## Scripts

- `npm run dev` — start the Vite dev server with `/api` proxied to the Go/Gin backend.
- `npm run build` — run TypeScript checks (`tsc -b`) and build for production.
- `npm run lint` — run `oxlint`.
- `npm run preview` — preview the production build.
