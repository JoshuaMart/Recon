import { api, message } from '#lib/api.ts';
import type { Wildcard } from '#lib/types.ts';

export const queueRecon = (w: Pick<Wildcard, 'id'>) => api.post<{ queued: boolean; reason?: string }>(`/api/wildcards/${w.id}/recon`);

/** Queues a recon and says what came of it. */
export async function scan(w: Pick<Wildcard, 'id' | 'apex'>): Promise<string> {
	try {
		const r = await queueRecon(w);
		return r.queued ? `Recon queued on ${w.apex}.` : `${w.apex}: ${r.reason}.`;
	} catch (e) {
		return `${w.apex}: ${message(e)}`;
	}
}
