// Prices arrive as integer cents (EUR) from the API and are only formatted
// on the client. Eneba writes the currency after the number: "71.55 €".
const formatter = new Intl.NumberFormat('en-IE', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

export function formatPrice(cents: number): string {
  return `${formatter.format(cents / 100)} €`
}

const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 })

/** 182340 → "182.3K". For seller sales counts. */
export function formatCount(n: number): string {
  return compact.format(n)
}

const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })

/** ISO timestamp → "26 Nov". For chart axes. */
export function formatDay(iso: string): string {
  return day.format(new Date(iso))
}

const dateTime = new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeStyle: 'short' })

/** ISO timestamp → "27 Nov 2026, 14:05". For order dates. */
export function formatDateTime(iso: string): string {
  return dateTime.format(new Date(iso))
}
