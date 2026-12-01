function normalizeBaseUrl(raw: string | undefined): string {
  const trimmed = raw?.trim()
  if (!trimmed) {
    return '/api'
  }
  return trimmed.replace(/\/+$/, '')
}

function readOptionalEnv(raw: string | undefined): string {
  return raw?.trim() ?? ''
}

const firebaseConfig = {
  apiKey: readOptionalEnv(import.meta.env.VITE_FIREBASE_API_KEY),
  authDomain: readOptionalEnv(import.meta.env.VITE_FIREBASE_AUTH_DOMAIN),
  projectId: readOptionalEnv(import.meta.env.VITE_FIREBASE_PROJECT_ID),
  appId: readOptionalEnv(import.meta.env.VITE_FIREBASE_APP_ID),
} as const

export const missingFirebaseEnvVars = (
  [
    ['VITE_FIREBASE_API_KEY', firebaseConfig.apiKey],
    ['VITE_FIREBASE_AUTH_DOMAIN', firebaseConfig.authDomain],
    ['VITE_FIREBASE_PROJECT_ID', firebaseConfig.projectId],
    ['VITE_FIREBASE_APP_ID', firebaseConfig.appId],
  ] as const
)
  .filter(([, value]) => value.length === 0)
  .map(([key]) => key)

export const isFirebaseConfigured = missingFirebaseEnvVars.length === 0

export const env = {
  apiBaseUrl: normalizeBaseUrl(import.meta.env.VITE_API_BASE_URL),
  firebase: firebaseConfig,
} as const
