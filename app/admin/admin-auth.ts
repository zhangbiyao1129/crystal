import { env } from "cloudflare:workers";
import { getChatGPTUser, type ChatGPTUser } from "@/app/chatgpt-auth";

export async function getAdminUser(): Promise<ChatGPTUser | null> {
  const user = await getChatGPTUser();
  if (!user) return null;

  const configuredEmail = (env as unknown as { AURA_ADMIN_EMAIL?: string }).AURA_ADMIN_EMAIL?.trim().toLowerCase();
  if (!configuredEmail || user.email.toLowerCase() !== configuredEmail) return null;
  return user;
}

export async function isAdminConfiguredFor(user: ChatGPTUser) {
  const configuredEmail = (env as unknown as { AURA_ADMIN_EMAIL?: string }).AURA_ADMIN_EMAIL?.trim().toLowerCase();
  return Boolean(configuredEmail && user.email.toLowerCase() === configuredEmail);
}
