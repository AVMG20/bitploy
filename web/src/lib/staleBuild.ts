// A tab that stayed open while bitploy was updated still runs the old build.
// Its pages load as separate files when first opened, and the new server no
// longer has the old ones: the click fails and nothing happens. Then the page
// is loaded anew from the server. Pure on purpose, so Node can run its test.

/** A page's file could not be loaded (Chrome, Firefox, Safari, and Vite for a stylesheet). */
export function isMissingChunk(e: unknown): boolean {
  const m = e instanceof Error ? e.message : ''
  return /dynamically imported module|Importing a module script failed|Unable to preload CSS/i.test(m)
}

/** Whether `html` (the server's index page now) starts another build than the script this tab runs. */
export function isOtherBuild(html: string, entry: string): boolean {
  return /<script[^>]+src=/.test(html) && !!entry && !html.includes(`"${entry}"`)
}

/**
 * Opens `path` with the server's current build. Resolves false, and stays,
 * when the build is the same or the server cannot be reached: the file is
 * missing for another reason then, and loading the page again would not help
 * (or go on forever).
 */
export async function openWithNewBuild(path: string): Promise<boolean> {
  const entry = document.querySelector('script[type="module"][src]')?.getAttribute('src') ?? ''
  try {
    const res = await fetch('/', { cache: 'no-store', headers: { Accept: 'text/html' } })
    if (!res.ok || !isOtherBuild(await res.text(), entry)) return false
  } catch {
    return false
  }
  window.location.assign(path)
  return true
}
