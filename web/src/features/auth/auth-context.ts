import type { User } from 'firebase/auth'
import { createContext } from 'react'

export interface AuthContextValue {
  user: User | null
  loading: boolean
  isConfigured: boolean
  missingEnvVars: readonly string[]
  sessionExpired: boolean
  clearSessionExpired: () => void
  signInWithEmail: (email: string, password: string) => Promise<void>
  signInWithGoogle: () => Promise<void>
  signOut: () => Promise<void>
}

export const AuthContext = createContext<AuthContextValue | null>(null)
