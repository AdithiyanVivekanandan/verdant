import { writable, derived } from 'svelte/store';

export type Language = 'en' | 'hi' | 'kn' | 'ta';

const STORAGE_KEY = 'preferred_language';

const dict: Record<Language, Record<string, string>> = {
	en: {
		'nav.mainNavigation': 'Main navigation',
		'common.skipToContent': 'Skip to content',
		'common.cancel': 'Cancel',
		'common.save': 'Save',
		'common.email': 'Email',
		'common.passwordsDoNotMatch': 'Passwords do not match.',
		'settings.changePassword': 'Change password',
		'settings.currentPassword': 'Current password',
		'settings.newPassword': 'New password',
		'settings.confirmNewPassword': 'Confirm new password',
		'settings.updated': 'Password updated.',
		'auth.forgotPassword': 'Forgot password',
		'auth.resetPassword': 'Reset password',
		'auth.sendResetLink': 'Send reset link',
		'auth.resetLinkSent': 'Reset instructions sent if the account exists.',
		'auth.password': 'Password',
		'auth.confirmPassword': 'Confirm password',
		'auth.dontHaveAccount': "Don't have an account?",
		'auth.alreadyHaveAccount': 'Already have an account?',
		'auth.registerLink': 'Create account',
		'auth.loginLink': 'Sign in'
	},
	hi: {
		'nav.mainNavigation': 'मुख्य नेविगेशन',
		'common.skipToContent': 'मुख्य सामग्री पर जाएं',
		'common.cancel': 'रद्द करें',
		'common.save': 'सहेजें',
		'common.email': 'ईमेल',
		'common.passwordsDoNotMatch': 'पासवर्ड मेल नहीं खाते।',
		'settings.changePassword': 'पासवर्ड बदलें',
		'settings.currentPassword': 'वर्तमान पासवर्ड',
		'settings.newPassword': 'नया पासवर्ड',
		'settings.confirmNewPassword': 'नए पासवर्ड की पुष्टि करें',
		'settings.updated': 'पासवर्ड अपडेट हो गया।',
		'auth.forgotPassword': 'पासवर्ड भूल गए',
		'auth.resetPassword': 'पासवर्ड रीसेट करें',
		'auth.sendResetLink': 'रीसेट लिंक भेजें',
		'auth.resetLinkSent': 'खाता मौजूद होने पर रीसेट निर्देश भेज दिए गए हैं।',
		'auth.password': 'पासवर्ड',
		'auth.confirmPassword': 'पासवर्ड की पुष्टि करें',
		'auth.dontHaveAccount': 'क्या आपका खाता नहीं है?',
		'auth.alreadyHaveAccount': 'पहले से खाता है?',
		'auth.registerLink': 'खाता बनाएं',
		'auth.loginLink': 'साइन इन करें'
	},
	kn: {
		'nav.mainNavigation': 'ಮುಖ್ಯ ನ್ಯಾವಿಗೇಷನ್',
		'common.skipToContent': 'ಮುಖ್ಯ ವಿಷಯಕ್ಕೆ ಹೋಗಿ',
		'common.cancel': 'ರದ್ದುಮಾಡಿ',
		'common.save': 'ಉಳಿಸಿ',
		'common.email': 'ಇಮೇಲ್',
		'common.passwordsDoNotMatch': 'ಪಾಸ್‌ವರ್ಡ್‌ಗಳು ಹೊಂದಿಕೆಯಾಗುತ್ತಿಲ್ಲ.',
		'settings.changePassword': 'ಪಾಸ್‌ವರ್ಡ್ ಬದಲಿಸಿ',
		'settings.currentPassword': 'ಪ್ರಸ್ತುತ ಪಾಸ್‌ವರ್ಡ್',
		'settings.newPassword': 'ಹೊಸ ಪಾಸ್‌ವರ್ಡ್',
		'settings.confirmNewPassword': 'ಹೊಸ ಪಾಸ್‌ವರ್ಡ್ ದೃಢೀಕರಿಸಿ',
		'settings.updated': 'ಪಾಸ್‌ವರ್ಡ್ ನವೀಕರಿಸಲಾಗಿದೆ.',
		'auth.forgotPassword': 'ಪಾಸ್‌ವರ್ಡ್ ಮರೆತಿದ್ದೀರಾ',
		'auth.resetPassword': 'ಪಾಸ್‌ವರ್ಡ್ ಮರುಹೊಂದಿಸಿ',
		'auth.sendResetLink': 'ಮರುಹೊಂದಿಸುವ ಲಿಂಕ್ ಕಳುಹಿಸಿ',
		'auth.resetLinkSent': 'ಖಾತೆ ಇದ್ದರೆ ಮರುಹೊಂದಿಸುವ ಸೂಚನೆಗಳನ್ನು ಕಳುಹಿಸಲಾಗಿದೆ.',
		'auth.password': 'ಪಾಸ್‌ವರ್ಡ್',
		'auth.confirmPassword': 'ಪಾಸ್‌ವರ್ಡ್ ದೃಢೀಕರಿಸಿ',
		'auth.dontHaveAccount': 'ಖಾತೆ ಇಲ್ಲವೇ?',
		'auth.alreadyHaveAccount': 'ಈಗಾಗಲೇ ಖಾತೆ ಇದೆಯೇ?',
		'auth.registerLink': 'ಖಾತೆ ತೆರೆಯಿರಿ',
		'auth.loginLink': 'ಸೈನ್ ಇನ್'
	},
	ta: {
		'nav.mainNavigation': 'முதன்மை வழிசெலுத்தல்',
		'common.skipToContent': 'உள்ளடக்கத்திற்குச் செல்லவும்',
		'common.cancel': 'ரத்து செய்',
		'common.save': 'சேமி',
		'common.email': 'மின்னஞ்சல்',
		'common.passwordsDoNotMatch': 'கடவுச்சொற்கள் பொருந்தவில்லை.',
		'settings.changePassword': 'கடவுச்சொல்லை மாற்று',
		'settings.currentPassword': 'தற்போதைய கடவுச்சொல்',
		'settings.newPassword': 'புதிய கடவுச்சொல்',
		'settings.confirmNewPassword': 'புதிய கடவுச்சொல்லை உறுதிப்படுத்து',
		'settings.updated': 'கடவுச்சொல் புதுப்பிக்கப்பட்டது.',
		'auth.forgotPassword': 'கடவுச்சொல் மறந்ததா',
		'auth.resetPassword': 'கடவுச்சொல்லை மீட்டமைக்கவும்',
		'auth.sendResetLink': 'மீட்டமைப்பு இணைப்பை அனுப்பு',
		'auth.resetLinkSent': 'கணக்கு இருந்தால் மீட்டமைப்பு வழிமுறைகள் அனுப்பப்பட்டுள்ளன.',
		'auth.password': 'கடவுச்சொல்',
		'auth.confirmPassword': 'கடவுச்சொல்லை உறுதிப்படுத்து',
		'auth.dontHaveAccount': 'கணக்கு இல்லையா?',
		'auth.alreadyHaveAccount': 'ஏற்கனவே கணக்கு உள்ளதா?',
		'auth.registerLink': 'கணக்கை உருவாக்கு',
		'auth.loginLink': 'உள்நுழைக'
	}
};

export const currentLanguage = writable<Language>('en');

if (typeof window !== 'undefined') {
	const saved = localStorage.getItem(STORAGE_KEY) as Language | null;
	if (saved === 'en' || saved === 'hi' || saved === 'kn' || saved === 'ta') {
		currentLanguage.set(saved);
	}
}

export function setLanguage(lang: Language) {
	currentLanguage.set(lang);
	if (typeof window !== 'undefined') {
		localStorage.setItem(STORAGE_KEY, lang);
	}
}

export function pickLang<T>(lang: string, variants: { en: T; hi: T; kn: T; ta?: T }): T {
	if (lang === 'hi') return variants.hi;
	if (lang === 'kn') return variants.kn;
	if (lang === 'ta') return variants.ta ?? variants.en;
	return variants.en;
}

export const t = derived(currentLanguage, ($lang) => {
	const table = dict[$lang] || dict.en;
	return (key: string, params?: Record<string, unknown>): string => {
		let out = table[key] ?? dict.en[key] ?? key;
		if (params) {
			for (const [k, v] of Object.entries(params)) {
				out = out.replace(new RegExp(`\\{\\{${k}\\}\\}`, 'g'), String(v));
			}
		}
		return out;
	};
});
