import { Router } from 'express';
import { asyncHandler } from '../../utils/asyncHandler';
import { handlePaystackWebhook, verifyPaystackSignature } from './webhook.controller';

const r = Router();

r.post('/', verifyPaystackSignature, asyncHandler(handlePaystackWebhook));

export const webhookRoutes = r;
