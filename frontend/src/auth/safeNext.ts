/**
 * Only same-site paths are allowed as ?next=, so a crafted link like
 * /login?next=https://evil.example can't bounce users off-site after login.
 * "//evil.example" is a protocol-relative URL, so it's rejected too.
 */
export function safeNext(next: string | null): string {
  return next && next.startsWith('/') && !next.startsWith('//') ? next : '/'
}
