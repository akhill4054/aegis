import { BarChart3 } from 'lucide-react'

import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'

export function EvaluationPage() {
  return (
    <div className="mx-auto w-full max-w-5xl p-6">
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <BarChart3 className="text-muted-foreground size-5" aria-hidden="true" />
            Evaluation
          </CardTitle>
          <CardDescription>
            Retrieval and response quality metrics will be available here soon.
          </CardDescription>
        </CardHeader>
        <CardContent className="text-muted-foreground text-sm">
          This workspace is not yet enabled.
        </CardContent>
      </Card>
    </div>
  )
}
