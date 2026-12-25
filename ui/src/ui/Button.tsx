import type { ComponentProps } from 'react'

const variants = {
  primary: 'bg-accent text-on-accent border-transparent hover:brightness-90',
  secondary: 'bg-page border-line hover:bg-sunken',
  quiet: 'border-transparent hover:bg-sunken',
  danger: 'bg-danger text-page border-transparent hover:brightness-90',
}

export const buttonClass = (variant: keyof typeof variants = 'secondary') =>
  `inline-flex min-h-8 min-w-8 cursor-pointer items-center justify-center gap-2 rounded-md border px-3 font-medium disabled:cursor-default disabled:opacity-50 aria-disabled:cursor-default aria-disabled:opacity-50 ${variants[variant]}`

export function Button({
  variant,
  className = '',
  ...props
}: ComponentProps<'button'> & { variant?: keyof typeof variants }) {
  return <button type="button" className={`${buttonClass(variant)} ${className}`} {...props} />
}
