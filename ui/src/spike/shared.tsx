export const statuses = ['Draft', 'Published', 'Archived']
export const authors = ['Ada', 'Grace', 'Linus']
export const nonce = document.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')?.nonce ?? ''
export const button = 'rounded border border-current px-3 py-1 focus-visible:outline-2'
export const panel = 'rounded border border-current bg-white p-3 text-black shadow dark:bg-neutral-900 dark:text-white'
export const item = 'cursor-default rounded px-3 py-1 data-[highlighted]:underline data-[focused]:underline'
