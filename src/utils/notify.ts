import nodemailer from 'nodemailer';
import { prisma } from '../config/db';
import { env } from '../config/env';

export async function notifyUser(
  userId: string,
  subject: string,
  detail?: string | number | Record<string, unknown>
): Promise<void> {
  const tail =
    detail === undefined
      ? ''
      : typeof detail === 'object'
        ? JSON.stringify(detail)
        : String(detail);
  console.info(`[notify] user=${userId} ${subject} ${tail}`);

  if (!env.SMTP_HOST || !env.SMTP_USER || !env.SMTP_PASS) {
    return;
  }

  const user = await prisma.user.findUnique({
    where: { id: userId },
    select: { email: true },
  });
  if (!user?.email) {
    return;
  }

  const transporter = nodemailer.createTransport({
    host: env.SMTP_HOST,
    port: env.SMTP_PORT ?? 587,
    secure: false,
    auth: { user: env.SMTP_USER, pass: env.SMTP_PASS },
  });
  await transporter
    .sendMail({
      from: env.EMAIL_FROM ?? env.SMTP_USER,
      to: user.email,
      subject,
      text: `${subject}\n${tail}`,
    })
    .catch(() => {
      /* non-fatal */
    });
}

export async function sendAdminAlert(message: string): Promise<void> {
  console.warn(`[admin-alert] ${message}`);
  if (env.SMTP_HOST && env.SMTP_USER && env.SMTP_PASS && env.ADMIN_EMAIL) {
    const transporter = nodemailer.createTransport({
      host: env.SMTP_HOST,
      port: env.SMTP_PORT ?? 587,
      secure: false,
      auth: { user: env.SMTP_USER, pass: env.SMTP_PASS },
    });
    await transporter
      .sendMail({
        from: env.EMAIL_FROM ?? env.SMTP_USER,
        to: env.ADMIN_EMAIL,
        subject: 'PayWallet admin alert',
        text: message,
      })
      .catch(() => {});
  }
}
