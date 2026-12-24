import { get } from "./api";
import type { PageResult, Model, AdminModel, Provider } from "./types";
export async function list<T>(path: string, signal: AbortSignal) {
  const items: T[] = [];
  for (let page = 1; !signal.aborted; page++) {
    const r = await get<PageResult<T>>(path, { page, page_size: 100 }, signal);
    items.push(...r.items);
    if (items.length >= r.total || !r.items.length) break;
  }
  return items;
}
export async function catalog(admin: boolean, signal: AbortSignal) {
  const models = await get<Model[]>("/models", {}, signal);
  if (!admin) return { models, providers: [] };
  const [providers, all] = await Promise.all([
    list<Provider>("/admin/providers", signal),
    list<AdminModel>("/admin/models", signal),
  ]);
  const ids = new Map(all.map((m) => [m.id, m.provider_id]));
  return {
    providers,
    models: models.map((m) => ({ ...m, provider_id: ids.get(m.id) })),
  };
}
