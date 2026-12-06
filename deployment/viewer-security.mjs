// Shared by build, local preview and release checks. No reporting endpoints:
// violation reports and analytics must not become financial-data channels.
export const viewerCSP = "default-src 'none'; script-src 'self'; script-src-attr 'none'; style-src 'self'; style-src-attr 'unsafe-inline'; img-src 'self' data:; connect-src 'none'; worker-src 'self'; manifest-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
export const viewerHeaders = {
  'Content-Security-Policy': viewerCSP,
  'X-Content-Type-Options': 'nosniff',
  'X-Frame-Options': 'DENY',
  'Referrer-Policy': 'no-referrer',
  'Cross-Origin-Opener-Policy': 'same-origin',
  'Cross-Origin-Resource-Policy': 'same-origin',
  'Permissions-Policy': 'camera=(), microphone=(), geolocation=(), payment=(), usb=()',
  'Strict-Transport-Security': 'max-age=31536000',
  'Cache-Control': 'no-store',
}
// frame-ancestors works only in an HTTP header, not an HTML meta policy.
export const viewerMetaCSP = viewerCSP.replace("; frame-ancestors 'none'", '')
