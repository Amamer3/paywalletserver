import cors from 'cors';
import express from 'express';
import helmet from 'helmet';
import { corsAllowedOrigins, env } from './config/env';
import { authRoutes } from './modules/auth/auth.routes';
import { walletRoutes } from './modules/wallet/wallet.routes';
import { depositRoutes } from './modules/deposit/deposit.routes';
import { transferRoutes } from './modules/transfer/transfer.routes';
import { webhookRoutes } from './modules/webhook/webhook.routes';
import { adminRoutes } from './modules/admin/admin.routes';
import { docsRouter } from './modules/docs/docs.routes';
import { errorHandler, notFoundHandler } from './middleware/errorHandler';
import { generalApiLimiter } from './middleware/rateLimiter';

/** Dev-only page: calls POST /api/deposit/initiate then opens Paystack Inline (popup). */
const depositPaystackDemoHtml = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Paystack deposit demo</title>
  <script src="https://js.paystack.co/v1/inline.js"></script>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 28rem; margin: 2rem auto; padding: 0 1rem; }
    label { display: block; margin-top: 0.75rem; font-size: 0.875rem; }
    input { width: 100%; box-sizing: border-box; margin-top: 0.25rem; padding: 0.5rem; }
    button { margin-top: 1rem; padding: 0.6rem 1rem; cursor: pointer; }
    .hint { color: #555; font-size: 0.8rem; margin-top: 1rem; }
    #status { margin-top: 1rem; white-space: pre-wrap; font-size: 0.875rem; }
  </style>
</head>
<body>
  <h1>Deposit (Paystack popup)</h1>
  <p>This page POSTs to <code>/api/deposit/initiate</code> then opens Paystack Inline.</p>
  <label>Access token (JWT)<input id="token" type="password" autocomplete="off" placeholder="Bearer access token" /></label>
  <label>Amount (GHS)<input id="amount" type="text" value="1.00" inputmode="decimal" /></label>
  <button type="button" id="pay">Pay with Paystack</button>
  <p id="status"></p>
  <p class="hint">Requires a JWT for a user with 2FA enabled (same as <code>/api/deposit/initiate</code>). Same origin as the API avoids CORS issues.</p>
  <script>
    function setStatus(msg) { document.getElementById('status').textContent = msg; }
    document.getElementById('pay').onclick = async function () {
      var token = document.getElementById('token').value.trim();
      var amountGHS = document.getElementById('amount').value.trim();
      if (!token) { setStatus('Paste your JWT access token.'); return; }
      setStatus('Creating deposit…');
      try {
        var r = await fetch('/api/deposit/initiate', {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: 'Bearer ' + token,
          },
          body: JSON.stringify({ amountGHS: amountGHS }),
        });
        var data = await r.json().catch(function () { return {}; });
        if (!r.ok) {
          setStatus('API error ' + r.status + ': ' + (data.error || JSON.stringify(data)));
          return;
        }
        if (typeof PaystackPop === 'undefined') {
          setStatus('Paystack inline.js did not load.');
          return;
        }
        var handler = PaystackPop.setup({
          key: data.publicKey,
          email: data.email,
          amount: data.amountPesewas,
          currency: data.currency || 'GHS',
          ref: data.reference,
          callback: function (response) {
            setStatus('Confirming with API…');
            fetch('/api/deposit/verify', {
              method: 'POST',
              headers: {
                'Content-Type': 'application/json',
                Authorization: 'Bearer ' + token,
              },
              body: JSON.stringify({ reference: response.reference }),
            })
              .then(function (r) { return r.json().then(function (j) { return { ok: r.ok, j: j }; }); })
              .then(function (x) {
                if (!x.ok) {
                  setStatus('Verify failed: ' + (x.j.error || JSON.stringify(x.j)));
                  return;
                }
                setStatus('Done. Balance: ' + x.j.formatted + ' (' + x.j.outcome + ').');
              })
              .catch(function (e) { setStatus(String(e && e.message ? e.message : e)); });
          },
          onClose: function () {
            setStatus('Paystack window closed. If you paid, open wallet or retry verify from your app.');
          },
        });
        handler.openIframe();
        setStatus('Paystack popup opened.');
      } catch (e) {
        setStatus(String(e && e.message ? e.message : e));
      }
    };
  </script>
</body>
</html>`;

export function createApp(): express.Application {
  const app = express();

  app.use(
    cors({
      origin: corsAllowedOrigins(),
      credentials: true,
    })
  );

  const strictHelmet = helmet({
    crossOriginResourcePolicy: { policy: 'cross-origin' },
  });
  const docsHelmet = helmet({ contentSecurityPolicy: false });
  app.use((req, res, next) => {
    const p = req.path ?? '';
    if (p.startsWith('/api/scalar')) {
      docsHelmet(req, res, next);
      return;
    }
    if (env.NODE_ENV === 'development' && p === '/deposit-paystack-demo') {
      docsHelmet(req, res, next);
      return;
    }
    strictHelmet(req, res, next);
  });

  app.use(
    '/api/webhook/paystack',
    express.raw({ type: 'application/json' }),
    webhookRoutes
  );

  app.use(express.json({ limit: '1mb' }));

  app.use('/api/scalar', docsRouter);

  app.use('/api', generalApiLimiter);

  app.use('/api/auth', authRoutes);
  app.use('/api/wallet', walletRoutes);
  app.use('/api/deposit', depositRoutes);
  app.use('/api/transfer', transferRoutes);
  app.use('/api/admin', adminRoutes);

  if (env.NODE_ENV === 'development') {
    app.get('/deposit-paystack-demo', (_req, res) => {
      res.type('html').send(depositPaystackDemoHtml);
    });
  }

  app.use(notFoundHandler);
  app.use(errorHandler);

  return app;
}
