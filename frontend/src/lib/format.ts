// Prices arrive as integer cents (EUR) from the API and are only formatted
// on the client. Eneba writes the currency after the number: "71.55 €".
const formatter = new Intl.NumberFormat('en-IE', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

export function formatPrice(cents: number): string {
  return `${formatter.format(cents / 100)} €`
}
