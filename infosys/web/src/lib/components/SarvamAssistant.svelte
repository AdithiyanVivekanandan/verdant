<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { marked } from 'marked';
	import Icon from './Icon.svelte';
	import Chart from './Chart.svelte';
	import MoistureRangeBar from './MoistureRangeBar.svelte';
	import { api, ApiError, getAuthToken } from '$lib/api';
	import { currentLanguage, setLanguage, pickLang } from '$lib/i18n';
	import { resolveMoistureProvenance } from '$lib/cropIdentity';
	import {
		pt,
		getStatusMeta
	} from '$lib/plainLanguage';
	import { assistantQueuedPrompt, assistantBriefContext } from '$lib/stores/assistant';
	import type {
		CopilotActionCard,
		CopilotResponse,
		ChartSpec,
		ConversationDetail,
		FieldDecision,
		KnowledgeCitation,
		VoiceSessionResponse
	} from '$lib/types';

	const CONV_STORAGE_KEY = 'verdant_active_conv_id';

	interface Props {
		open?: boolean;
		onClose?: () => void;
	}

	type VoiceState =
		| 'idle'
		| 'connecting'
		| 'listening'
		| 'processing'
		| 'calling_tools'
		| 'speaking'
		| 'interrupted'
		| 'reconnecting'
		| 'error';

	interface ChatMessage {
		id: string;
		role: 'user' | 'assistant' | 'error';
		content: string;
		summary?: string;
		intent?: string;
		responseMode?: string;
		timestamp: Date;
		needsConfirmation?: boolean;
		clarificationPrompt?: string;
		fields?: FieldDecision[];
		charts?: ChartSpec[];
		warnings?: string[];
		nextSteps?: string[];
		technicalNotes?: string[];
		citations?: KnowledgeCitation[];
		knowledgeClaimMode?: string;
		action?: CopilotActionCard | null;
		actionState?: 'idle' | 'running' | 'done' | 'cancelled' | 'failed';
		actionError?: string;
		predictedQuestions?: string[];
		showChart?: boolean;
		showFieldDetails?: boolean;
		showTechnical?: boolean;
	}

	function toggleMsgDisclosure(msgId: string, key: 'showChart' | 'showFieldDetails' | 'showTechnical') {
		messages = messages.map((m) => (m.id === msgId ? { ...m, [key]: !m[key] } : m));
	}

	let { open = false, onClose }: Props = $props();

	let messages: ChatMessage[] = $state([]);
	let inputText = $state('');
	let loading = $state(false);
	let sessionId = $state('');
	let activeRequestAbort: AbortController | null = null;
	let scrollContainer: HTMLDivElement | null = $state(null);
	let inputEl: HTMLInputElement | null = $state(null);

	// Voice session state
	let voiceActive = $state(false);
	let voiceState = $state<VoiceState>('idle');
	let voiceStatusNote = $state('');
	let voiceMuted = $state(false);
	let voiceSession: VoiceSessionResponse | null = $state(null);
	let voiceWs: WebSocket | null = null;
	let recognition: any = null;
	let activeAudio: HTMLAudioElement | null = null;
	let liveTranscript = $state('');
	let lastSpokenReply = $state('');
	let lastSpokenLang = $state('en');

	let copy = $derived(pt($currentLanguage));

	let statusLabels: Record<VoiceState, string> = $derived(
		pickLang($currentLanguage, {
			hi: {
				idle: 'बोलने के लिए तैयार',
				connecting: 'आवाज़ जुड़ रही है',
				listening: 'सुन रहे हैं...',
				processing: 'सवाल समझ रहे हैं...',
				calling_tools: 'खेत की जानकारी देख रहे हैं...',
				speaking: 'जवाब बोल रहे हैं',
				interrupted: 'रुका हुआ',
				reconnecting: 'फिर जुड़ रहे हैं',
				error: 'आवाज़ उपलब्ध नहीं है'
			},
			kn: {
				idle: 'ಮಾತನಾಡಲು ಸಿದ್ಧ',
				connecting: 'ಧ್ವನಿ ಸಂಪರ್ಕಿಸಲಾಗುತ್ತಿದೆ',
				listening: 'ಆಲಿಸಲಾಗುತ್ತಿದೆ...',
				processing: 'ಪ್ರಶ್ನೆಯನ್ನು ಅರ್ಥಮಾಡಿಕೊಳ್ಳಲಾಗುತ್ತಿದೆ...',
				calling_tools: 'ಹೊಲದ ಮಾಹಿತಿ ನೋಡಲಾಗುತ್ತಿದೆ...',
				speaking: 'ಉತ್ತರ ಹೇಳಲಾಗುತ್ತಿದೆ',
				interrupted: 'ನಿಲ್ಲಿಸಲಾಗಿದೆ',
				reconnecting: 'ಮತ್ತೆ ಸಂಪರ್ಕಿಸಲಾಗುತ್ತಿದೆ',
				error: 'ಧ್ವನಿ ಲಭ್ಯವಿಲ್ಲ'
			},
			en: {
				idle: 'Ready to listen',
				connecting: 'Connecting voice',
				listening: 'Listening...',
				processing: 'Understanding...',
				calling_tools: 'Checking field data...',
				speaking: 'Speaking reply',
				interrupted: 'Paused',
				reconnecting: 'Reconnecting',
				error: 'Voice unavailable'
			}
		})
	);

	function renderSafeMarkdown(raw: string): string {
		const cleaned = (raw || '')
			.replace(/https?:\/\/(?:localhost|127\.0\.0\.1)(?::\d+)?(\/[^\s)\]]*)/gi, '$1')
			.replace(/</g, '&lt;')
			.replace(/>/g, '&gt;');
		return marked.parse(cleaned, { async: false }) as string;
	}

	function handleMarkdownClick(event: MouseEvent) {
		const target = event.target as HTMLElement | null;
		const anchor = target?.closest('a') as HTMLAnchorElement | null;
		if (!anchor) return;
		const href = anchor.getAttribute('href') || '';
		if (href.startsWith('/')) {
			event.preventDefault();
			onClose?.();
			goto(href);
		}
	}

	async function scrollToBottom() {
		await tick();
		if (scrollContainer) {
			scrollContainer.scrollTop = scrollContainer.scrollHeight;
		}
	}

	function stopGeneration() {
		if (activeRequestAbort) {
			activeRequestAbort.abort();
			activeRequestAbort = null;
		}
		loading = false;
	}

	async function sendMessage(text?: string, asrConfidence?: number, briefContextOverride?: Record<string, any> | null) {
		const trimmed = (text ?? inputText).trim();
		if (!trimmed || loading) return;

		if (!text) inputText = '';

		const userMsg: ChatMessage = {
			id: `u-${Date.now()}`,
			role: 'user',
			content: trimmed,
			timestamp: new Date()
		};
		messages = [...messages, userMsg];
		await scrollToBottom();

		if (voiceActive && voiceWs && voiceWs.readyState === WebSocket.OPEN) {
			voiceWs.send(
				JSON.stringify({
					type: 'user_transcript',
					text: trimmed,
					language: $currentLanguage,
					asr_confidence: asrConfidence,
					eou_delay_ms: 0
				})
			);
			return;
		}

		loading = true;
		activeRequestAbort = new AbortController();

		const farmerCtx = briefContextOverride
			? {
					brief_context: briefContextOverride,
					field_id: briefContextOverride.field_id
				}
			: undefined;

		try {
			const res = await api.post<CopilotResponse>(
				'/api/v1/copilot/chat',
				{
					message: trimmed,
					language: $currentLanguage,
					session_id: sessionId || undefined,
					conversation_id: sessionId || undefined,
					client_idempotency_key: crypto.randomUUID(),
					asr_confidence: asrConfidence,
					farmer_context: farmerCtx
				},
				{
					signal: activeRequestAbort.signal,
					timeoutMs: 45000
				}
			);

			const activeCid = res.conversation_id || res.session_id;
			if (activeCid) {
				sessionId = activeCid;
				try {
					localStorage.setItem(CONV_STORAGE_KEY, activeCid);
				} catch {}
			}

			const autoShowChart =
				res.intent === 'weather_irrigation' ||
				res.intent === 'water_usage' ||
				res.intent === 'change_since_yesterday';

			const assistantMsg: ChatMessage = {
				id: res.assistant_message_id || `a-${Date.now()}`,
				role: 'assistant',
				content: res.reply,
				summary: res.summary,
				intent: res.intent,
				responseMode: res.response_mode,
				timestamp: new Date(),
				needsConfirmation: Boolean(res.needs_confirmation),
				clarificationPrompt: res.clarification_prompt || res.reply,
				fields: res.fields,
				charts: res.charts,
				warnings: res.warnings,
				nextSteps: res.next_steps,
				technicalNotes: res.technical_notes,
				citations: res.citations,
				knowledgeClaimMode: res.knowledge_claim_mode,
				action: res.action,
				actionState: 'idle',
				predictedQuestions: res.predictedQuestions,
				showChart: autoShowChart,
				showFieldDetails: false,
				showTechnical: false
			};
			messages = [...messages, assistantMsg];
		} catch (err: any) {
			if (err instanceof ApiError && err.code === 'ABORTED') {
				messages = [
					...messages,
					{
						id: `err-${Date.now()}`,
						role: 'error',
						content: $currentLanguage === 'hi' ? 'सवाल रोक दिया गया।' : $currentLanguage === 'kn' ? 'ಪ್ರಶ್ನೆ ನಿಲ್ಲಿಸಲಾಗಿದೆ.' : 'Stopped.',
						timestamp: new Date()
					}
				];
			} else {
				const errMsg = copy.errorNetworkRetry;
				messages = [
					...messages,
					{
						id: `err-${Date.now()}`,
						role: 'error',
						content: err instanceof ApiError && err.status === 400 ? err.message : errMsg,
						timestamp: new Date()
					}
				];
			}
		} finally {
			loading = false;
			activeRequestAbort = null;
			await scrollToBottom();
		}
	}

	async function executeAction(msgId: string) {
		const idx = messages.findIndex((m) => m.id === msgId);
		if (idx < 0) return;
		const card = messages[idx].action;
		if (!card) return;

		messages[idx] = { ...messages[idx], actionState: 'running', actionError: undefined };

		try {
			if (card.confirmation_id) {
				await api.post('/api/v1/agent/confirm', { confirmation_id: card.confirmation_id });
			} else if (card.type === 'ACCEPT_SCHEDULE' && card.schedule_id) {
				await api.post(`/api/v1/irrigation/schedule/${card.schedule_id}/accept`, {});
			} else if (card.type === 'CANCEL_SCHEDULE' && card.schedule_id) {
				await api.post(`/api/v1/irrigation/schedule/${card.schedule_id}/skip`, {
					reason: 'Cancelled from assistant'
				});
			} else if (card.type === 'LOG_IRRIGATION' && card.field_id) {
				await api.post('/api/v1/irrigation/events', {
					field_id: card.field_id,
					water_volume_litres: card.volume ?? null,
					method: 'drip',
					source: 'manual',
					notes: card.note || 'Logged via Verdant assistant'
				});
			} else if (card.type === 'RECORD_READING' && card.field_id && card.moisture != null) {
				await api.post('/api/v1/sensors/readings', {
					field_id: card.field_id,
					moisture_percentage: card.moisture,
					soil_temperature: card.temp ?? null,
					source: 'manual'
				});
			} else if (card.type === 'ADD_FIELD' && card.field) {
				await api.post('/api/v1/fields/', {
					field_name: card.field,
					crop_type: card.crop || 'Rice',
					area_acres: card.area || 1
				});
			} else {
				throw new Error('Could not complete this step because the field information is incomplete.');
			}

			messages[idx] = { ...messages[idx], actionState: 'done' };
		} catch (err: any) {
			messages[idx] = {
				...messages[idx],
				actionState: 'failed',
				actionError: err instanceof ApiError ? err.message : err?.message || copy.errorNetworkRetry
			};
		}
	}

	async function rejectAction(msgId: string) {
		const idx = messages.findIndex((m) => m.id === msgId);
		if (idx < 0) return;
		const card = messages[idx].action;
		if (!card?.confirmation_id) {
			messages[idx] = { ...messages[idx], actionState: 'cancelled' };
			return;
		}
		messages[idx] = { ...messages[idx], actionState: 'running', actionError: undefined };
		try {
			await api.post('/api/v1/agent/reject', {
				confirmation_id: card.confirmation_id,
				reason: 'Farmer cancelled from assistant'
			});
			messages[idx] = { ...messages[idx], actionState: 'cancelled' };
		} catch (err: any) {
			messages[idx] = {
				...messages[idx],
				actionState: 'failed',
				actionError: err instanceof ApiError ? err.message : err?.message || copy.errorNetworkRetry
			};
		}
	}

	function stopAudioPlayback() {
		if (activeAudio) {
			activeAudio.pause();
			activeAudio.src = '';
			activeAudio = null;
		}
		if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
			window.speechSynthesis.cancel();
		}
	}

	function speakResponse(text: string, lang: string, audioBase64?: string, audioMime?: string) {
		lastSpokenReply = text;
		lastSpokenLang = lang;
		if (voiceMuted || !text) return;

		stopAudioPlayback();
		voiceState = 'speaking';

		if (audioBase64 && audioMime) {
			const audio = new Audio(`data:${audioMime};base64,${audioBase64}`);
			activeAudio = audio;
			audio.onended = () => {
				activeAudio = null;
				if (voiceActive) voiceState = recognition ? 'listening' : 'idle';
			};
			audio.onerror = () => {
				activeAudio = null;
				speakViaBrowserTTS(text, lang);
			};
			audio.play().catch(() => speakViaBrowserTTS(text, lang));
			return;
		}

		speakViaBrowserTTS(text, lang);
	}

	function speakViaBrowserTTS(text: string, lang: string) {
		if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
			if (voiceActive) voiceState = recognition ? 'listening' : 'idle';
			return;
		}
		const clean = text.replace(/[#*_`>|[\]()/]/g, ' ').replace(/\s+/g, ' ').trim();
		const utterance = new SpeechSynthesisUtterance(clean);
		utterance.lang = lang === 'hi' ? 'hi-IN' : lang === 'kn' ? 'kn-IN' : lang === 'ta' ? 'ta-IN' : 'en-IN';
		utterance.rate = 0.98;
		utterance.onend = () => {
			if (voiceActive && voiceState === 'speaking') {
				voiceState = recognition ? 'listening' : 'idle';
			}
		};
		utterance.onerror = () => {
			if (voiceActive) voiceState = recognition ? 'listening' : 'idle';
		};
		window.speechSynthesis.speak(utterance);
	}

	function triggerBargeIn() {
		stopAudioPlayback();
		if (voiceWs && voiceWs.readyState === WebSocket.OPEN) {
			voiceWs.send(JSON.stringify({ type: 'barge_in' }));
		}
		voiceState = 'interrupted';
		setTimeout(() => {
			if (voiceActive && voiceState === 'interrupted') {
				voiceState = recognition ? 'listening' : 'idle';
			}
		}, 350);
	}

	function startSpeechRecognition() {
		if (typeof window === 'undefined') return;
		const SR = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition;
		if (!SR) {
			voiceStatusNote =
				$currentLanguage === 'hi'
					? 'इस ब्राउज़र में माइक उपलब्ध नहीं है। नीचे लिखकर पूछें।'
					: $currentLanguage === 'kn'
						? 'ಈ ಬ್ರೌಸರ್‌ನಲ್ಲಿ ಮೈಕ್ ಲಭ್ಯವಿಲ್ಲ. ಕೆಳಗೆ ಟೈಪ್ ಮಾಡಿ ಕೇಳಿ.'
						: 'Microphone voice capture is unavailable here. Type your question below.';
			return;
		}

		const rec = new SR();
		rec.continuous = true;
		rec.interimResults = true;
		rec.lang = $currentLanguage === 'hi' ? 'hi-IN' : $currentLanguage === 'kn' ? 'kn-IN' : $currentLanguage === 'ta' ? 'ta-IN' : 'en-IN';

		rec.onstart = () => {
			if (voiceActive && voiceState !== 'speaking') {
				voiceState = 'listening';
			}
		};

		rec.onspeechstart = () => {
			if (voiceState === 'speaking') {
				triggerBargeIn();
			}
		};

		rec.onresult = (event: any) => {
			let interim = '';
			let finalText = '';
			let minConf: number | undefined;
			for (let i = event.resultIndex; i < event.results.length; i++) {
				const alt = event.results[i][0];
				const segment = alt.transcript;
				if (event.results[i].isFinal) {
					finalText += segment;
					if (typeof alt.confidence === 'number' && alt.confidence > 0) {
						minConf = minConf === undefined ? alt.confidence : Math.min(minConf, alt.confidence);
					}
				} else {
					interim += segment;
				}
			}
			liveTranscript = interim;
			if (finalText.trim()) {
				liveTranscript = '';
				sendMessage(finalText.trim(), minConf);
			}
		};

		rec.onerror = (event: any) => {
			if (event.error === 'not-allowed' || event.error === 'service-not-allowed') {
				voiceStatusNote =
					$currentLanguage === 'hi'
						? 'माइक की अनुमति बंद है। माइक चालू करें या नीचे लिखें।'
						: $currentLanguage === 'kn'
							? 'ಮೈಕ್ ಅನುಮತಿ ಇಲ್ಲ. ಅನುಮತಿ ನೀಡಿ ಅಥವಾ ಕೆಳಗೆ ಟೈಪ್ ಮಾಡಿ.'
							: 'Microphone access was blocked. Allow microphone permission or type below.';
				voiceState = 'error';
			}
		};

		rec.onend = () => {
			if (voiceActive && voiceState !== 'error') {
				try {
					rec.start();
				} catch {}
			}
		};

		try {
			rec.start();
			recognition = rec;
		} catch {
			voiceStatusNote =
				$currentLanguage === 'hi'
					? 'माइक शुरू नहीं हो सका। नीचे लिखकर पूछें।'
					: $currentLanguage === 'kn'
						? 'ಮೈಕ್ ಪ್ರಾರಂಭಿಸಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ. ಕೆಳಗೆ ಟೈಪ್ ಮಾಡಿ.'
						: 'Could not start speech listening in this browser.';
		}
	}

	async function toggleVoiceSession() {
		if (voiceActive) {
			endVoiceSession();
			return;
		}

		voiceActive = true;
		voiceState = 'connecting';
		voiceStatusNote = '';
		liveTranscript = '';

		try {
			const sess = await api.post<VoiceSessionResponse>('/api/v1/voice/session', {
				language: $currentLanguage
			});
			voiceSession = sess;
			sessionId = sess.session_id;

			const wsProto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
			const token = getAuthToken() || '';
			const sep = sess.ws_path.includes('?') ? '&' : `?session_id=${encodeURIComponent(sess.session_id)}&`;
			const wsUrl = `${wsProto}//${window.location.host}${sess.ws_path}${sep}token=${encodeURIComponent(token)}`;
			const ws = new WebSocket(wsUrl);
			voiceWs = ws;

			ws.onopen = () => {
				voiceState = 'listening';
				startSpeechRecognition();
			};

			ws.onmessage = async (event) => {
				try {
					const frame = JSON.parse(event.data);
					if (frame.type === 'session_ready') {
						voiceState = 'listening';
					} else if (frame.type === 'state' && frame.state) {
						voiceState = frame.state as VoiceState;
					} else if (frame.type === 'interrupted') {
						stopAudioPlayback();
						voiceState = 'interrupted';
					} else if (frame.type === 'error') {
						voiceStatusNote = frame.message || copy.errorNetworkRetry;
						voiceState = 'error';
					} else if (frame.type === 'assistant_response') {
						const assistantMsg: ChatMessage = {
							id: `va-${Date.now()}`,
							role: 'assistant',
							content: frame.reply || '',
							summary: frame.spoken_summary,
							timestamp: new Date(),
							needsConfirmation: Boolean(frame.needs_confirmation),
							clarificationPrompt: frame.clarification_prompt || frame.reply,
							fields: frame.fields,
							charts: frame.charts,
							warnings: frame.warnings,
							nextSteps: frame.next_steps
						};
						messages = [...messages, assistantMsg];
						await scrollToBottom();
						speakResponse(
							frame.spoken_summary || frame.reply,
							frame.language || $currentLanguage,
							frame.audio_base64,
							frame.audio_mime
						);
					}
				} catch {}
			};

			ws.onerror = () => {
				voiceStatusNote = copy.errorNetworkRetry;
				voiceState = 'error';
			};

			ws.onclose = () => {
				if (voiceActive && voiceState !== 'error') {
					voiceState = 'idle';
				}
			};
		} catch (err: any) {
			voiceStatusNote = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
			voiceState = 'error';
			voiceActive = false;
		}
	}

	function endVoiceSession() {
		voiceActive = false;
		voiceState = 'idle';
		liveTranscript = '';
		voiceStatusNote = '';
		stopAudioPlayback();

		if (recognition) {
			try {
				recognition.onend = null;
				recognition.stop();
			} catch {}
			recognition = null;
		}
		if (voiceWs) {
			try {
				voiceWs.close();
			} catch {}
			voiceWs = null;
		}
		if (voiceSession?.session_id) {
			api.del(`/api/v1/voice/session/${encodeURIComponent(voiceSession.session_id)}`).catch(() => {});
			voiceSession = null;
		}
	}

	$effect(() => {
		const lang = $currentLanguage;
		if (voiceWs && voiceWs.readyState === WebSocket.OPEN) {
			voiceWs.send(JSON.stringify({ type: 'set_language', language: lang }));
		}
		if (recognition) {
			recognition.lang = lang === 'hi' ? 'hi-IN' : lang === 'kn' ? 'kn-IN' : lang === 'ta' ? 'ta-IN' : 'en-IN';
		}
	});

	$effect(() => {
		const queued = $assistantQueuedPrompt;
		const ctx = $assistantBriefContext;
		if (open && queued) {
			assistantQueuedPrompt.set(null);
			assistantBriefContext.set(null);
			sendMessage(queued, undefined, ctx);
		}
	});

	async function restoreSavedConversation() {
		if (messages.length > 0 || !getAuthToken()) return;
		let savedId = '';
		try {
			savedId = localStorage.getItem(CONV_STORAGE_KEY) || '';
		} catch {}
		if (!savedId) return;
		try {
			const detail = await api.get<ConversationDetail>(`/api/v1/conversations/${encodeURIComponent(savedId)}`);
			if (detail?.conversation?.id) {
				sessionId = detail.conversation.id;
				const hydrated: ChatMessage[] = [];
				for (const m of detail.messages || []) {
					if (m.role !== 'user' && m.role !== 'assistant') continue;
					const sp = (m.structured_payload || {}) as Record<string, any>;
					hydrated.push({
						id: m.id,
						role: m.role,
						content: m.content,
						summary: sp.summary,
						intent: m.intent,
						responseMode: sp.response_mode,
						timestamp: new Date(m.created_at),
						needsConfirmation: Boolean(sp.needs_confirmation),
						clarificationPrompt: sp.clarification_prompt || m.content,
						fields: Array.isArray(sp.fields) ? sp.fields : undefined,
						charts: Array.isArray(sp.charts) ? sp.charts : undefined,
						warnings: Array.isArray(sp.warnings) ? sp.warnings : undefined,
						nextSteps: Array.isArray(sp.next_steps) ? sp.next_steps : undefined,
						technicalNotes: Array.isArray(sp.technical_notes) ? sp.technical_notes : undefined,
						citations: Array.isArray(m.citations) ? m.citations : undefined,
						knowledgeClaimMode: sp.knowledge_claim_mode,
						action: sp.action ?? null,
						actionState: 'idle',
						predictedQuestions: Array.isArray(sp.predictedQuestions) ? sp.predictedQuestions : undefined,
						showChart: false,
						showFieldDetails: false,
						showTechnical: false
					});
				}
				if (hydrated.length > 0) {
					messages = hydrated;
				}
			}
		} catch {
			try {
				localStorage.removeItem(CONV_STORAGE_KEY);
			} catch {}
		}
	}

	onMount(() => {
		restoreSavedConversation();
		const onKeyDown = (e: KeyboardEvent) => {
			if (e.key === 'Escape' && open) {
				onClose?.();
			}
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	});

	onDestroy(() => {
		stopGeneration();
		endVoiceSession();
	});
</script>

{#if open}
	<div
		class="fixed inset-0 z-50 bg-black/35 backdrop-blur-[1px]"
		onclick={() => onClose?.()}
		role="presentation"
	></div>

	<div
		class="fixed right-0 top-0 bottom-0 z-50 w-full sm:w-[480px] lg:w-[540px] flex flex-col bg-[var(--bg-card)] border-l border-[var(--border-hairline)] shadow-2xl"
		role="dialog"
		aria-modal="true"
		aria-label={copy.talkToVerdant}
	>
		<!-- Header -->
		<div class="flex items-center justify-between gap-2 px-4 py-3 border-b border-[var(--border-hairline)] bg-[var(--bg-card)]">
			<div class="flex items-center gap-2.5 min-w-0">
				<span class="h-2.5 w-2.5 shrink-0 rounded-full {voiceActive ? 'bg-[var(--status-warn-text)]' : 'bg-[var(--accent)]'}"></span>
				<div class="min-w-0">
					<h2 class="text-[15px] font-semibold text-[var(--text-primary)] leading-tight truncate">{copy.talkToVerdant}</h2>
					<p class="text-[12px] text-[var(--text-muted)] truncate">
						{#if voiceActive}
							{statusLabels[voiceState]}
						{:else if $currentLanguage === 'hi'}
							आवाज़ या लिखकर अपने खेत के बारे में पूछें
						{:else if $currentLanguage === 'kn'}
							ಧ್ವನಿ ಅಥವಾ ಟೈಪ್ ಮಾಡಿ ನಿಮ್ಮ ಹೊಲದ ಬಗ್ಗೆ ಕೇಳಿ
						{:else}
							Ask by voice or text about any field
						{/if}
					</p>
				</div>
			</div>

			<div class="flex items-center gap-1.5 shrink-0">
				<a
					href="/chat"
					onclick={() => onClose?.()}
					class="inline-flex items-center gap-1 min-h-[38px] px-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[12px] font-medium text-[var(--accent)] hover:border-[var(--accent)]"
					title="Open full multi-thread chat workspace"
				>
					<Icon name="maximize-2" size={13} />
					<span class="hidden min-[380px]:inline">Threads</span>
				</a>

				<select
					value={$currentLanguage}
					onchange={(e) => setLanguage((e.target as HTMLSelectElement).value as any)}
					class="h-10 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-2 text-[12px] font-medium text-[var(--text-primary)]"
					aria-label="Language"
				>
					<option value="en">EN</option>
					<option value="hi">HI</option>
					<option value="kn">KN</option>
					<option value="ta">TA</option>
				</select>

				{#if messages.length > 0}
					<button
						type="button"
						onclick={() => {
							messages = [];
							sessionId = '';
							try {
								localStorage.removeItem(CONV_STORAGE_KEY);
							} catch {}
						}}
						class="flex h-10 w-10 items-center justify-center rounded-md text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-raised)]"
						title="Start over"
						aria-label="Reset conversation"
					>
						<Icon name="rotate-ccw" size={16} />
					</button>
				{/if}

				<button
					type="button"
					onclick={() => onClose?.()}
					class="flex h-10 w-10 items-center justify-center rounded-md text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-raised)]"
					aria-label="Close"
				>
					<Icon name="x" size={18} />
				</button>
			</div>
		</div>

		<!-- Message Stream -->
		<div bind:this={scrollContainer} class="flex-1 overflow-y-auto px-4 py-4 space-y-5 bg-[var(--bg-page)]">
			<!-- Prominent Voice Hero Card (Mockup 07) -->
			<button
				type="button"
				onclick={toggleVoiceSession}
				class="v-press w-full text-left rounded-xl border p-3.5 sm:p-4 flex items-center gap-3.5 cursor-pointer transition-colors {voiceActive
					? 'border-[var(--status-danger-text)] bg-[var(--status-danger-bg)]'
					: 'border-[var(--border-hairline)] bg-[var(--bg-raised)] hover:border-[var(--accent)]'}"
			>
				<div
					class="w-11 h-11 rounded-full flex items-center justify-center shrink-0 {voiceActive
						? 'bg-[var(--status-danger-text)] text-white'
						: 'bg-[var(--accent)] text-[var(--accent-fg)]'}"
				>
					<Icon name={voiceActive ? 'mic-off' : 'mic'} size={18} />
				</div>
				<div class="min-w-0 flex-1">
					<p class="text-[14.5px] font-semibold text-[var(--text-primary)] leading-tight">
						{voiceActive
							? statusLabels[voiceState]
							: $currentLanguage === 'hi'
								? 'अपना सवाल बोलने के लिए टैप करें'
								: $currentLanguage === 'kn'
									? 'ನಿಮ್ಮ ಪ್ರಶ್ನೆಯನ್ನು ಕೇಳಲು ಟ್ಯಾಪ್ ಮಾಡಿ'
									: 'Tap to speak your question'}
					</p>
					<p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">
						English, हिंदी, or ಕನ್ನಡ
					</p>
				</div>
			</button>

			{#if messages.length === 0}
				<div class="v-card p-4 sm:p-5 space-y-3.5">
					<div>
						<h3 class="text-[15.5px] font-semibold text-[var(--text-primary)]">
							{#if $currentLanguage === 'hi'}
								अपने खेत, नमी या बारिश के बारे में पूछें
							{:else if $currentLanguage === 'kn'}
								ನಿಮ್ಮ ಹೊಲ, ತೇವಾಂಶ ಅಥವಾ ಮಳೆಯ ಬಗ್ಗೆ ಕೇಳಿ
							{:else}
								Ask a plain question about your farm
							{/if}
						</h3>
						<p class="text-[13.5px] text-[var(--text-secondary)] mt-1 leading-relaxed">
							{#if $currentLanguage === 'hi'}
								सीधे नीचे किसी सवाल पर टैप करें, लिखें या ऊपर माइक बटन दबाकर बोलें।
							{:else if $currentLanguage === 'kn'}
								ಕೆಳಗಿನ ಪ್ರಶ್ನೆಯನ್ನು ಟ್ಯಾಪ್ ಮಾಡಿ, ಟೈಪ್ ಮಾಡಿ ಅಥವಾ ಮೇಲೆ ಮೈಕ್ ಒತ್ತಿ ಮಾತನಾಡಿ.
							{:else}
								Tap a question below, type your own, or tap above to speak aloud.
							{/if}
						</p>
					</div>

					<div class="space-y-2">
						{#each copy.askSuggestedQuestions as prompt}
							<button
								type="button"
								onclick={() => sendMessage(prompt)}
								class="v-press w-full min-h-[48px] text-left px-3.5 py-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[14px] font-medium text-[var(--text-primary)] hover:border-[var(--accent)] transition-colors cursor-pointer"
							>
								{prompt}
							</button>
						{/each}
					</div>
				</div>
			{/if}

			{#each messages as msg}
				{#if msg.role === 'user'}
					<div class="space-y-1 pt-1 v-settle">
						<span class="font-mono text-[11px] font-semibold tracking-wider text-[var(--text-muted)] block uppercase">
							{$currentLanguage === 'hi' ? 'आपने पूछा' : $currentLanguage === 'kn' ? 'ನೀವು ಕೇಳಿದಿರಿ' : 'YOU ASKED'}
						</span>
						<p class="font-editorial text-[20px] sm:text-[22px] font-medium tracking-[-0.015em] text-[var(--text-primary)] leading-snug">
							{msg.content}
						</p>
					</div>
				{:else if msg.role === 'error'}
					<div class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-3.5 text-[14px] text-[var(--status-danger-text)]">
						<p class="font-medium">{msg.content}</p>
					</div>
				{:else}
					<div class="space-y-3 max-w-full v-settle">
						<div class="v-card p-4 sm:p-5 space-y-3.5">
							<span class="font-mono text-[11px] font-semibold tracking-wider text-[var(--accent)] block">
								{$currentLanguage === 'hi' ? 'वर्दंट मार्गदर्शन' : $currentLanguage === 'kn' ? 'ವರ್ಡಾಂಟ್ ಮಾರ್ಗದರ್ಶನ' : 'VERDANT GUIDANCE'}
							</span>

							<!-- Primary Conversational Reply -->
							<!-- svelte-ignore a11y_no_static_element_interactions -->
							<!-- svelte-ignore a11y_click_events_have_key_events -->
							<div
								class="assistant-markdown text-[15px] text-[var(--text-primary)] leading-relaxed space-y-2"
								onclick={handleMarkdownClick}
							>
								{@html renderSafeMarkdown(msg.content)}
							</div>

							<!-- Speech clarification / confirmation controls -->
							{#if msg.needsConfirmation}
								<div class="rounded-lg border border-[color-mix(in_srgb,var(--status-warn-text)_35%,transparent)] bg-[var(--status-warn-bg)] p-3 space-y-2.5">
									<div class="flex flex-wrap gap-2">
										<button
											type="button"
											onclick={() => sendMessage('yes')}
											class="v-btn-primary v-press min-h-[44px] px-4 text-[13.5px]"
										>
											<Icon name="check" size={15} />
											<span>{copy.speechConfirmYes}</span>
										</button>
										<button
											type="button"
											onclick={() => {
												if (voiceActive) {
													triggerBargeIn();
												} else {
													inputEl?.focus();
												}
											}}
											class="v-btn-secondary v-press min-h-[44px] px-4 text-[13.5px]"
										>
											<Icon name="mic" size={15} />
											<span>{copy.speechConfirmRetry}</span>
										</button>
									</div>
								</div>
							{/if}

							<!-- Question-Scoped Caution Banner -->
							{#if msg.warnings && msg.warnings.length > 0 && !msg.needsConfirmation}
								<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--status-warn-bg)] px-3 py-2.5 space-y-1">
									{#each msg.warnings as warning}
										<div class="flex items-start gap-2 text-[13px] text-[var(--status-warn-text)] leading-snug">
											<Icon name="alert-triangle" size={14} class="shrink-0 mt-0.5" />
											<span>{warning}</span>
										</div>
									{/each}
								</div>
							{/if}

							<!-- Embedded Signature MoistureRangeBar + Primary CTAs for Matched Field (Mockup 07) -->
							{#if msg.fields && msg.fields.length > 0}
								{@const primaryField = msg.fields[0]}
								<div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-3.5 space-y-3">
									<div class="flex items-center justify-between gap-2 text-[13.5px]">
										<span class="font-semibold text-[var(--text-primary)] truncate">
											{primaryField.field_name} · {primaryField.crop_type}
										</span>
									</div>

									<MoistureRangeBar
										compact={true}
										currentMoisture={primaryField.current_moisture}
										predicted24h={primaryField.predicted_moisture_24h}
										modelOutOfDistribution={primaryField.model_out_of_distribution}
										thresholdLow={primaryField.threshold_low}
										thresholdHigh={primaryField.threshold_high}
										thresholdCropBand={primaryField.threshold_crop_band}
										thresholdSoilAdjusted={primaryField.threshold_soil_adjusted}
										cropType={primaryField.crop_type}
										soilType={primaryField.soil_type}
										growthStage={primaryField.growth_stage}
										reliable={primaryField.reliable_for_decision !== false}
										readingAgeHours={primaryField.reading_age_hours}
										lastReadingAt={primaryField.last_reading_at}
										readingSource={primaryField.reading_source}
										dataFreshness={primaryField.data_freshness}
									/>

									<div class="grid grid-cols-2 gap-2 pt-0.5">
										<a
											href={`/guidance?field=${primaryField.field_id}`}
											onclick={() => onClose?.()}
											class="v-btn-primary v-press min-h-[44px] min-w-0 px-3 text-[13.5px] justify-center"
										>
											<span class="truncate">
												{$currentLanguage === 'hi' ? 'सिंचाई योजना' : $currentLanguage === 'kn' ? 'ನೀರಾವರಿ ಯೋಜನೆ' : 'Plan watering'}
											</span>
										</a>
										<a
											href={`/fields/${primaryField.field_id}`}
											onclick={() => onClose?.()}
											class="v-btn-secondary v-press min-h-[44px] min-w-0 px-3 text-[13.5px] justify-center"
										>
											<span class="truncate">{primaryField.field_name}</span>
										</a>
									</div>

									{#if msg.fields.length > 1}
										<div class="pt-2 border-t border-[var(--border-hairline)] space-y-1.5">
											{#each msg.fields.slice(1, 4) as field}
												{@const prov = resolveMoistureProvenance(field, $currentLanguage)}
												<a
													href={`/fields/${field.field_id}`}
													onclick={() => onClose?.()}
													class="flex items-center justify-between gap-2 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] px-3 py-2.5 hover:border-[var(--accent)] transition-colors"
												>
													<div class="min-w-0">
														<p class="text-[13.5px] font-medium text-[var(--text-primary)] truncate">
															{field.field_name} · <span class="font-normal text-[var(--text-secondary)]">{field.crop_type}</span>
														</p>
														<p class="text-[12px] truncate {prov.toneClass}">{prov.badgeLabel}</p>
													</div>
													<div class="flex items-center gap-1.5 shrink-0">
														<span class="font-mono tabular-nums text-[14px] font-semibold {prov.toneClass}">{prov.displayValue}</span>
														<Icon name="arrow-right" size={14} class="text-[var(--text-muted)]" />
													</div>
												</a>
											{/each}
										</div>
									{/if}
								</div>
							{/if}

							<!-- Single Confirmation-Gated Action Card -->
							{#if msg.action}
								<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-3.5 space-y-2.5">
									<div class="flex items-center justify-between gap-2">
										<span class="text-[13.5px] font-semibold text-[var(--text-primary)]">{msg.action.title}</span>
										{#if msg.action.tool_name}
											<span class="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10.5px] text-[var(--accent)]">{msg.action.tool_name}</span>
										{/if}
									</div>
									{#if msg.action.note}
										<p class="text-[13px] text-[var(--text-secondary)]">{msg.action.note}</p>
									{/if}
									{#if msg.actionState === 'done'}
										<p class="text-[13px] font-medium text-[var(--status-ok-text)]">
											{$currentLanguage === 'hi' ? 'सहेजा गया।' : $currentLanguage === 'kn' ? 'ಉಳಿಸಲಾಗಿದೆ.' : 'Confirmed & saved.'}
										</p>
									{:else if msg.actionState === 'cancelled'}
										<p class="text-[13px] text-[var(--text-muted)]">
											{$currentLanguage === 'hi' ? 'रद्द किया गया — कोई बदलाव नहीं किया गया।' : $currentLanguage === 'kn' ? 'ರದ್ದುಗೊಳಿಸಲಾಗಿದೆ — ಯಾವುದೇ ಬದಲಾವಣೆ ಇಲ್ಲ.' : 'Cancelled — no changes were made.'}
										</p>
									{:else if msg.actionState === 'failed'}
										<p class="text-[13px] text-[var(--status-danger-text)]">{msg.actionError}</p>
									{:else}
										<div class="flex flex-wrap items-center gap-2">
											<button
												type="button"
												disabled={msg.actionState === 'running'}
												onclick={() => executeAction(msg.id)}
												class="v-btn-primary v-press min-h-[44px] px-4 text-[13.5px]"
											>
												{msg.actionState === 'running'
													? ($currentLanguage === 'hi' ? 'सहेजा जा रहा है...' : $currentLanguage === 'kn' ? 'ಉಳಿಸಲಾಗುತ್ತಿದೆ...' : 'Saving...')
													: ($currentLanguage === 'hi' ? 'पुष्टि करें' : $currentLanguage === 'kn' ? 'ದೃಢೀಕರಿಸಿ' : 'Confirm & Save')}
											</button>
											{#if msg.action.confirmation_id}
												<button
													type="button"
													disabled={msg.actionState === 'running'}
													onclick={() => rejectAction(msg.id)}
													class="v-btn-secondary min-h-[44px] px-3.5 text-[13px]"
												>
													{$currentLanguage === 'hi' ? 'रद्द करें' : $currentLanguage === 'kn' ? 'ರದ್ದು' : 'Cancel'}
												</button>
											{/if}
										</div>
									{/if}
								</div>
							{/if}

							<!-- Progressive Disclosure Action Row (Listen / Chart / Field Details / Technical) -->
							{#if !msg.needsConfirmation}
								<div class="flex flex-wrap items-center gap-1.5 pt-1 border-t border-[var(--border-hairline)]">
									<button
										type="button"
										onclick={() => speakViaBrowserTTS(msg.content, $currentLanguage)}
										class="v-btn-ghost min-h-[40px] px-2.5 text-[12.5px]"
									>
										<Icon name="volume-2" size={14} />
										<span>{$currentLanguage === 'hi' ? 'सुनें' : $currentLanguage === 'kn' ? 'ಕೇಳಿ' : 'Listen'}</span>
									</button>

									{#if msg.charts && msg.charts.length > 0}
										<button
											type="button"
											onclick={() => toggleMsgDisclosure(msg.id, 'showChart')}
											class="v-btn-ghost min-h-[40px] px-2.5 text-[12.5px] {msg.showChart ? 'text-[var(--accent)]' : ''}"
											aria-expanded={Boolean(msg.showChart)}
										>
											<Icon name="bar-chart" size={14} />
											<span>
												{msg.showChart
													? ($currentLanguage === 'hi' ? 'ग्राफ़ छिपाएं' : $currentLanguage === 'kn' ? 'ಚಾರ್ಟ್ ಮರೆಮಾಡಿ' : 'Hide chart')
													: ($currentLanguage === 'hi' ? 'ग्राफ़ देखें' : $currentLanguage === 'kn' ? 'ಚಾರ್ಟ್ ನೋಡಿ' : 'View chart')}
											</span>
										</button>
									{/if}

									{#if msg.fields && msg.fields.length > 0}
										<button
											type="button"
											onclick={() => toggleMsgDisclosure(msg.id, 'showFieldDetails')}
											class="v-btn-ghost min-h-[40px] px-2.5 text-[12.5px] {msg.showFieldDetails ? 'text-[var(--accent)]' : ''}"
											aria-expanded={Boolean(msg.showFieldDetails)}
										>
											<Icon name="layers" size={14} />
											<span>
												{msg.showFieldDetails
													? ($currentLanguage === 'hi' ? 'कम दिखाएं' : $currentLanguage === 'kn' ? 'ಕಡಿಮೆ ತೋರಿಸಿ' : 'Hide details')
													: ($currentLanguage === 'hi' ? 'खेत विवरण' : $currentLanguage === 'kn' ? 'ಹೊಲದ ವಿವರ' : 'See field details')}
											</span>
										</button>
									{/if}

									{#if msg.technicalNotes && msg.technicalNotes.length > 0}
										<button
											type="button"
											onclick={() => toggleMsgDisclosure(msg.id, 'showTechnical')}
											class="v-btn-ghost min-h-[40px] px-2.5 text-[12.5px] {msg.showTechnical ? 'text-[var(--accent)]' : ''}"
											aria-expanded={Boolean(msg.showTechnical)}
										>
											<Icon name="sliders" size={14} />
											<span>{$currentLanguage === 'hi' ? 'तकनीकी जानकारी' : $currentLanguage === 'kn' ? 'ತಾಂತ್ರಿಕ ವಿವರ' : 'Technical notes'}</span>
										</button>
									{/if}
								</div>
							{/if}

							<!-- Expandable Chart -->
							{#if msg.showChart && msg.charts && msg.charts.length > 0}
								<div class="pt-1">
									<Chart spec={msg.charts[0]} height={205} compact={true} />
								</div>
							{/if}

							<!-- Expandable Detailed Field Cards -->
							{#if msg.showFieldDetails && msg.fields && msg.fields.length > 0}
								<div class="space-y-2 pt-1">
									{#each msg.fields as field}
										{@const meta = getStatusMeta(field, $currentLanguage)}
										<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3 space-y-1.5 text-[13px]">
											<div class="flex flex-wrap items-center justify-between gap-2">
												<span class="font-semibold text-[var(--text-primary)]">{field.field_name} ({field.crop_type}, {field.soil_type})</span>
												<span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full border text-[11.5px] font-medium {meta.badgeBg} {meta.badgeText}">
													<Icon name={meta.icon} size={12} />
													<span>{field.status_label || meta.label}</span>
												</span>
											</div>
											{#if field.plain_summary}
												<p class="text-[var(--text-secondary)] leading-relaxed">{field.plain_summary}</p>
											{/if}
											<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] text-[var(--text-muted)]">
												<span>{copy.goodRange}: {field.threshold_low ?? '—'}% – {field.threshold_high ?? '—'}%</span>
												{#if field.predicted_moisture_24h != null}
													<span>
														{$currentLanguage === 'hi' ? 'कल का अनुमान' : $currentLanguage === 'kn' ? 'ನಾಳಿನ ಅಂದಾಜು' : '24h estimate'}: {field.predicted_moisture_24h.toFixed(1)}%
													</span>
												{/if}
											</div>
											<div class="pt-1">
												<a href={`/fields/${field.field_id}`} onclick={() => onClose?.()} class="text-[13px] font-medium text-[var(--accent)] hover:underline">
													{$currentLanguage === 'hi' ? 'खेत पेज खोलें →' : $currentLanguage === 'kn' ? 'ಹೊಲದ ಪುಟ ತೆರೆಯಿರಿ →' : 'Open field page →'}
												</a>
											</div>
										</div>
									{/each}
								</div>
							{/if}

							<!-- Verified Knowledge Citations -->
							{#if msg.citations && msg.citations.length > 0}
								<div class="flex flex-wrap items-center gap-1.5 pt-1">
									{#each msg.citations.slice(0, 3) as cit}
										<a
											href={cit.url}
											target="_blank"
											rel="noopener noreferrer"
											class="inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--accent)] hover:border-[var(--accent)]"
											title={cit.title}
										>
											<Icon name="check-circle" size={11} />
											<span>{cit.source_org}</span>
										</a>
									{/each}
								</div>
							{/if}

							<!-- Expandable Technical Metadata -->
							{#if msg.showTechnical && msg.technicalNotes && msg.technicalNotes.length > 0}
								<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] px-3 py-2.5 space-y-1 text-[12.5px] text-[var(--text-secondary)]">
									{#each msg.technicalNotes as note}
										<p>• {note}</p>
									{/each}
								</div>
							{/if}
						</div>

						<!-- "Ask next" Stacked Follow-up Suggestions (Mockup 07) -->
						{#if msg.predictedQuestions && msg.predictedQuestions.length > 0}
							<div class="space-y-1.5">
								<span class="text-[12px] font-medium text-[var(--text-muted)] block">
									{$currentLanguage === 'hi' ? 'आगे पूछें' : $currentLanguage === 'kn' ? 'ಮುಂದೆ ಕೇಳಿ' : 'Ask next'}
								</span>
								<div class="space-y-1.5">
									{#each msg.predictedQuestions.slice(0, 3) as followUp}
										<button
											type="button"
											onclick={() => sendMessage(followUp)}
											class="v-press w-full min-h-[44px] px-3.5 py-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[13.5px] text-[var(--text-primary)] hover:border-[var(--accent)] transition-colors cursor-pointer text-left"
										>
											{followUp}
										</button>
									{/each}
								</div>
							</div>
						{/if}
					</div>
				{/if}
			{/each}

			{#if loading}
				<div class="v-card p-4 flex items-center justify-between gap-3">
					<span class="text-[13px] text-[var(--text-secondary)]">
						{$currentLanguage === 'hi' ? 'खेत की जानकारी जाँच रहे हैं...' : $currentLanguage === 'kn' ? 'ಹೊಲದ ಮಾಹಿತಿ ಪರಿಶೀಲಿಸಲಾಗುತ್ತಿದೆ...' : 'Checking your farm information...'}
					</span>
					<button
						type="button"
						onclick={stopGeneration}
						class="inline-flex items-center gap-1.5 min-h-[40px] px-3 rounded-lg border border-[var(--border-hairline)] text-[12.5px] text-[var(--text-primary)] hover:bg-[var(--bg-raised)]"
					>
						<Icon name="square" size={12} />
						<span>{$currentLanguage === 'hi' ? 'रोकें' : $currentLanguage === 'kn' ? 'ನಿಲ್ಲಿಸಿ' : 'Stop'}</span>
					</button>
				</div>
			{/if}
		</div>

		<!-- Thumb-Reach Bottom Voice Strip -->
		{#if voiceActive}
			<div class="px-4 py-2.5 border-t border-[var(--border-hairline)] bg-[var(--bg-raised)] space-y-2">
				<div class="flex flex-wrap items-center justify-between gap-2">
					<div class="flex items-center gap-2 text-[12.5px] min-w-0">
						<span class="h-2 w-2 rounded-full bg-[var(--status-warn-text)] shrink-0"></span>
						<span class="font-medium text-[var(--text-primary)]">{statusLabels[voiceState]}</span>
						{#if liveTranscript}
							<span class="text-[var(--text-secondary)] italic truncate max-w-[180px]">"{liveTranscript}"</span>
						{/if}
					</div>
					<div class="flex items-center gap-2">
						{#if voiceState === 'speaking'}
							<button
								type="button"
								onclick={triggerBargeIn}
								class="min-h-[38px] px-3 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[12.5px] font-medium text-[var(--status-warn-text)]"
							>
								{$currentLanguage === 'hi' ? 'बोलना रोकें' : $currentLanguage === 'kn' ? 'ಮಾತು ನಿಲ್ಲಿಸಿ' : 'Interrupt'}
							</button>
						{/if}
						<button
							type="button"
							onclick={() => {
								voiceMuted = !voiceMuted;
								if (voiceMuted) stopAudioPlayback();
							}}
							class="flex h-[38px] w-[38px] items-center justify-center rounded-md border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[var(--text-secondary)]"
							title={voiceMuted ? 'Unmute voice' : 'Mute voice'}
							aria-label={voiceMuted ? 'Unmute voice' : 'Mute voice'}
						>
							<Icon name={voiceMuted ? 'volume-x' : 'volume-2'} size={15} />
						</button>
						{#if lastSpokenReply}
							<button
								type="button"
								onclick={() => speakResponse(lastSpokenReply, lastSpokenLang)}
								class="min-h-[38px] px-3 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[12.5px] text-[var(--text-secondary)]"
							>
								{$currentLanguage === 'hi' ? 'फिर सुनें' : $currentLanguage === 'kn' ? 'ಮತ್ತೆ ಕೇಳಿ' : 'Repeat'}
							</button>
						{/if}
					</div>
				</div>
				{#if voiceStatusNote}
					<p class="text-[12px] text-[var(--status-warn-text)]">{voiceStatusNote}</p>
				{/if}
			</div>
		{/if}

		<!-- Bottom Input + Thumb-Reach Voice Button Bar -->
		<form
			onsubmit={(e) => {
				e.preventDefault();
				sendMessage();
			}}
			class="p-3 border-t border-[var(--border-hairline)] bg-[var(--bg-card)] flex items-center gap-2"
		>
			<button
				type="button"
				onclick={toggleVoiceSession}
				class="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg border transition-colors cursor-pointer {voiceActive
					? 'border-[var(--status-danger-text)] bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]'
					: 'border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[var(--text-primary)] hover:border-[var(--accent)]'}"
				aria-label={voiceActive ? 'Stop voice listening' : 'Speak a question'}
				title={voiceActive ? 'Stop voice listening' : 'Speak a question'}
			>
				<Icon name={voiceActive ? 'mic-off' : 'mic'} size={18} />
			</button>

			<input
				bind:this={inputEl}
				type="text"
				bind:value={inputText}
				placeholder={$currentLanguage === 'hi' ? 'अपना सवाल यहाँ लिखें...' : $currentLanguage === 'kn' ? 'ನಿಮ್ಮ ಪ್ರಶ್ನೆಯನ್ನು ಇಲ್ಲಿ ಬರೆಯಿರಿ...' : 'Ask about any field or rain...'}
				class="v-input flex-1 min-h-[44px]"
				aria-label={copy.talkToVerdant}
			/>

			<button
				type="submit"
				disabled={loading || !inputText.trim()}
				class="v-btn-primary h-11 min-w-[44px] px-3.5 disabled:opacity-50"
				aria-label="Send message"
			>
				<Icon name="send" size={16} />
			</button>
		</form>
	</div>
{/if}
