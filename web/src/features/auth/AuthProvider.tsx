import { useQueryClient } from '@tanstack/react-query'
import {
  GoogleAuthProvider,
  onIdTokenChanged,
  signInWithEmailAndPassword,
  signInWithPopup,
  signOut as firebaseSignOut,
  type User,
} from 'firebase/auth'
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'

import {
  setAuthTokenProvider,
  setUnauthorizedHandler,
} from '@/lib/api-client'
import { isFirebaseConfigured, missingFirebaseEnvVars } from '@/lib/env'
import { firebaseAuth } from '@/lib/firebase'
import { AuthContext, type AuthContextValue } from './auth-context'

export interface AuthProviderProps {
  children: ReactNode
}

export function AuthProvider({ children }: AuthProviderProps) {
  const queryClient = useQueryClient()
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState<boolean>(isFirebaseConfigured)
  const [sessionExpired, setSessionExpired] = useState(false)
  const handlingUnauthorizedRef = useRef(false)

  const handleExpiredSession = useCallback(async () => {
    if (handlingUnauthorizedRef.current) {
      return
    }
    handlingUnauthorizedRef.current = true
    try {
      setSessionExpired(true)
      queryClient.clear()
      if (firebaseAuth?.currentUser) {
        await firebaseSignOut(firebaseAuth)
      }
      setUser(null)
    } finally {
      handlingUnauthorizedRef.current = false
    }
  }, [queryClient])

  useEffect(() => {
    if (!firebaseAuth) {
      setAuthTokenProvider(null)
      setUnauthorizedHandler(null)
      return
    }

    const auth = firebaseAuth

    setAuthTokenProvider(async (options) => {
      const currentUser = auth.currentUser
      if (!currentUser) {
        return null
      }
      try {
        // Firebase SDK caches ID tokens (~1h TTL) and automatically refreshes
        // them when expired or close to expiry. forceRefresh bypasses the cache.
        return await currentUser.getIdToken(options?.forceRefresh ?? false)
      } catch {
        await handleExpiredSession()
        return null
      }
    })

    setUnauthorizedHandler(async () => {
      await handleExpiredSession()
    })

    const unsubscribe = onIdTokenChanged(auth, (nextUser) => {
      setUser(nextUser)
      setLoading(false)
      if (nextUser) {
        setSessionExpired(false)
      }
    })

    return () => {
      unsubscribe()
      setAuthTokenProvider(null)
      setUnauthorizedHandler(null)
    }
  }, [handleExpiredSession])

  const signInWithEmail = useCallback(async (email: string, password: string) => {
    if (!firebaseAuth) {
      throw new Error('Firebase authentication is not configured.')
    }
    setSessionExpired(false)
    await signInWithEmailAndPassword(firebaseAuth, email, password)
  }, [])

  const signInWithGoogle = useCallback(async () => {
    if (!firebaseAuth) {
      throw new Error('Firebase authentication is not configured.')
    }
    setSessionExpired(false)
    const provider = new GoogleAuthProvider()
    await signInWithPopup(firebaseAuth, provider)
  }, [])

  const signOut = useCallback(async () => {
    setSessionExpired(false)
    queryClient.clear()
    if (firebaseAuth) {
      await firebaseSignOut(firebaseAuth)
    }
    setUser(null)
  }, [queryClient])

  const clearSessionExpired = useCallback(() => {
    setSessionExpired(false)
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      loading,
      isConfigured: isFirebaseConfigured,
      missingEnvVars: missingFirebaseEnvVars,
      sessionExpired,
      clearSessionExpired,
      signInWithEmail,
      signInWithGoogle,
      signOut,
    }),
    [
      user,
      loading,
      sessionExpired,
      clearSessionExpired,
      signInWithEmail,
      signInWithGoogle,
      signOut,
    ],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
