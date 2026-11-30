import type { Language } from './i18n';
import type { FarmerStatusCode, FieldDecision } from './types';

export interface StatusMeta {
	code: FarmerStatusCode;
	label: string;
	shortAction: string;
	icon: 'droplets' | 'alert-triangle' | 'check-circle' | 'cloud-rain' | 'clipboard-list' | 'radio';
	tone: 'accent' | 'warning' | 'danger' | 'neutral';
	badgeBg: string;
	badgeText: string;
	dotBg: string;
}

type TranslationRecord = {
	greetingMorning: string;
	greetingAfternoon: string;
	greetingEvening: string;
	farmOverviewSub: string;
	fieldsTrackedLabel: string;
	todaysActions: string;
	allClearTitle: string;
	allClearBody: string;
	fieldsTitle: string;
	weatherTitle: string;
	detailedSectionTitle: string;
	detailedSectionToggleShow: string;
	detailedSectionToggleHide: string;
	showTechnicalDetails: string;
	hideTechnicalDetails: string;
	talkToVerdant: string;
	navHome: string;
	navFields: string;
	navWatering: string;
	navWeather: string;
	navReports: string;
	navRecord: string;
	navSettings: string;
	navHelp: string;
	goodRange: string;
	currentMoisture: string;
	soilWaterLabel: string;
	nextStep: string;
	rainExpected: string;
	noRainExpected: string;
	missingLocationHint: string;
	addLocationCta: string;
	recordReadingCta: string;
	checkSensorCta: string;
	reviewFieldCta: string;
	offlineBannerTitle: string;
	offlineBannerBody: string;
	cachedDataWarning: string;
	reconnectingLabel: string;
	retryLabel: string;
	justNow: string;
	minutesAgo: string;
	hoursAgo: string;
	daysAgo: string;
	notRecordedYet: string;
	liveWeather: string;
	cachedWeather: string;
	savedWeather: string;
	noWeatherLocation: string;
	weatherUnavailable: string;
	predictionNoteOutdated: string;
	predictionNoteLimited: string;
	askSuggestedQuestions: string[];
	speechConfirmTitle: string;
	speechConfirmYes: string;
	speechConfirmRetry: string;
	validationMoistureRange: string;
	validationFieldRequired: string;
	errorOfflineSaved: string;
	errorNetworkRetry: string;
};

