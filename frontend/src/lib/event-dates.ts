const HOUR_IN_MS = 60 * 60 * 1000

export const DEFAULT_EVENT_DURATION_HOURS = 1

function pad(value: number): string {
  return String(value).padStart(2, "0")
}

/** Format a Date as the local value expected by `<input type="datetime-local">`. */
export function toDateTimeLocalValue(date: Date): string {
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(
    date.getDate()
  )}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

/** Round a date up to the next full hour (a date already on the hour is kept). */
export function roundUpToNextHour(date: Date): Date {
  const rounded = new Date(date)
  const isPastTheHour =
    date.getMinutes() > 0 || date.getSeconds() > 0 || date.getMilliseconds() > 0

  rounded.setMinutes(0, 0, 0)

  if (isPastTheHour) {
    rounded.setHours(rounded.getHours() + 1)
  }

  return rounded
}

/**
 * Default start/end for a new event: the next full hour, plus the default
 * duration for the end.
 */
export function defaultEventDateRange(now = new Date()): {
  date: string
  endDate: string
} {
  const start = roundUpToNextHour(now)
  const end = new Date(
    start.getTime() + DEFAULT_EVENT_DURATION_HOURS * HOUR_IN_MS
  )

  return {
    date: toDateTimeLocalValue(start),
    endDate: toDateTimeLocalValue(end),
  }
}

/** Add hours to a `<input type="datetime-local">` value. */
export function addHoursToDateTimeLocalValue(
  value: string,
  hours: number
): string {
  if (!value) return value

  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value

  return toDateTimeLocalValue(new Date(date.getTime() + hours * HOUR_IN_MS))
}
