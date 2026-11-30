import type { Language } from './i18n';
import type { FieldDecision } from './types';
import { formatReadingAge } from './plainLanguage';

export interface CropEmblem {
	shortCode: string;
	bgClass: string;
	textClass: string;
	borderClass: string;
}

export function getCropEmblem(cropType: string | undefined | null): CropEmblem {
	const c = (cropType || '').toLowerCase();
	if (c.includes('rice') || c.includes('paddy')) {
		return {
			shortCode: 'RP',
			bgClass: 'bg-[#E3F1EC] dark:bg-[#19332C]',
			textClass: 'text-[#155E4B] dark:text-[#7FD1B2]',
			borderClass: 'border-[#155E4B]/20 dark:border-[#7FD1B2]/25'
		};
	}
	if (c.includes('tomato')) {
		return {
			shortCode: 'TM',
			bgClass: 'bg-[#F8EBE6] dark:bg-[#35201A]',
			textClass: 'text-[#9F3A22] dark:text-[#F09A84]',
			borderClass: 'border-[#9F3A22]/20 dark:border-[#F09A84]/25'
		};
	}
	if (c.includes('olive') || c.includes('orchard') || c.includes('mango')) {
		return {
			shortCode: 'OL',
			bgClass: 'bg-[#EAEFE3] dark:bg-[#232D1D]',
			textClass: 'text-[#43612E] dark:text-[#A3C987]',
			borderClass: 'border-[#43612E]/20 dark:border-[#A3C987]/25'
		};
	}
	if (c.includes('zucchini') || c.includes('squash')) {
		return {
			shortCode: 'ZC',
			bgClass: 'bg-[#E7F2E9] dark:bg-[#1B2F20]',
			textClass: 'text-[#20663A] dark:text-[#82D09D]',
			borderClass: 'border-[#20663A]/20 dark:border-[#82D09D]/25'
		};
	}
	if (c.includes('cotton')) {
		return {
			shortCode: 'CT',
			bgClass: 'bg-[#F3EFE6] dark:bg-[#2B281E]',
			textClass: 'text-[#735A28] dark:text-[#DFC184]',
			borderClass: 'border-[#735A28]/20 dark:border-[#DFC184]/25'
		};
	}
	return {
		shortCode: (cropType || 'FL').slice(0, 2).toUpperCase(),
		bgClass: 'bg-[var(--bg-raised)]',
		textClass: 'text-[var(--accent)]',
		borderClass: 'border-[var(--border-hairline)]'
	};
}

export type MoistureSourceKind = 'measured' | 'stale' | 'estimated' | 'missing';

export interface MoistureBadge {
	kind: MoistureSourceKind;
	displayValue: string;
	badgeLabel: string;
	ageLabel: string;
	prefix: string;
	toneClass: string;
	badgeBgClass: string;
}

/**
 * Single authoritative freshness + provenance interpretation shared across Home,
 * Fields, Field Detail, Watering, Insights, and Ask Verdant so numbers never conflict.
 */
export function resolveMoistureProvenance(
	decision: Pick<
		Partial<FieldDecision>,
		'current_moisture' | 'predicted_moisture_24h' | 'reliable_for_decision' | 'reading_age_hours' | 'last_reading_at' | 'reading_source' | 'data_freshness'
	>,
	lang: Language | string = 'en'
): MoistureBadge {
	const l = lang === 'hi' || lang === 'kn' ? lang : 'en';
	const age = formatReadingAge(decision.reading_age_hours, decision.last_reading_at, l);

	if (decision.current_moisture !== null && decision.current_moisture !== undefined) {
		const isReliable = decision.reliable_for_decision !== false && decision.data_freshness !== 'stale';
		if (isReliable) {
			return {
				kind: 'measured',
				displayValue: `${decision.current_moisture.toFixed(1)}%`,
				badgeLabel:
					l === 'hi'
						? `मापा गया · ${age}`
						: l === 'kn'
							? `ಅಳೆದದ್ದು · ${age}`
							: `Measured · ${age}`,
				ageLabel: age,
				prefix: '',
				toneClass: 'text-[var(--status-ok-text)]',
				badgeBgClass: 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)] border-[color-mix(in_srgb,var(--status-ok-text)_24%,transparent)]'
			};
		}
		return {
			kind: 'stale',
			displayValue: `${decision.current_moisture.toFixed(1)}%`,
			badgeLabel:
				l === 'hi'
					? `पुरानी रीडिंग · ${age}`
					: l === 'kn'
						? `ಹಳೆಯ ಅಳತೆ · ${age}`
						: `Stale reading · ${age}`,
			ageLabel: age,
			prefix: '',
			toneClass: 'text-[var(--status-warn-text)]',
			badgeBgClass: 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)] border-[color-mix(in_srgb,var(--status-warn-text)_28%,transparent)]'
		};
	}

	if (decision.predicted_moisture_24h !== null && decision.predicted_moisture_24h !== undefined) {
		return {
			kind: 'estimated',
			displayValue: `~${decision.predicted_moisture_24h.toFixed(1)}%`,
			badgeLabel:
				l === 'hi'
					? '~ मॉडल अनुमान (कोई सेंसर नहीं)'
					: l === 'kn'
						? '~ ಮಾದರಿ ಅಂದಾಜು (ಸೆನ್ಸರ್ ಇಲ್ಲ)'
						: '~ Model estimate (no sensor)',
			ageLabel: age,
			prefix: '~',
			toneClass: 'text-[var(--status-info)]',
			badgeBgClass: 'bg-[var(--status-info-soft)] text-[var(--status-info)] border-dashed border-[color-mix(in_srgb,var(--status-info)_35%,transparent)]'
		};
	}

	return {
		kind: 'missing',
		displayValue: '—',
		badgeLabel:
			l === 'hi'
				? 'कोई मिट्टी रीडिंग नहीं'
				: l === 'kn'
					? 'ಮಣ್ಣಿನ ಅಳತೆ ದಾಖಲಾಗಿಲ್ಲ'
					: 'No soil reading recorded',
		ageLabel: age,
		prefix: '',
		toneClass: 'text-[var(--text-muted)]',
		badgeBgClass: 'bg-[var(--status-neutral-bg)] text-[var(--text-secondary)] border-[var(--border-hairline)]'
	};
}
