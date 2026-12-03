import {
  BarChart3,
  LogOut,
  MessageSquare,
  Search,
  ShieldCheck,
} from 'lucide-react'
import { NavLink, Outlet } from 'react-router-dom'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useAuth } from '@/features/auth'
import { useHealthCheck } from '@/hooks/useHealthCheck'
import { cn } from '@/lib/utils'

const navItems = [
  { to: '/chat', label: 'Chat', icon: MessageSquare },
  { to: '/search', label: 'Search', icon: Search },
  { to: '/evaluation', label: 'Evaluation', icon: BarChart3 },
] as const

export function AppShell() {
  const { isSuccess, isError, isPending } = useHealthCheck()
  const { user, signOut } = useAuth()

  const userLabel = user?.email || user?.uid || 'Authenticated'

  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col md:h-screen md:flex-row md:overflow-hidden">
      <aside className="bg-sidebar border-sidebar-border flex w-full shrink-0 flex-col border-b md:w-60 md:border-r md:border-b-0">
        <div className="border-sidebar-border flex h-14 items-center gap-2 border-b px-4">
          <ShieldCheck className="text-primary size-5" aria-hidden="true" />
          <span className="text-base font-semibold tracking-tight">Aegis</span>
        </div>

        <nav
          aria-label="Primary"
          className="flex flex-row gap-1 overflow-x-auto p-3 md:flex-col"
        >
          {navItems.map(({ to, label, icon: Icon }) => (
            <Button
              key={to}
              asChild
              variant="ghost"
              className="justify-start"
            >
              <NavLink
                to={to}
                className={({ isActive }) =>
                  cn(
                    isActive
                      ? 'bg-sidebar-accent text-sidebar-accent-foreground'
                      : 'text-sidebar-foreground/80',
                  )
                }
              >
                <Icon className="size-4" aria-hidden="true" />
                <span>{label}</span>
              </NavLink>
            </Button>
          ))}
        </nav>

        <div className="border-sidebar-border mt-auto hidden flex-col gap-3 border-t p-4 text-xs md:flex">
          <div className="flex items-center justify-between">
            <span className="text-muted-foreground">API status</span>
            <Badge variant={isSuccess ? 'secondary' : isError ? 'destructive' : 'outline'}>
              {isPending ? 'Checking' : isSuccess ? 'Online' : 'Offline'}
            </Badge>
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-muted-foreground truncate" title={userLabel}>
              {userLabel}
            </span>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-7 shrink-0"
              aria-label="Sign out"
              onClick={() => {
                void signOut()
              }}
            >
              <LogOut className="size-3.5" aria-hidden="true" />
            </Button>
          </div>
        </div>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="border-border flex h-14 items-center justify-between gap-3 border-b px-6">
          <span className="text-muted-foreground text-sm">
            Zero-Trust Banking Assistant
          </span>
          <div className="flex items-center gap-2 md:hidden">
            <Badge
              variant={isSuccess ? 'secondary' : isError ? 'destructive' : 'outline'}
            >
              {isPending ? 'Checking' : isSuccess ? 'API Online' : 'API Offline'}
            </Badge>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-8"
              aria-label="Sign out"
              onClick={() => {
                void signOut()
              }}
            >
              <LogOut className="size-4" aria-hidden="true" />
            </Button>
          </div>
        </header>

        <main className="flex min-h-0 flex-1 flex-col">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
