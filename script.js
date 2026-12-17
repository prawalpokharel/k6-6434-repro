import { browser } from 'k6/browser';
import { check } from 'k6';

const pageURL = __ENV.PAGE_URL || 'http://localhost:8080/';
const holdSeconds = parseInt(__ENV.HOLD_SECONDS || '5', 10);

export const options = {
  scenarios: {
    ui: {
      executor: 'shared-iterations',
      vus: 1,
      iterations: 1,
      options: { browser: { type: 'chromium' } },
    },
  },
  thresholds: { checks: ['rate==1.0'] },
};

export default async function () {
  const context = await browser.newContext({
    ignoreHTTPSErrors: __ENV.IGNORE_HTTPS_ERRORS === 'true',
  });
  if (__ENV.GRANT_PERMISSIONS) {
    await context.grantPermissions(__ENV.GRANT_PERMISSIONS.split(','));
  }
  const page = await context.newPage();
  page.on('console', (msg) => console.log(`console[${msg.type()}]: ${msg.text()}`));

  try {
    await page.goto(pageURL, { waitUntil: 'load' });
    await page.waitForTimeout(holdSeconds * 1000);

    const ws = await page.evaluate(() => window.__ws);
    console.log(`ua=${await page.evaluate(() => navigator.userAgent)}`);
    console.log(`ws url=${ws.url} state=${ws.state} sent=${ws.sent} msgs=${ws.msgs} events=${JSON.stringify(ws.events)}`);

    check(ws, {
      'websocket is still OPEN': (w) => w.state === 'OPEN',
      'websocket echoed messages': (w) => w.msgs > 0 && w.msgs >= w.sent - 1,
      'no error or close event': (w) => !w.events.some((e) => e.ev === 'error' || e.ev === 'close'),
    });
  } catch (e) {
    check(null, { 'script ran without an exception': () => false });
    throw e;
  } finally {
    await page.close();
    await context.close();
  }
}
