import type { ReactNode } from 'react'

export function Centered({ children }: { children: ReactNode }) {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-tint p-4">
      <div data-card className="card appear flex w-full max-w-100 flex-col items-center gap-4 p-6 text-center sm:p-8">
        {children}
      </div>
    </main>
  )
}
