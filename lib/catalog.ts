export type StoneId = "aqua" | "clear" | "citrine" | "rose" | "smoky" | "amethyst";

export type Stone = {
  id: StoneId;
  name: string;
  nameZh: string;
  note: string;
  noteZh: string;
  price: number;
  tone: string;
};

// Temporary catalog seed used while the production D1 catalog is being populated.
// The API returns the same shape, so the UI does not need a second rendering path.
export const catalogStones: Stone[] = [
  { id: "aqua", name: "Amazonite", nameZh: "天河石", note: "Clear direction", noteZh: "清晰与方向", price: 12, tone: "aqua" },
  { id: "clear", name: "Clear Quartz", nameZh: "白水晶", note: "Clean light", noteZh: "清透与留白", price: 10, tone: "clear" },
  { id: "citrine", name: "Citrine", nameZh: "黄水晶", note: "Warm momentum", noteZh: "行动与暖意", price: 14, tone: "citrine" },
  { id: "rose", name: "Rose Quartz", nameZh: "粉晶", note: "Soft presence", noteZh: "柔和与陪伴", price: 11, tone: "rose" },
  { id: "smoky", name: "Smoky Quartz", nameZh: "茶晶", note: "Quiet grounding", noteZh: "沉静与笃定", price: 13, tone: "smoky" },
  { id: "amethyst", name: "Amethyst", nameZh: "紫水晶", note: "Focused calm", noteZh: "专注与平静", price: 13, tone: "amethyst" },
];
