/** Where a ready export's file is downloaded from. */
export const fileOf = (apiBase: string, id: number) => `${apiBase}/exports/${id}/file`
