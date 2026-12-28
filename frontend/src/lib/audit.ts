// HTTP header values must be ISO-8859-1. Audit reasons are Chinese in normal use,
// so percent-encode them at the browser boundary and decode on the server.
export function auditReasonHeader(reason: string): Record<string, string> {
  const value = reason.trim();
  return value ? { "X-Audit-Reason": encodeURIComponent(value) } : {};
}
