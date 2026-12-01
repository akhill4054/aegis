import { getApp, getApps, initializeApp, type FirebaseApp } from 'firebase/app'
import { getAuth, type Auth } from 'firebase/auth'

import { env, isFirebaseConfigured } from '@/lib/env'

let firebaseApp: FirebaseApp | null = null
let firebaseAuth: Auth | null = null

if (isFirebaseConfigured) {
  firebaseApp = getApps().length > 0 ? getApp() : initializeApp(env.firebase)
  firebaseAuth = getAuth(firebaseApp)
}

export { firebaseApp, firebaseAuth }
