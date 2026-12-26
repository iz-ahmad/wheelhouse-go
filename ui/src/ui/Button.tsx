import type { ComponentProps } from 'react'

const variants = {
  primary: 'btn-primary',
  secondary: 'btn-secondary',
  quiet: 'btn-quiet',
  danger: 'btn-danger',
}

export const buttonClass = (variant: keyof typeof variants = 'secondary') => `btn ${variants[variant]}`

export function Button({
  variant,
  className = '',
  ...props
}: ComponentProps<'button'> & { variant?: keyof typeof variants }) {
  return <button type="button" className={`${buttonClass(variant)} ${className}`} {...props} />
}