export const PLAIN_TEXT: Record<'en' | 'hi' | 'kn' | 'ta', TranslationRecord> = {
	en: {
		greetingMorning: 'Good morning',
		greetingAfternoon: 'Good afternoon',
		greetingEvening: 'Good evening',
		farmOverviewSub: 'Here is what needs your attention today.',
		fieldsTrackedLabel: 'fields tracked',
		todaysActions: "Today's actions",
		allClearTitle: 'Nothing urgent right now',
		allClearBody: 'All measured fields look steady. Check back after weather updates or add a new check anytime.',
		fieldsTitle: 'Your fields',
		weatherTitle: 'Local weather',
		detailedSectionTitle: 'Detailed moisture trends and today’s schedule',
		detailedSectionToggleShow: 'Show charts and schedule',
		detailedSectionToggleHide: 'Hide charts and schedule',
		showTechnicalDetails: 'Show technical details',
		hideTechnicalDetails: 'Hide technical details',
		talkToVerdant: 'Talk to Verdant',
		navHome: 'Home',
		navFields: 'Fields',
		navWatering: 'Watering',
		navWeather: 'Weather',
		navReports: 'Reports',
		navRecord: 'Record check',
		navSettings: 'Settings',
		navHelp: 'Help guide',
		goodRange: 'Good range',
		currentMoisture: 'Current soil water',
		soilWaterLabel: 'Soil water',
		nextStep: 'What to do next',
		rainExpected: 'Rain expected',
		noRainExpected: 'Dry weather ahead',
		missingLocationHint: 'Add a village or pin location for local rain forecasts.',
		addLocationCta: 'Add field location',
		recordReadingCta: 'Record soil check',
		checkSensorCta: 'Check field sensor',
		reviewFieldCta: 'Open field details',
		offlineBannerTitle: 'You are viewing saved information',
		offlineBannerBody: 'No live internet connection right now. Data shown below was saved on this device earlier and may be out of date.',
		cachedDataWarning: 'Saved copy from this device (not live data)',
		reconnectingLabel: 'Checking connection',
		retryLabel: 'Try again',
		justNow: 'Measured just now',
		minutesAgo: 'Measured {n} min ago',
		hoursAgo: 'Measured {n} hr ago',
		daysAgo: 'Measured {n} days ago',
		notRecordedYet: 'No soil check saved yet',
		liveWeather: 'Live forecast',
		cachedWeather: 'Recent saved forecast',
		savedWeather: 'Older saved weather record',
		noWeatherLocation: 'Location not added',
		weatherUnavailable: 'Forecast unavailable right now',
		predictionNoteOutdated: 'Prediction paused because the latest soil reading is too old to trust.',
		predictionNoteLimited: 'Forecast uses recent field trend because the trained model has limited history for this soil.',
		askSuggestedQuestions: [
			'Which field needs water today?',
			'Which field might be getting too wet?',
			'Which field has the oldest reading?',
			'Is rain expected soon?'
		],
		speechConfirmTitle: 'Did you mean:',
		speechConfirmYes: 'Yes, answer that',
		speechConfirmRetry: 'Ask again',
		validationMoistureRange: 'Enter soil moisture between 0% and 100%.',
		validationFieldRequired: 'Please select a field first.',
		errorOfflineSaved: 'Could not reach the server. Showing the last saved information instead.',
		errorNetworkRetry: 'Connection trouble right now. Please try again in a moment.'
	},
	hi: {
		greetingMorning: 'सुप्रभात',
		greetingAfternoon: 'नमस्ते',
		greetingEvening: 'शुभ संध्या',
		farmOverviewSub: 'आज आपके खेतों में क्या ध्यान देने लायक है, यहाँ देखें।',
		fieldsTrackedLabel: 'खेत जुड़े हैं',
		todaysActions: 'आज के मुख्य काम',
		allClearTitle: 'अभी कोई जरूरी काम नहीं है',
		allClearBody: 'जिन खेतों की जाँच हुई है, वे ठीक लग रहे हैं। नया डेटा जोड़ने के लिए नीचे किसी भी खेत को खोलें।',
		fieldsTitle: 'आपके खेत',
		weatherTitle: 'स्थानीय मौसम',
		detailedSectionTitle: 'नमी का ग्राफ और आज की सिंचाई सूची',
		detailedSectionToggleShow: 'ग्राफ और सूची देखें',
		detailedSectionToggleHide: 'ग्राफ और सूची छिपाएं',
		showTechnicalDetails: 'तकनीकी जानकारी देखें',
		hideTechnicalDetails: 'तकनीकी जानकारी छिपाएं',
		talkToVerdant: 'वर्दंट से बात करें',
		navHome: 'होम',
		navFields: 'खेत',
		navWatering: 'सिंचाई',
		navWeather: 'मौसम',
		navReports: 'रिपोर्ट',
		navRecord: 'जाँच दर्ज करें',
		navSettings: 'सेटिंग्स',
		navHelp: 'सहायता',
		goodRange: 'सही स्तर',
		currentMoisture: 'मिट्टी की नमी',
		soilWaterLabel: 'मिट्टी की नमी',
		nextStep: 'आगे क्या करें',
		rainExpected: 'बारिश की संभावना',
		noRainExpected: 'आगे मौसम सूखा है',
		missingLocationHint: 'स्थानीय बारिश की जानकारी के लिए खेत का स्थान जोड़ें।',
		addLocationCta: 'खेत का स्थान जोड़ें',
		recordReadingCta: 'मिट्टी की जाँच लिखें',
		checkSensorCta: 'सेंसर जाँचें',
		reviewFieldCta: 'खेत का विवरण देखें',
		offlineBannerTitle: 'आप सहेजी गई पुरानी जानकारी देख रहे हैं',
		offlineBannerBody: 'अभी इंटरनेट से संपर्क नहीं हो पा रहा है। नीचे दिख रही जानकारी पहले इस फोन पर सहेजी गई थी।',
		cachedDataWarning: 'यह फोन में सहेजी गई पुरानी जानकारी है (लाइव नहीं)',
		reconnectingLabel: 'संपर्क जाँचा जा रहा है',
		retryLabel: 'फिर से कोशिश करें',
		justNow: 'अभी जाँचा गया',
		minutesAgo: '{n} मिनट पहले जाँचा गया',
		hoursAgo: '{n} घंटे पहले जाँचा गया',
		daysAgo: '{n} दिन पहले जाँचा गया',
		notRecordedYet: 'अभी तक कोई जाँच दर्ज नहीं हुई',
		liveWeather: 'ताज़ा मौसम जानकारी',
		cachedWeather: 'हाल की सहेजी गई जानकारी',
		savedWeather: 'पुरानी सहेजी गई मौसम जानकारी',
		noWeatherLocation: 'स्थान दर्ज नहीं है',
		weatherUnavailable: 'मौसम की जानकारी अभी उपलब्ध नहीं है',
		predictionNoteOutdated: 'ताज़ा मिट्टी की जाँच पुरानी होने के कारण पूर्वानुमान रोक दिया गया है।',
		predictionNoteLimited: 'यह अनुमान खेत के हालिया बदलाव पर आधारित है क्योंकि मॉडल के पास इस मिट्टी का सीमित डेटा है।',
		askSuggestedQuestions: [
			'आज किस खेत को पानी की जरूरत है?',
			'क्या किसी खेत में पानी ज्यादा हो रहा है?',
			'किस खेत की जाँच सबसे पुरानी है?',
			'क्या जल्द बारिश होने वाली है?'
		],
		speechConfirmTitle: 'क्या आपका मतलब यह था:',
		speechConfirmYes: 'हाँ, यही बताएं',
		speechConfirmRetry: 'दोबारा बोलें',
		validationMoistureRange: 'मिट्टी की नमी 0% से 100% के बीच लिखें।',
		validationFieldRequired: 'कृपया पहले एक खेत चुनें।',
		errorOfflineSaved: 'सर्वर से जुड़ नहीं पाए। पहले से सहेजी जानकारी दिखाई जा रही है।',
		errorNetworkRetry: 'नेटवर्क की समस्या है। कृपया कुछ सेकंड बाद फिर कोशिश करें।'
	},
	kn: {
		greetingMorning: 'ಶುಭೋದಯ',
		greetingAfternoon: 'ನಮಸ್ಕಾರ',
		greetingEvening: 'ಶುಭ ಸಂಜೆ',
		farmOverviewSub: 'ಇಂದು ನಿಮ್ಮ ಹೊಲಗಳಲ್ಲಿ ಗಮನಿಸಬೇಕಾದ ವಿಷಯಗಳು ಇಲ್ಲಿವೆ.',
		fieldsTrackedLabel: 'ಹೊಲಗಳು ಸೇರಿವೆ',
		todaysActions: 'ಇಂದಿನ ಪ್ರಮುಖ ಕೆಲಸಗಳು',
		allClearTitle: 'ಸದ್ಯಕ್ಕೆ ಯಾವುದೇ ತುರ್ತು ಕೆಲಸವಿಲ್ಲ',
		allClearBody: 'ಪರಿಶೀಲಿಸಿದ ಹೊಲಗಳು ಸ್ಥಿರವಾಗಿವೆ. ಹೊಸ ತೇವಾಂಶ ದಾಖಲಿಸಲು ಕೆಳಗಿನ ಯಾವುದೇ ಹೊಲವನ್ನು ತೆರೆಯಿರಿ.',
		fieldsTitle: 'ನಿಮ್ಮ ಹೊಲಗಳು',
		weatherTitle: 'ಸ್ಥಳೀಯ ಹವಾಮಾನ',
		detailedSectionTitle: 'ತೇವಾಂಶದ ವಿವರ ಮತ್ತು ಇಂದಿನ ನೀರಾವರಿ ಪಟ್ಟಿ',
		detailedSectionToggleShow: 'ಗ್ರಾಫ್ ಮತ್ತು ಪಟ್ಟಿ ತೋರಿಸಿ',
		detailedSectionToggleHide: 'ಗ್ರಾಫ್ ಮತ್ತು ಪಟ್ಟಿ ಮರೆಮಾಡಿ',
		showTechnicalDetails: 'ತಾಂತ್ರಿಕ ವಿವರಗಳನ್ನು ತೋರಿಸಿ',
		hideTechnicalDetails: 'ತಾಂತ್ರಿಕ ವಿವರಗಳನ್ನು ಮರೆಮಾಡಿ',
		talkToVerdant: 'ವರ್ಡಾಂಟ್ ಜೊತೆ ಮಾತನಾಡಿ',
		navHome: 'ಮುಖಪುಟ',
		navFields: 'ಹೊಲಗಳು',
		navWatering: 'ನೀರಾವರಿ',
		navWeather: 'ಹವಾಮಾನ',
		navReports: 'ವರದಿಗಳು',
		navRecord: 'ತಪಾಸಣೆ ಸೇರಿಸಿ',
		navSettings: 'ಸೆಟ್ಟಿಂಗ್‌ಗಳು',
		navHelp: 'ಸಹಾಯ ಮಾರ್ಗದರ್ಶಿ',
		goodRange: 'ಸರಿಯಾದ ಮಟ್ಟ',
		currentMoisture: 'ಮಣ್ಣಿನ ತೇವಾಂಶ',
		soilWaterLabel: 'ಮಣ್ಣಿನ ತೇವಾಂಶ',
		nextStep: 'ಮುಂದೆ ಏನು ಮಾಡಬೇಕು',
		rainExpected: 'ಮಳೆ ನಿರೀಕ್ಷಿತವಾಗಿದೆ',
		noRainExpected: 'ಮುಂದೆ ಒಣ ಹವೆ ಇದೆ',
		missingLocationHint: 'ಸ್ಥಳೀಯ ಮಳೆ ಮಾಹಿತಿಗೆ ಹೊಲದ ಸ್ಥಳವನ್ನು ಸೇರಿಸಿ.',
		addLocationCta: 'ಹೊಲದ ಸ್ಥಳ ಸೇರಿಸಿ',
		recordReadingCta: 'ತೇವಾಂಶ ದಾಖಲಿಸಿ',
		checkSensorCta: 'ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ',
		reviewFieldCta: 'ಹೊಲದ ವಿವರ ನೋಡಿ',
		offlineBannerTitle: 'ನೀವು ಉಳಿಸಿದ ಹಳೆಯ ಮಾಹಿತಿಯನ್ನು ನೋಡುತ್ತಿದ್ದೀರಿ',
		offlineBannerBody: 'ಈಗ ಇಂಟರ್ನೆಟ್ ಸಂಪರ್ಕ ಇಲ್ಲ. ಕೆಳಗಿನ ಮಾಹಿತಿಯನ್ನು ಈ ಹಿಂದೆ ಈ ಫೋನ್‌ನಲ್ಲಿ ಉಳಿಸಲಾಗಿತ್ತು.',
		cachedDataWarning: 'ಇದು ಫೋನ್‌ನಲ್ಲಿ ಉಳಿಸಿದ ಹಳೆಯ ಪ್ರತಿ (ಲೈವ್ ಅಲ್ಲ)',
		reconnectingLabel: 'ಸಂಪರ್ಕ ಪರಿಶೀಲಿಸಲಾಗುತ್ತಿದೆ',
		retryLabel: 'ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ',
		justNow: 'ಈಗಷ್ಟೇ ಅಳೆಯಲಾಗಿದೆ',
		minutesAgo: '{n} ನಿಮಿಷಗಳ ಹಿಂದೆ ಅಳೆಯಲಾಗಿದೆ',
		hoursAgo: '{n} ಗಂಟೆಗಳ ಹಿಂದೆ ಅಳೆಯಲಾಗಿದೆ',
		daysAgo: '{n} ದಿನಗಳ ಹಿಂದೆ ಅಳೆಯಲಾಗಿದೆ',
		notRecordedYet: 'ಇನ್ನೂ ಯಾವುದೇ ತೇವಾಂಶ ದಾಖಲಾಗಿಲ್ಲ',
		liveWeather: 'ತಾಜಾ ಹವಾಮಾನ',
		cachedWeather: 'ಇತ್ತೀಚೆಗೆ ಉಳಿಸಿದ ಹವಾಮಾನ',
		savedWeather: 'ಹಳೆಯ ಉಳಿಸಿದ ಹವಾಮಾನ ದಾಖಲೆ',
		noWeatherLocation: 'ಸ್ಥಳ ಸೇರಿಸಿಲ್ಲ',
		weatherUnavailable: 'ಹವಾಮಾನ ಮಾಹಿತಿ ಈಗ ಲಭ್ಯವಿಲ್ಲ',
		predictionNoteOutdated: 'ಕೊನೆಯ ತೇವಾಂಶ ದಾಖಲೆ ತುಂಬಾ ಹಳೆಯದಾಗಿರುವುದರಿಂದ ಮುನ್ಸೂಚನೆ ನಿಲ್ಲಿಸಲಾಗಿದೆ.',
		predictionNoteLimited: 'ಈ ಮಣ್ಣಿನ ಮಾಹಿತಿ ಕಡಿಮೆ ಇರುವುದರಿಂದ ಸ್ಥಳೀಯ ಬದಲಾವಣೆಯ ಆಧಾರದ ಮೇಲೆ ಅಂದಾಜು ತೋರಿಸಲಾಗಿದೆ.',
		askSuggestedQuestions: [
			'ಇಂದು ಯಾವ ಹೊಲಕ್ಕೆ ನೀರು ಬೇಕು?',
			'ಯಾವ ಹೊಲದಲ್ಲಿ ನೀರು ಹೆಚ್ಚಾಗಿರಬಹುದು?',
			'ಯಾವ ಹೊಲದ ಅಳತೆ ತುಂಬಾ ಹಳೆಯದು?',
			'ಬೇಗ ಮಳೆ ಬರುವ ಸಾಧ್ಯತೆ ಇದೆಯೇ?'
		],
		speechConfirmTitle: 'ನೀವು ಕೇಳಿದ್ದು ಇದೇನಾ:',
		speechConfirmYes: 'ಹೌದು, ಇದನ್ನು ತಿಳಿಸಿ',
		speechConfirmRetry: 'ಮತ್ತೆ ಕೇಳಿ',
		validationMoistureRange: 'ಮಣ್ಣಿನ ತೇವಾಂಶವನ್ನು 0% ರಿಂದ 100% ಒಳಗೆ ನಮೂದಿಸಿ.',
		validationFieldRequired: 'ದಯವಿಟ್ಟು ಮೊದಲು ಒಂದು ಹೊಲವನ್ನು ಆಯ್ಕೆಮಾಡಿ.',
		errorOfflineSaved: 'ಸರ್ವರ್ ಸಂಪರ್ಕಿಸಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ. ಬದಲಾಗಿ ಹಿಂದೆ ಉಳಿಸಿದ ಮಾಹಿತಿಯನ್ನು ತೋರಿಸಲಾಗುತ್ತಿದೆ.',
		errorNetworkRetry: 'ಸಂಪರ್ಕದಲ್ಲಿ ತೊಂದರೆ ಇದೆ. ದಯವಿಟ್ಟು ಸ್ವಲ್ಪ ಸಮಯದ ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.'
	},
	ta: {
		greetingMorning: 'காலை வணக்கம்',
		greetingAfternoon: 'மதிய வணக்கம்',
		greetingEvening: 'மாலை வணக்கம்',
		farmOverviewSub: 'இன்று உங்கள் வயல்களில் கவனிக்க வேண்டியவை இங்கே.',
		fieldsTrackedLabel: 'வயல்கள் இணைக்கப்பட்டுள்ளன',
		todaysActions: 'இன்றைய முக்கியப் பணிகள்',
		allClearTitle: 'இப்போது அவசர வேலை எதுவும் இல்லை',
		allClearBody: 'சரிபார்க்கப்பட்ட வயல்கள் சீராக உள்ளன. புதிய அளவீட்டை சேர்க்க கீழே உள்ள வயலைத் திறக்கவும்.',
		fieldsTitle: 'உங்கள் வயல்கள்',
		weatherTitle: 'உள்ளூர் வானிலை',
		detailedSectionTitle: 'மண் ஈரப்பதம் விவரமும் இன்றைய அட்டவணையும்',
		detailedSectionToggleShow: 'வரைபடம் மற்றும் அட்டவணை காட்டு',
		detailedSectionToggleHide: 'வரைபடம் மற்றும் அட்டவணை மறை',
		showTechnicalDetails: 'தொழில்நுட்ப விவரங்களைக் காட்டு',
		hideTechnicalDetails: 'தொழில்நுட்ப விவரங்களை மறை',
		talkToVerdant: 'வெர்டன்டுடன் பேசு',
		navHome: 'முகப்பு',
		navFields: 'வயல்கள்',
		navWatering: 'நீர்ப்பாசனம்',
		navWeather: 'வானிலை',
		navReports: 'அறிக்கைகள்',
		navRecord: 'அளவீடு சேர்',
		navSettings: 'அமைப்புகள்',
		navHelp: 'உதவி வழிகாட்டி',
		goodRange: 'உகந்த வரம்பு',
		currentMoisture: 'மண் ஈரப்பதம்',
		soilWaterLabel: 'மண் ஈரப்பதம்',
		nextStep: 'அடுத்த நடவடிக்கை',
		rainExpected: 'மழை பெய்ய வாய்ப்பு உள்ளது',
		noRainExpected: 'வறண்ட வானிலை தொடரும்',
		missingLocationHint: 'உள்ளூர் மழை முன்னறிவிப்பைப் பெற வயலின் இருப்பிடத்தைச் சேர்க்கவும்.',
		addLocationCta: 'இருப்பிடம் சேர்க்கவும்',
		recordReadingCta: 'மண் ஈரப்பதம் பதிவு செய்',
		checkSensorCta: 'சென்சாரை சரிபார்',
		reviewFieldCta: 'வயல் விவரம் பார்',
		offlineBannerTitle: 'முன்பு சேமித்த பழைய தரவைப் பார்க்கிறீர்கள்',
		offlineBannerBody: 'இப்போது இணைய இணைப்பு இல்லை. கீழே உள்ள தரவு முன்பு இந்தக் கருவியில் சேமிக்கப்பட்டது.',
		cachedDataWarning: 'தொலைபேசியில் சேமித்த பழைய தரவு (நேரடி அல்ல)',
		reconnectingLabel: 'இணைப்பு சரிபார்க்கப்படுகிறது',
		retryLabel: 'மீண்டும் முயற்சி',
		justNow: 'இப்போதுதான் அளவிடப்பட்டது',
		minutesAgo: '{n} நிமிடம் முன் அளவிடப்பட்டது',
		hoursAgo: '{n} மணி நேரம் முன் அளவிடப்பட்டது',
		daysAgo: '{n} நாட்கள் முன் அளவிடப்பட்டது',
		notRecordedYet: 'இதுவரை ஈரப்பதம் பதிவு செய்யப்படவில்லை',
		liveWeather: 'நேரடி வானிலை',
		cachedWeather: 'சமீபத்திய வானிலை',
		savedWeather: 'பழைய வானிலை பதிவு',
		noWeatherLocation: 'இருப்பிடம் இல்லை',
		weatherUnavailable: 'வானிலை தகவல் இப்போது இல்லை',
		predictionNoteOutdated: 'கடைசி அளவீடு பழையதாக உள்ளதால் 24 மணி கணிப்பு நிறுத்தப்பட்டுள்ளது.',
		predictionNoteLimited: 'இந்த வகை மண்ணின் தரவு குறைவாக உள்ளதால் தோராயமான கணிப்பு காட்டப்படுகிறது.',
		askSuggestedQuestions: [
			'இன்று எந்த வயலுக்கு நீர் பாய்ச்ச வேண்டும்?',
			'எந்த வயலில் அதிக ஈரப்பதம் இருக்கலாம்?',
			'எந்த வயலின் அளவீடு பழையதாக உள்ளது?',
			'விரைவில் மழை வர வாய்ப்பு உள்ளதா?'
		],
		speechConfirmTitle: 'நீங்கள் கேட்டது இதுதானா:',
		speechConfirmYes: 'ஆம், இதைக் காட்டு',
		speechConfirmRetry: 'மீண்டும் பேசவும்',
		validationMoistureRange: 'மண் ஈரப்பதத்தை 0% முதல் 100% வரை உள்ளிடவும்.',
		validationFieldRequired: 'முதலில் ஒரு வயலைத் தேர்ந்தெடுக்கவும்.',
		errorOfflineSaved: 'சேவையகத்தை அடைய முடியவில்லை. முன்பு சேமித்த தரவு காட்டப்படுகிறது.',
		errorNetworkRetry: 'இணைய இணைப்புச் சிக்கல். சிறிது நேரம் கழித்து மீண்டும் முயற்சிக்கவும்.'
	}
};

