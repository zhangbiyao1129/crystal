import { getChatGPTUser, requireChatGPTUser } from "@/app/chatgpt-auth";
import { isAdminConfiguredFor } from "@/app/admin/admin-auth";
import AdminStudio from "./AdminStudio";

export const dynamic = "force-dynamic";

export default async function AdminPage() {
  const user = await getChatGPTUser();
  if (!user) {
    await requireChatGPTUser("/admin");
    return null;
  }

  return <AdminStudio email={user.email} canManage={await isAdminConfiguredFor(user)} />;
}
