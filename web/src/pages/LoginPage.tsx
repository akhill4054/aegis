import { FirebaseError } from 'firebase/app'
import { AlertCircle, Loader2, ShieldCheck } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { Navigate, useLocation } from 'react-router-dom'

import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useAuth } from '@/features/auth'

interface LocationState {
  from?: string
}

function formatAuthError(error: unknown): string {
  if (error instanceof FirebaseError) {
    switch (error.code) {
      case 'auth/invalid-credential':
      case 'auth/invalid-email':
      case 'auth/user-not-found':
      case 'auth/wrong-password':
        return 'Invalid email or password.'
      case 'auth/user-disabled':
        return 'This account has been disabled.'
      case 'auth/too-many-requests':
        return 'Too many attempts. Please wait and try again.'
      case 'auth/popup-closed-by-user':
        return 'Sign-in popup was closed before completing.'
      case 'auth/unauthorized-domain':
        return 'This domain is not authorized for Firebase sign-in.'
      case 'auth/network-request-failed':
        return 'Network error. Check your connection and try again.'
      default:
        return 'Authentication failed. Please try again.'
    }
  }
  if (error instanceof Error) {
    return error.message
  }
  return 'Authentication failed. Please try again.'
}

export function LoginPage() {
  const {
    user,
    loading,
    isConfigured,
    missingEnvVars,
    sessionExpired,
    clearSessionExpired,
    signInWithEmail,
    signInWithGoogle,
  } = useAuth()
  const location = useLocation()
  const from = (location.state as LocationState | null)?.from || '/chat'

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  if (!loading && user) {
    return <Navigate to={from} replace />
  }

  const handleEmailSignIn = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    clearSessionExpired()
    setSubmitting(true)
    try {
      await signInWithEmail(email.trim(), password)
    } catch (err) {
      setError(formatAuthError(err))
    } finally {
      setSubmitting(false)
    }
  }

  const handleGoogleSignIn = async () => {
    setError(null)
    clearSessionExpired()
    setSubmitting(true)
    try {
      await signInWithGoogle()
    } catch (err) {
      setError(formatAuthError(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="bg-muted/30 flex min-h-screen items-center justify-center p-6">
      <Card className="w-full max-w-md">
        <CardHeader className="space-y-2 text-center">
          <div className="mx-auto flex items-center gap-2">
            <ShieldCheck className="text-primary size-6" aria-hidden="true" />
            <span className="text-xl font-semibold tracking-tight">Aegis</span>
          </div>
          <CardTitle className="text-lg">Sign in</CardTitle>
          <CardDescription>
            Authenticate with Firebase to access the banking assistant.
          </CardDescription>
        </CardHeader>

        <CardContent className="space-y-4">
          {!isConfigured && (
            <div
              role="alert"
              className="border-destructive/30 bg-destructive/10 text-destructive flex gap-2 rounded-md border p-3 text-xs"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <div className="space-y-1">
                <p className="font-medium">Firebase auth is not configured.</p>
                <p>
                  Set these variables in <code>web/.env.local</code> and restart Vite:{' '}
                  <code>{missingEnvVars.join(', ')}</code>.
                </p>
              </div>
            </div>
          )}

          {sessionExpired && (
            <div
              role="alert"
              className="border-border bg-muted text-foreground flex gap-2 rounded-md border p-3 text-sm"
            >
              <AlertCircle className="text-muted-foreground mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <span>Your session has expired. Please sign in again.</span>
            </div>
          )}

          {error && (
            <div
              role="alert"
              className="border-destructive/30 bg-destructive/10 text-destructive flex gap-2 rounded-md border p-3 text-sm"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <span>{error}</span>
            </div>
          )}

          <form onSubmit={handleEmailSignIn} className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="email">Email</Label>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                placeholder="you@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                disabled={!isConfigured || submitting}
                required
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="password">Password</Label>
              <Input
                id="password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={!isConfigured || submitting}
                required
              />
            </div>

            <Button
              type="submit"
              className="w-full"
              disabled={!isConfigured || submitting || loading}
            >
              {submitting && <Loader2 className="size-4 animate-spin" aria-hidden="true" />}
              Sign in with Email
            </Button>
          </form>

          <div className="relative flex items-center py-1">
            <div className="border-border flex-1 border-t" />
            <span className="text-muted-foreground px-3 text-xs uppercase">or</span>
            <div className="border-border flex-1 border-t" />
          </div>

          <Button
            type="button"
            variant="outline"
            className="w-full"
            onClick={handleGoogleSignIn}
            disabled={!isConfigured || submitting || loading}
          >
            Continue with Google
          </Button>
        </CardContent>
      </Card>
    </div>
  )
}
