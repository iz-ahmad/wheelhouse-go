import type { ReactNode } from 'react'

export function Centered({ children }: { children: ReactNode }) {
  return <main className="mx-auto flex min-h-screen max-w-lg flex-col items-center justify-center gap-4 p-6 text-center">{children}</main>
}