export function pt(lang: Language | string): TranslationRecord {
	if (lang === 'hi' || lang === 'kn' || lang === 'ta') return PLAIN_TEXT[lang];
	return PLAIN_TEXT.en;
}

export function formatReadingAge(hours: number | null | undefined, recordedAt: string | null | undefined, lang: Language | string): string {
	const copy = pt(lang);
	let effectiveHours = hours;
	if ((effectiveHours === null || effectiveHours === undefined) && recordedAt) {
		const ms = Date.now() - new Date(recordedAt).getTime();
		if (Number.isFinite(ms) && ms >= 0) {
			effectiveHours = ms / 3600000;
		}
	}
	if (effectiveHours === null || effectiveHours === undefined || !Number.isFinite(effectiveHours)) {
		return copy.notRecordedYet;
	}
	if (effectiveHours < 0.25) return copy.justNow;
	if (effectiveHours < 1) {
		return copy.minutesAgo.replace('{n}', String(Math.max(1, Math.round(effectiveHours * 60))));
	}
	if (effectiveHours < 24) {
		return copy.hoursAgo.replace('{n}', String(Math.round(effectiveHours)));
	}
	return copy.daysAgo.replace('{n}', String(Math.max(1, Math.round(effectiveHours / 24))));
}

export function formatTimeAgoIso(iso: string | null | undefined, lang: Language | string): string {
	if (!iso) return pt(lang).notRecordedYet;
	const ms = Date.now() - new Date(iso).getTime();
	if (!Number.isFinite(ms) || ms < 0) return pt(lang).justNow;
	const mins = Math.round(ms / 60000);
	if (mins < 2) return lang === 'hi' ? 'अभी' : lang === 'kn' ? 'ಈಗಷ್ಟೇ' : lang === 'ta' ? 'இப்போது' : 'Just now';
	if (mins < 60) {
		if (lang === 'hi') return `${mins} मिनट पहले`;
		if (lang === 'kn') return `${mins} ನಿಮಿಷ ಹಿಂದೆ`;
		if (lang === 'ta') return `${mins} நிமிடம் முன்`;
		return `${mins} min ago`;
	}
	const hrs = Math.round(mins / 60);
	if (hrs < 24) {
		if (lang === 'hi') return `${hrs} घंटे पहले`;
		if (lang === 'kn') return `${hrs} ಗಂಟೆ ಹಿಂದೆ`;
		if (lang === 'ta') return `${hrs} மணி முன்`;
		return `${hrs} hr ago`;
	}
	const days = Math.max(1, Math.round(hrs / 24));
	if (lang === 'hi') return `${days} दिन पहले`;
	if (lang === 'kn') return `${days} ದಿನ ಹಿಂದೆ`;
	if (lang === 'ta') return `${days} நாள் முன்`;
	return `${days} days ago`;
}

