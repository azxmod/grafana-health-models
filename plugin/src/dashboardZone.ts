/** The dashboard's time zone as an IANA name (what a query's timezone carries): utc is UTC, the browser's (or none) is what the browser resolves. */
export function dashboardZone(timezone?: string): string {
  if (timezone && timezone !== 'browser') {
    return timezone.toLowerCase() === 'utc' ? 'UTC' : timezone;
  }
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}
