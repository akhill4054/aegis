import { LogOut, ShieldCheck } from 'lucide-react'
import { Outlet } from 'react-router-dom'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useAuth } from '@/features/auth'
import { useHealthCheck } from '@/hooks/useHealthCheck'

export function AppShell() {
  const { isSuccess, isError, isPending } = useHealthCheck()
  const { user, signOut } = useAuth()

  const userLabel = user?.email || user?.uid || 'Authenticated'

  return (
    <div className="bg-background text-foreground flex h-screen flex-col overflow-hidden">
      <header className="border-border flex h-12 shrink-0 items-center justify-between gap-4 border-b px-4">
        <div className="flex items-center gap-2">
          <ShieldCheck className="text-primary size-4" aria-hidden="true" />
          <span className="text-sm font-semibold tracking-tight">Aegis</span>
        </div>

        <div className="flex items-center gap-3">
          <Badge
            variant={isSuccess ? 'secondary' : isError ? 'destructive' : 'outline'}
            className="text-[11px] font-normal"
          >
            {isPending ? 'Checking' : isSuccess ? 'Online' : 'Offline'}
          </Badge>
          <span
            className="text-muted-foreground hidden max-w-[180px] truncate text-xs sm:inline"
            title={userLabel}
          >
            {userLabel}
          </span>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="size-7"
            aria-label="Sign out"
            onClick={() => {
              void signOut()
            }}
          >
            <LogOut className="size-3.5" aria-hidden="true" />
          </Button>
        </div>
      </header>

      <main className="flex min-h-0 flex-1 flex-col">
        <Outlet />
      </main>
    </div>
  )
}