export function resolveStatusCode(decision: Partial<FieldDecision>): FarmerStatusCode {
	const raw = decision.status_code;
	if (
		raw === 'irrigation_recommended' ||
		raw === 'check_before_watering' ||
		raw === 'no_watering_needed' ||
		raw === 'possible_excess_moisture' ||
		raw === 'measurement_needed' ||
		raw === 'sensor_needs_attention'
	) {
		return raw;
	}
	switch (decision.decision_category) {
		case 'irrigation_needed':
			return 'irrigation_recommended';
		case 'monitor_closely':
			return 'check_before_watering';
		case 'excess_moisture_risk':
			return 'possible_excess_moisture';
		case 'insufficient_data':
			return decision.sensor_identifiers?.length ? 'sensor_needs_attention' : 'measurement_needed';
		default:
			return 'no_watering_needed';
	}
}

const STATUS_LABELS: Record<'en' | 'hi' | 'kn' | 'ta', Record<FarmerStatusCode, string>> = {
	en: {
		irrigation_recommended: 'Water needed today',
		check_before_watering: 'Check before watering',
		no_watering_needed: 'Soil moisture is fine',
		possible_excess_moisture: 'May have extra water',
		measurement_needed: 'Needs soil check',
		sensor_needs_attention: 'Check field sensor'
	},
	hi: {
		irrigation_recommended: 'आज पानी देने की जरूरत है',
		check_before_watering: 'पानी देने से पहले जाँच करें',
		no_watering_needed: 'नमी अभी ठीक है',
		possible_excess_moisture: 'पानी ज्यादा हो सकता है',
		measurement_needed: 'मिट्टी की नई जाँच जरूरी है',
		sensor_needs_attention: 'खेत का सेंसर जाँचें'
	},
	kn: {
		irrigation_recommended: 'ಇಂದು ನೀರು ಅಗತ್ಯವಿದೆ',
		check_before_watering: 'ನೀರು ಕೊಡುವ ಮೊದಲು ಪರಿಶೀಲಿಸಿ',
		no_watering_needed: 'ತೇವಾಂಶ ಈಗ ಸರಿಯಾಗಿದೆ',
		possible_excess_moisture: 'ನೀರು ಹೆಚ್ಚಾಗಿರಬಹುದು',
		measurement_needed: 'ಹೊಸ ಮಣ್ಣಿನ ತಪಾಸಣೆ ಬೇಕು',
		sensor_needs_attention: 'ಹೊಲದ ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ'
	},
	ta: {
		irrigation_recommended: 'இன்று நீர் பாய்ச்ச வேண்டும்',
		check_before_watering: 'நீர் பாய்ச்சும் முன் மண் சரிபார்',
		no_watering_needed: 'மண் ஈரப்பதம் சரியாக உள்ளது',
		possible_excess_moisture: 'அதிக ஈரப்பதம் இருக்கலாம்',
		measurement_needed: 'மண் ஈரப்பத சோதனை தேவை',
		sensor_needs_attention: 'வயல் சென்சாரை சரிபார்க்கவும்'
	}
};

