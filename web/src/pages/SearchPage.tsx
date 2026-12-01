import { Search } from 'lucide-react'

import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'

export function SearchPage() {
  return (
    <div className="mx-auto w-full max-w-5xl p-6">
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Search className="text-muted-foreground size-5" aria-hidden="true" />
            Search
          </CardTitle>
          <CardDescription>
            Policy knowledge search will be available here soon.
          </CardDescription>
        </CardHeader>
        <CardContent className="text-muted-foreground text-sm">
          This workspace is not yet enabled.
        </CardContent>
      </Card>
    </div>
  )
}
