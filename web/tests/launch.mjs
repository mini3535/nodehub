import { chromium, webkit } from 'playwright'

// The default CI job only needs Chromium. Developers can run both suites
// against WebKit without changing the fixture or the assertions.
export function launchBrowser() {
  switch (process.env.NODEHUB_BROWSER || 'chromium') {
    case 'chromium':
      return chromium.launch({ channel: process.env.CHROME_CHANNEL || undefined })
    case 'webkit':
      return webkit.launch()
    default:
      throw new Error('NODEHUB_BROWSER must be chromium or webkit')
  }
}