export function getStatusMeta(decision: Partial<FieldDecision>, lang: Language | string = 'en'): StatusMeta {
	const code = resolveStatusCode(decision);
	const l = lang === 'hi' || lang === 'kn' || lang === 'ta' ? lang : 'en';
	const label = STATUS_LABELS[l][code];

	switch (code) {
		case 'irrigation_recommended':
			return {
				code,
				label,
				shortAction: l === 'hi' ? 'पानी देने की योजना देखें' : l === 'kn' ? 'ನೀರು ಕೊಡುವ ವಿವರ ನೋಡಿ' : l === 'ta' ? 'நீர்ப்பாசனத் திட்டம் பார்' : 'Check watering plan',
				icon: 'droplets',
				tone: 'danger',
				badgeBg: 'bg-[var(--status-danger-bg)] border-[color-mix(in_srgb,var(--status-danger-text)_28%,transparent)]',
				badgeText: 'text-[var(--status-danger-text)]',
				dotBg: 'bg-[var(--status-danger-text)]'
			};
		case 'check_before_watering':
			return {
				code,
				label,
				shortAction: pt(l).recordReadingCta,
				icon: 'alert-triangle',
				tone: 'warning',
				badgeBg: 'bg-[var(--status-warn-bg)] border-[color-mix(in_srgb,var(--status-warn-text)_28%,transparent)]',
				badgeText: 'text-[var(--status-warn-text)]',
				dotBg: 'bg-[var(--status-warn-text)]'
			};
		case 'possible_excess_moisture':
			return {
				code,
				label,
				shortAction: l === 'hi' ? 'अभी सिंचाई रोकें और जाँचें' : l === 'kn' ? 'ಈಗ ನೀರು ನಿಲ್ಲಿಸಿ ಪರಿಶೀಲಿಸಿ' : l === 'ta' ? 'நீர் பாய்ச்சுவதை நிறுத்தி சரிபார்' : 'Hold watering and inspect soil',
				icon: 'cloud-rain',
				tone: 'warning',
				badgeBg: 'bg-[var(--status-info-soft)] border-[color-mix(in_srgb,var(--status-info)_28%,transparent)]',
				badgeText: 'text-[var(--status-info)]',
				dotBg: 'bg-[var(--status-info)]'
			};
		case 'sensor_needs_attention':
			return {
				code,
				label,
				shortAction: pt(l).checkSensorCta,
				icon: 'radio',
				tone: 'warning',
				badgeBg: 'bg-[var(--status-warn-bg)] border-[color-mix(in_srgb,var(--status-warn-text)_28%,transparent)]',
				badgeText: 'text-[var(--status-warn-text)]',
				dotBg: 'bg-[var(--status-warn-text)]'
			};
		case 'measurement_needed':
			return {
				code,
				label,
				shortAction: pt(l).recordReadingCta,
				icon: 'clipboard-list',
				tone: 'neutral',
				badgeBg: 'bg-[var(--status-neutral-bg)] border-[var(--border-hairline)]',
				badgeText: 'text-[var(--status-neutral-text)]',
				dotBg: 'bg-[var(--text-muted)]'
			};
		case 'no_watering_needed':
		default:
			return {
				code,
				label,
				shortAction: pt(l).reviewFieldCta,
				icon: 'check-circle',
				tone: 'accent',
				badgeBg: 'bg-[var(--status-ok-bg)] border-[color-mix(in_srgb,var(--status-ok-text)_26%,transparent)]',
				badgeText: 'text-[var(--status-ok-text)]',
				dotBg: 'bg-[var(--status-ok-text)]'
			};
	}
}

export function formatLitresCompact(litres: number | null | undefined): string {
	if (litres === null || litres === undefined || !Number.isFinite(litres)) return '—';
	if (Math.abs(litres) >= 100000) return `${(litres / 1000).toFixed(0)}k L`;
	if (Math.abs(litres) >= 10000) return `${(litres / 1000).toFixed(1)}k L`;
	return `${Math.round(litres).toLocaleString()} L`;
}
