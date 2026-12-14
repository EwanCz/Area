const dateTime: Intl.DateTimeFormatOptions = { dateStyle: 'medium', timeStyle: 'short' }

/** A date of the server (ISO 8601) as the user's language writes it; a date and an hour unless options say otherwise. */
export const formatDateTime = (date: string, locale: string, options: Intl.DateTimeFormatOptions = dateTime) =>
  new Intl.DateTimeFormat(locale, options).format(new Date(date))

/** How long from one date of the server to another, in whole seconds, as the user's language writes it. */
export const formatSeconds = (from: string, to: string, locale: string) =>
  new Intl.NumberFormat(locale, { style: 'unit', unit: 'second', unitDisplay: 'short' }).format(
    Math.max(0, Math.round((Date.parse(to) - Date.parse(from)) / 1000)),
  )
