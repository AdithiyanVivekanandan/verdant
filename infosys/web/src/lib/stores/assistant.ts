import { writable } from 'svelte/store';

export const assistantOpen = writable(false);
export const assistantQueuedPrompt = writable<string | null>(null);
export const assistantBriefContext = writable<Record<string, any> | null>(null);

export function openAssistant(prompt?: string, briefContext?: Record<string, any> | null) {
	if (briefContext) {
		assistantBriefContext.set(briefContext);
	} else {
		assistantBriefContext.set(null);
	}
	if (prompt && prompt.trim()) {
		assistantQueuedPrompt.set(prompt.trim());
	}
	assistantOpen.set(true);
}

export function closeAssistant() {
	assistantOpen.set(false);
}
