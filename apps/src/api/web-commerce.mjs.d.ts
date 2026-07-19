export function createWebCommerceWorkflow(options: {
  client: {
    createDesign: (...args: unknown[]) => Promise<unknown>;
  };
  isAuthenticated: () => boolean;
  router: {
    readonly location: string;
    login: (returnTo: string) => void;
    restore: () => void;
    restoredPath?: string;
  };
}): {
  saveDesign: (design: {
    beadSizeMm: number;
    wristCm: number;
    items: Array<{ stoneId: string; position: number }>;
  }) => Promise<{
    status: "saved" | "login_required";
    data?: { id: string };
    idempotencyKey?: string;
  }>;
};
