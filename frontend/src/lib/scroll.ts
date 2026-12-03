const REDUCED_MOTION_QUERY = "(prefers-reduced-motion: reduce)"

export function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia(REDUCED_MOTION_QUERY).matches
  )
}

/**
 * Scrolls the window back to the top. Uses a smooth animation unless the user
 * asked for reduced motion, in which case it jumps instantly.
 */
export function scrollWindowToTop(): void {
  if (typeof window === "undefined") return

  window.scrollTo({
    top: 0,
    left: 0,
    behavior: prefersReducedMotion() ? "auto" : "smooth",
  })
}
