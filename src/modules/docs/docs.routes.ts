import { Router } from 'express';
import { apiReference } from '@scalar/express-api-reference';
import openApi from '../../docs/openapi.json';

export const docsRouter = Router();

docsRouter.get('/openapi.json', (_req, res) => {
  res.setHeader('Cache-Control', 'no-store');
  res.type('application/json').send(openApi);
});

docsRouter.use(
  '/',
  apiReference({
    url: '/api/scalar/openapi.json',
    pageTitle: 'PayWallet API',
    theme: 'purple',
  })
);
