<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { page } from '$app/stores';
	import { marked } from 'marked';
	import Icon from '$lib/components/Icon.svelte';
	import Chart from '$lib/components/Chart.svelte';
	import MoistureRangeBar from '$lib/components/MoistureRangeBar.svelte';
	import CropPhotoDiagnosisCard from '$lib/components/CropPhotoDiagnosisCard.svelte';
	import { api, ApiError, getAuthToken } from '$lib/api';
	import { currentLanguage } from '$lib/i18n';
	import { pt } from '$lib/plainLanguage';
	import type {
		ConversationDetail,
		ConversationRecord,
		CopilotActionCard,
		FarmerMemoryFact,
		FarmTask,
		FieldDecision,
		ChartSpec,
		KnowledgeCitation,
		MessageRecord,
		ToolConfirmation
	} from '$lib/types';

	const CONV_STORAGE_KEY = 'verdant_active_conv_id';

	let loadingThreads = $state(true);
	let loadingThread = $state(false);
	let sending = $state(false);
	let streamingText = $state('');
	let error = $state('');

	let threads: ConversationRecord[] = $state([]);
	let activeConvId = $state('');
	let detail: ConversationDetail | null = $state(null);
	let searchQuery = $state('');
	let showArchived = $state(false);

	let mobileThreadsOpen = $state(false);
	let memoryOpen = $state(false);
	let photoCheckOpen = $state(false);
	let rightTab = $state<'memory' | 'tasks'>('memory');
	let memoryFacts: FarmerMemoryFact[] = $state([]);
	let farmTasks: FarmTask[] = $state([]);
	let confirmationsById = $state<Record<string, ToolConfirmation>>({});
	let confirmBusyId = $state('');
	let confirmErrors = $state<Record<string, string>>({});
	let newFactKey = $state('water_source');
	let newFactLabel = $state('Primary Water Source');
	let newFactValue = $state('');
	let editingFactId = $state('');
	let editingFactVal = $state('');

	let renamingId = $state('');
	let renameText = $state('');
	let inputText = $state('');
	let streamAbort: AbortController | null = null;
	let scrollEl: HTMLDivElement | null = $state(null);

	let copy = $derived(pt($currentLanguage));

	function renderMarkdown(raw: string): string {
		const safe = (raw || '')
			.replace(/https?:\/\/(?:localhost|127\.0\.0\.1)(?::\d+)?(\/[^\s)\]]*)/gi, '$1')
			.replace(/</g, '&lt;')
			.replace(/>/g, '&gt;');
		return marked.parse(safe, { async: false }) as string;
	}

	async function scrollBottom() {
		await tick();
		if (scrollEl) scrollEl.scrollTop = scrollEl.scrollHeight;
	}

	async function loadThreads(selectIfEmpty = true) {
		loadingThreads = true;
		try {
			const qs = new URLSearchParams();
			if (searchQuery.trim()) qs.set('q', searchQuery.trim());
			if (showArchived) qs.set('archived', '1');
			const res = await api.get<{ conversations: ConversationRecord[] }>(
				`/api/v1/conversations?${qs.toString()}`
			);
			threads = res?.conversations || [];

			if (selectIfEmpty && !activeConvId) {
				const urlCid = $page.url.searchParams.get('c') || '';
				let storedCid = '';
				try {
					storedCid = localStorage.getItem(CONV_STORAGE_KEY) || '';
				} catch {}
				const target =
					threads.find((t) => t.id === urlCid)?.id ||
					threads.find((t) => t.id === storedCid)?.id ||
					threads[0]?.id ||
					'';
				if (target) {
					await openThread(target);
				}
			}
		} catch (e: any) {
			error = e instanceof ApiError ? e.message : copy.errorNetworkRetry;
		} finally {
			loadingThreads = false;
		}
	}

	async function openThread(id: string) {
		if (!id) return;
		activeConvId = id;
		mobileThreadsOpen = false;
		loadingThread = true;
		error = '';
		try {
			localStorage.setItem(CONV_STORAGE_KEY, id);
		} catch {}
		try {
			detail = await api.get<ConversationDetail>(`/api/v1/conversations/${id}`);
			await scrollBottom();
		} catch (e: any) {
			error = e instanceof ApiError ? e.message : 'Unable to load conversation.';
		} finally {
			loadingThread = false;
		}
	}

	async function createNewThread() {
		error = '';
		try {
			const created = await api.post<ConversationRecord>('/api/v1/conversations', {
				title: 'Farm conversation',
				language: $currentLanguage
			});
			threads = [created, ...threads];
			await openThread(created.id);
		} catch (e: any) {
			error = e instanceof ApiError ? e.message : 'Could not create conversation.';
		}
	}

	async function saveRename(conv: ConversationRecord) {
		const t = renameText.trim();
		renamingId = '';
		if (!t || t === conv.title) return;
		try {
			const updated = await api.patch<ConversationRecord>(`/api/v1/conversations/${conv.id}`, { title: t });
			threads = threads.map((x) => (x.id === conv.id ? { ...x, title: updated.title } : x));
			if (detail?.conversation.id === conv.id) {
				detail = { ...detail, conversation: { ...detail.conversation, title: updated.title } };
			}
		} catch {}
	}

	async function togglePin(conv: ConversationRecord) {
		try {
			const updated = await api.patch<ConversationRecord>(`/api/v1/conversations/${conv.id}`, {
				pinned: !conv.pinned
			});
			threads = threads.map((x) => (x.id === conv.id ? { ...x, pinned: updated.pinned } : x));
		} catch {}
	}

	async function toggleArchive(conv: ConversationRecord) {
		try {
			await api.patch(`/api/v1/conversations/${conv.id}`, { archived: !conv.archived });
			if (activeConvId === conv.id) {
				activeConvId = '';
				detail = null;
			}
			await loadThreads(true);
		} catch {}
	}

	async function removeThread(conv: ConversationRecord) {
		try {
			await api.del(`/api/v1/conversations/${conv.id}`);
			if (activeConvId === conv.id) {
				activeConvId = '';
				detail = null;
				try {
					localStorage.removeItem(CONV_STORAGE_KEY);
				} catch {}
			}
			await loadThreads(true);
		} catch {}
	}

	async function exportActive(format: 'md' | 'json') {
		if (!activeConvId) return;
		const token = getAuthToken();
		const res = await fetch(`/api/v1/conversations/${activeConvId}/export?format=${format}`, {
			headers: token ? { Authorization: `Bearer ${token}` } : {}
		});
		if (!res.ok) return;
		const blob = await res.blob();
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = `verdant-chat-${activeConvId.slice(0, 8)}.${format}`;
		a.click();
		URL.revokeObjectURL(url);
	}

	async function sendPrompt(promptOverride?: string) {
		const msg = (promptOverride ?? inputText).trim();
		if (!msg || sending) return;
		if (!promptOverride) inputText = '';
		error = '';
		sending = true;
		streamingText = '';

		let cid = activeConvId;
		if (!cid) {
			try {
				const created = await api.post<ConversationRecord>('/api/v1/conversations', {
					title: msg.slice(0, 72),
					language: $currentLanguage
				});
				cid = created.id;
				activeConvId = cid;
				threads = [created, ...threads];
				localStorage.setItem(CONV_STORAGE_KEY, cid);
			} catch (e: any) {
				error = e?.message || 'Failed to start conversation.';
				sending = false;
				return;
			}
		}

		// Optimistic user turn render
		const tempUser: MessageRecord = {
			id: `tmp-u-${Date.now()}`,
			conversation_id: cid,
			user_id: '',
			role: 'user',
			content: msg,
			is_regenerated: false,
			active: true,
			created_at: new Date().toISOString()
		};
		if (detail) {
			detail = { ...detail, messages: [...detail.messages, tempUser] };
		} else {
			detail = {
				conversation: threads.find((t) => t.id === cid) || {
					id: cid,
					user_id: '',
					title: msg.slice(0, 60),
					language: $currentLanguage,
					pinned: false,
					archived: false,
					message_count: 1,
					last_message_at: new Date().toISOString(),
					created_at: new Date().toISOString(),
					updated_at: new Date().toISOString()
				},
				messages: [tempUser],
				total_messages: 1
			};
		}
		await scrollBottom();

		streamAbort = new AbortController();
		const idempKey = crypto.randomUUID();
		const token = getAuthToken();

		try {
			const res = await fetch(`/api/v1/conversations/${cid}/stream`, {
				method: 'POST',
				headers: {
					'Content-Type': 'application/json',
					...(token ? { Authorization: `Bearer ${token}` } : {})
				},
				body: JSON.stringify({
					message: msg,
					language: $currentLanguage,
					client_idempotency_key: idempKey
				}),
				signal: streamAbort.signal
			});

			if (!res.ok || !res.body) {
				throw new Error(`HTTP ${res.status}`);
			}

			const reader = res.body.getReader();
			const decoder = new TextDecoder();
			let buf = '';
			while (true) {
				const { done, value } = await reader.read();
				if (done) break;
				buf += decoder.decode(value, { stream: true });
				const parts = buf.split('\n\n');
				buf = parts.pop() || '';
				for (const block of parts) {
					const lines = block.split('\n');
					let evt = 'message';
					let dataStr = '';
					for (const l of lines) {
						if (l.startsWith('event: ')) evt = l.slice(7).trim();
						if (l.startsWith('data: ')) dataStr += l.slice(6);
					}
					if (!dataStr) continue;
					try {
						const parsed = JSON.parse(dataStr);
						if (evt === 'chunk' && parsed.delta) {
							streamingText += parsed.delta;
							await scrollBottom();
						}
					} catch {}
				}
			}

			await Promise.all([openThread(cid), loadThreads(false), loadConfirmations()]);
		} catch (e: any) {
			if (e?.name !== 'AbortError') {
				error = copy.errorNetworkRetry;
			}
		} finally {
			sending = false;
			streamingText = '';
			streamAbort = null;
			await scrollBottom();
		}
	}

	async function regenerateMessage(assistantMessageId: string) {
		if (!activeConvId || sending) return;
		sending = true;
		error = '';
		try {
			await api.post(`/api/v1/conversations/${activeConvId}/regenerate`, {
				assistant_message_id: assistantMessageId,
				language: $currentLanguage
			});
			await openThread(activeConvId);
		} catch (e: any) {
			error = e instanceof ApiError ? e.message : 'Regeneration failed.';
		} finally {
			sending = false;
		}
	}

	async function loadMemory() {
		try {
			const res = await api.get<{ facts: FarmerMemoryFact[] }>('/api/v1/memory');
			memoryFacts = res?.facts || [];
		} catch {}
	}

	async function addMemoryFact(e: Event) {
		e.preventDefault();
		const val = newFactValue.trim();
		if (!val) return;
		try {
			await api.post('/api/v1/memory', {
				fact_key: newFactKey.trim() || 'farm_note',
				fact_label: newFactLabel.trim() || newFactKey.trim(),
				fact_value: val,
				provenance: 'user_entered'
			});
			newFactValue = '';
			await loadMemory();
		} catch {}
	}

	async function saveFactCorrection(factId: string) {
		const val = editingFactVal.trim();
		editingFactId = '';
		if (!val) return;
		try {
			await api.patch(`/api/v1/memory/${factId}`, { fact_value: val });
			await loadMemory();
		} catch {}
	}

	async function deleteMemoryFact(factId: string) {
		try {
			await api.del(`/api/v1/memory/${factId}`);
			await loadMemory();
		} catch {}
	}

	async function loadConfirmations() {
		try {
			const res = await api.get<{ confirmations: ToolConfirmation[] }>('/api/v1/agent/confirmations?limit=30');
			const nextMap: Record<string, ToolConfirmation> = {};
			for (const c of res?.confirmations || []) {
				nextMap[c.id] = c;
			}
			confirmationsById = nextMap;
		} catch {}
	}

	async function loadTasks() {
		try {
			const res = await api.get<{ tasks: FarmTask[] }>('/api/v1/tasks');
			farmTasks = res?.tasks || [];
		} catch {}
	}

	async function confirmProposal(confId: string) {
		if (!confId || confirmBusyId) return;
		confirmBusyId = confId;
		confirmErrors = { ...confirmErrors, [confId]: '' };
		try {
			const res = await api.post<{ confirmation: ToolConfirmation }>('/api/v1/agent/confirm', {
				confirmation_id: confId
			});
			if (res?.confirmation) {
				confirmationsById = { ...confirmationsById, [confId]: res.confirmation };
			}
			await loadTasks();
		} catch (e: any) {
			confirmErrors = { ...confirmErrors, [confId]: e instanceof ApiError ? e.message : 'Confirmation failed.' };
		} finally {
			confirmBusyId = '';
		}
	}

	async function rejectProposal(confId: string) {
		if (!confId || confirmBusyId) return;
		confirmBusyId = confId;
		confirmErrors = { ...confirmErrors, [confId]: '' };
		try {
			const res = await api.post<{ confirmation: ToolConfirmation }>('/api/v1/agent/reject', {
				confirmation_id: confId,
				reason: 'Farmer cancelled from chat'
			});
			if (res?.confirmation) {
				confirmationsById = { ...confirmationsById, [confId]: res.confirmation };
			}
		} catch (e: any) {
			confirmErrors = { ...confirmErrors, [confId]: e instanceof ApiError ? e.message : 'Cancel failed.' };
		} finally {
			confirmBusyId = '';
		}
	}

	async function toggleTaskComplete(task: FarmTask) {
		const nextStatus = task.status === 'completed' ? 'pending' : 'completed';
		try {
			await api.patch(`/api/v1/tasks/${task.id}`, { status: nextStatus });
			await loadTasks();
		} catch {}
	}

	onMount(async () => {
		await Promise.all([loadThreads(true), loadMemory(), loadConfirmations(), loadTasks()]);
	});
</script>

<svelte:head>
	<title>Chat & Memory - Verdant</title>
</svelte:head>

<div class="flex flex-col lg:flex-row gap-4 min-h-[calc(100dvh-140px)] min-w-0 max-w-full v-settle">
	<!-- Mobile Thread Toggle Bar (single aligned 3-button row) -->
	<div class="grid grid-cols-3 gap-1.5 lg:hidden min-w-0">
		<button
			type="button"
			onclick={() => (mobileThreadsOpen = !mobileThreadsOpen)}
			class="v-btn-secondary min-h-[42px] px-2 text-[12.5px] justify-center whitespace-nowrap {mobileThreadsOpen ? 'border-[var(--accent)] text-[var(--accent)]' : ''}"
		>
			<Icon name="message-square" size={14} />
			<span>Threads ({threads.length})</span>
		</button>
		<button
			type="button"
			onclick={() => (memoryOpen = !memoryOpen)}
			class="v-btn-secondary min-h-[42px] px-2 text-[12.5px] justify-center whitespace-nowrap {memoryOpen ? 'border-[var(--accent)] text-[var(--accent)]' : ''}"
		>
			<Icon name="layers" size={14} />
			<span>Memory ({memoryFacts.length})</span>
		</button>
		<button type="button" onclick={createNewThread} class="v-btn-primary min-h-[42px] px-2 text-[12.5px] justify-center whitespace-nowrap">
			<Icon name="plus" size={14} />
			<span>New</span>
		</button>
	</div>

	<!-- Left Sidebar: Persistent Conversation Threads -->
	<aside
		class="v-card p-3 flex-col gap-3 lg:w-[290px] shrink-0 {mobileThreadsOpen ? 'flex' : 'hidden lg:flex'} max-h-[75dvh] lg:max-h-[calc(100dvh-130px)]"
	>
		<div class="flex items-center justify-between gap-2">
			<h2 class="text-[15px] font-semibold text-[var(--text-primary)]">Conversations</h2>
			<button type="button" onclick={createNewThread} class="hidden lg:inline-flex v-btn-primary min-h-[38px] px-3 text-[13px]">
				<Icon name="plus" size={14} />
				<span>New</span>
			</button>
		</div>

		<div class="flex items-center gap-1.5">
			<input
				type="search"
				bind:value={searchQuery}
				oninput={() => loadThreads(false)}
				placeholder="Search chats..."
				class="v-input min-h-[40px] text-[13.5px]"
			/>
			<button
				type="button"
				onclick={() => {
					showArchived = !showArchived;
					loadThreads(false);
				}}
				class="v-btn-ghost min-h-[40px] px-2.5 text-[12px] {showArchived ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : ''}"
				title="Toggle archived chats"
			>
				Archive
			</button>
		</div>

		<div class="flex-1 overflow-y-auto space-y-1.5 pr-0.5">
			{#if loadingThreads}
				<div class="h-16 rounded-lg bg-[var(--bg-raised)]"></div>
			{:else if threads.length === 0}
				<p class="text-[13px] text-[var(--text-muted)] p-3 text-center">No saved conversations yet.</p>
			{:else}
				{#each threads as conv (conv.id)}
					<div
						class="group rounded-xl border p-2.5 transition-colors {activeConvId === conv.id
							? 'border-[var(--accent)] bg-[var(--accent-soft)]/55'
							: 'border-[var(--border-hairline)] bg-[var(--bg-page)]/50 hover:bg-[var(--bg-raised)]'}"
					>
						{#if renamingId === conv.id}
							<form onsubmit={(e) => { e.preventDefault(); saveRename(conv); }} class="flex gap-1.5">
								<input type="text" bind:value={renameText} class="v-input min-h-[36px] text-[13px]" />
								<button type="submit" class="v-btn-primary px-2.5 text-[12px]">Save</button>
							</form>
						{:else}
							<button
								type="button"
								onclick={() => openThread(conv.id)}
								class="w-full text-left cursor-pointer min-w-0"
							>
								<div class="flex items-center justify-between gap-1.5">
									<span class="text-[13.5px] font-semibold text-[var(--text-primary)] truncate">
										{conv.pinned ? '📌 ' : ''}{conv.title}
									</span>
								</div>
								{#if conv.last_preview}
									<p class="text-[12px] text-[var(--text-secondary)] truncate mt-0.5">{conv.last_preview}</p>
								{/if}
							</button>
							<div class="flex items-center gap-1 pt-1.5 text-[11px]">
								<button type="button" onclick={() => { renamingId = conv.id; renameText = conv.title; }} class="v-btn-ghost px-1.5 py-0.5 text-[11px]">Rename</button>
								<button type="button" onclick={() => togglePin(conv)} class="v-btn-ghost px-1.5 py-0.5 text-[11px]">{conv.pinned ? 'Unpin' : 'Pin'}</button>
								<button type="button" onclick={() => toggleArchive(conv)} class="v-btn-ghost px-1.5 py-0.5 text-[11px]">{conv.archived ? 'Restore' : 'Archive'}</button>
								<button type="button" onclick={() => removeThread(conv)} class="v-btn-ghost px-1.5 py-0.5 text-[11px] text-[var(--status-danger-text)]">Delete</button>
							</div>
						{/if}
					</div>
				{/each}
			{/if}
		</div>
	</aside>

	<!-- Center: Active Persistent Conversation Stream -->
	<section class="v-card flex-1 flex flex-col min-w-0 max-h-[82dvh] lg:max-h-[calc(100dvh-130px)] overflow-hidden">
		<header class="px-4 py-3 border-b border-[var(--border-hairline)] flex flex-wrap items-center justify-between gap-2 bg-[var(--bg-card)] shrink-0">
			<div class="min-w-0">
				<h1 class="font-editorial text-[20px] font-medium text-[var(--text-primary)] truncate">
					{detail?.conversation.title || 'Verdant Agricultural Workspace'}
				</h1>
				<p class="text-[12px] text-[var(--text-secondary)]">
					Persistent across devices · Grounded in farm telemetry & verified Indian agronomy
				</p>
			</div>

			<div class="flex items-center gap-1.5 shrink-0">
				{#if activeConvId}
					<button type="button" onclick={() => exportActive('md')} class="v-btn-secondary min-h-[38px] px-2.5 text-[12px]">Export .md</button>
					<button type="button" onclick={() => exportActive('json')} class="v-btn-secondary min-h-[38px] px-2.5 text-[12px]">JSON</button>
				{/if}
				<button
					type="button"
					onclick={() => (memoryOpen = !memoryOpen)}
					class="hidden lg:inline-flex v-btn-secondary min-h-[38px] px-3 text-[12.5px] {memoryOpen ? 'border-[var(--accent)] text-[var(--accent)]' : ''}"
				>
					<Icon name="layers" size={14} />
					<span>Farm Memory ({memoryFacts.length})</span>
				</button>
			</div>
		</header>

		{#if error}
			<div role="alert" class="mx-4 mt-3 rounded-lg bg-[var(--status-danger-bg)] px-3.5 py-2.5 text-[13px] text-[var(--status-danger-text)] flex items-center justify-between gap-2">
				<span>{error}</span>
				<button type="button" onclick={() => activeConvId && openThread(activeConvId)} class="underline text-[12.5px]">Retry</button>
			</div>
		{/if}

		<div bind:this={scrollEl} class="flex-1 overflow-y-auto px-4 py-4 space-y-5 bg-[var(--bg-page)]/50">
			{#if detail?.summary}
				<details class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-3.5 py-2.5 text-[12.5px]">
					<summary class="cursor-pointer font-semibold text-[var(--accent)]">Earlier conversation context summary ({detail.summary.message_count} turns)</summary>
					<pre class="whitespace-pre-wrap font-sans text-[var(--text-secondary)] mt-2 leading-relaxed">{detail.summary.summary_text}</pre>
				</details>
			{/if}

			{#if loadingThread}
				<div class="h-32 rounded-xl bg-[var(--bg-raised)]"></div>
			{:else if !detail || detail.messages.length === 0}
				<div class="v-card p-5 space-y-3 max-w-xl mx-auto mt-4">
					<h2 class="font-editorial text-[22px] text-[var(--text-primary)]">Ask anything across your farm</h2>
					<p class="text-[13.5px] text-[var(--text-secondary)]">
						Your conversations, crop advice, fertilizer ratios, and verified farm facts are saved persistently so you can pick up weeks later.
					</p>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-2 pt-1">
						{#each [
							'Should I water North east field today?',
							'How do I convert urea and DAP doses for nitrogen and phosphorus?',
							'Which crop should I plant after rice harvest in Tamil Nadu?',
							'Is rain expected over the next 7 days?'
						] as q}
							<button
								type="button"
								onclick={() => sendPrompt(q)}
								class="text-left p-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[13px] font-medium hover:border-[var(--accent)] cursor-pointer"
							>
								{q}
							</button>
						{/each}
					</div>
				</div>
			{:else}
				{#each detail.messages as msg (msg.id)}
					{#if msg.role === 'user'}
						<div class="space-y-1">
							<span class="font-mono text-[10.5px] text-[var(--text-muted)] uppercase">You</span>
							<p class="font-editorial text-[19px] text-[var(--text-primary)] leading-snug">{msg.content}</p>
						</div>
					{:else if msg.role === 'assistant'}
						{@const payload = msg.structured_payload || {}}
						{@const fields = (payload.fields as FieldDecision[]) || []}
						{@const charts = (payload.charts as ChartSpec[]) || []}
						{@const action = (payload.action as CopilotActionCard | null) || null}
						{@const liveConf = action?.confirmation_id ? confirmationsById[action.confirmation_id] : null}
						{@const confStatus = liveConf?.status || action?.status || 'pending'}
						{@const cits = (msg.citations as KnowledgeCitation[]) || []}
						<div class="v-card p-4 space-y-3">
							<div class="flex items-center justify-between gap-2 text-[11px] font-mono text-[var(--text-muted)]">
								<span class="text-[var(--accent)] font-semibold">VERDANT GUIDANCE {msg.is_regenerated ? '· REGENERATED' : ''}</span>
								<button
									type="button"
									onclick={() => regenerateMessage(msg.id)}
									disabled={sending}
									class="inline-flex items-center gap-1 text-[var(--text-secondary)] hover:text-[var(--accent)] cursor-pointer"
								>
									<Icon name="refresh-cw" size={12} />
									<span>Regenerate</span>
								</button>
							</div>

							<div class="assistant-markdown text-[14.5px] leading-relaxed">
								{@html renderMarkdown(msg.content)}
							</div>

							{#if fields.length > 0}
								<div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-3 space-y-2">
									<p class="text-[13px] font-semibold text-[var(--text-primary)]">{fields[0].field_name} · {fields[0].crop_type}</p>
									<MoistureRangeBar
										currentMoisture={fields[0].current_moisture}
										thresholdLow={fields[0].threshold_low}
										thresholdHigh={fields[0].threshold_high}
										cropType={fields[0].crop_type}
										reliable={fields[0].reliable_for_decision !== false}
										readingAgeHours={fields[0].reading_age_hours}
										dataFreshness={fields[0].data_freshness}
										compact={true}
									/>
								</div>
							{/if}

							{#if charts.length > 0}
								<Chart spec={charts[0]} height={200} compact={true} />
							{/if}

							{#if action}
								<div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-3.5 space-y-2.5">
									<div class="flex flex-wrap items-center justify-between gap-2">
										<span class="text-[13.5px] font-semibold text-[var(--text-primary)]">{action.title}</span>
										{#if action.tool_name}
											<span class="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10.5px] text-[var(--accent)]">{action.tool_name}</span>
										{/if}
									</div>
									{#if action.note}
										<p class="text-[13px] text-[var(--text-secondary)]">{action.note}</p>
									{/if}
									{#if confStatus === 'confirmed'}
										<div class="flex items-center gap-1.5 text-[13px] font-medium text-[var(--status-ok-text)]">
											<Icon name="check-circle" size={15} />
											<span>Confirmed & saved</span>
										</div>
									{:else if confStatus === 'rejected'}
										<p class="text-[12.5px] text-[var(--text-muted)]">Cancelled — no changes were made.</p>
									{:else if confStatus === 'expired' || confStatus === 'failed'}
										<p class="text-[12.5px] text-[var(--status-danger-text)]">{liveConf?.error_message || `Action ${confStatus}. Ask Verdant again for a fresh preview.`}</p>
									{:else if action.confirmation_id}
										{#if confirmErrors[action.confirmation_id]}
											<p class="text-[12.5px] text-[var(--status-danger-text)]">{confirmErrors[action.confirmation_id]}</p>
										{/if}
										<div class="flex flex-wrap items-center gap-2 pt-0.5">
											<button
												type="button"
												disabled={confirmBusyId === action.confirmation_id}
												onclick={() => action.confirmation_id && confirmProposal(action.confirmation_id)}
												class="v-btn-primary v-press min-h-[42px] px-4 text-[13px]"
											>
												{confirmBusyId === action.confirmation_id ? 'Saving...' : 'Confirm & Save'}
											</button>
											<button
												type="button"
												disabled={confirmBusyId === action.confirmation_id}
												onclick={() => action.confirmation_id && rejectProposal(action.confirmation_id)}
												class="v-btn-secondary min-h-[42px] px-3.5 text-[13px]"
											>
												Cancel
											</button>
										</div>
									{/if}
								</div>
							{/if}

							{#if cits.length > 0}
								<div class="flex flex-wrap gap-1.5 pt-1">
									{#each cits as cit}
										<a
											href={cit.url}
											target="_blank"
											rel="noopener noreferrer"
											class="inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--accent)] hover:border-[var(--accent)]"
										>
											<Icon name="check-circle" size={11} />
											<span>{cit.source_org}</span>
										</a>
									{/each}
								</div>
							{/if}
						</div>
					{/if}
				{/each}
			{/if}

			{#if sending}
				<div class="v-card p-4 space-y-2">
					<div class="flex items-center justify-between text-[12px] text-[var(--accent)] font-mono">
						<span>STREAMING RESPONSE...</span>
						<button type="button" onclick={() => streamAbort?.abort()} class="underline">Stop</button>
					</div>
					{#if streamingText}
						<div class="assistant-markdown text-[14.5px]">{@html renderMarkdown(streamingText)}</div>
					{/if}
				</div>
			{/if}
		</div>

		{#if photoCheckOpen}
			<div class="p-3.5 border-t border-[var(--border-hairline)] bg-[var(--bg-raised)]">
				<div class="flex justify-end mb-1">
					<button type="button" onclick={() => (photoCheckOpen = false)} class="v-btn-ghost p-1 text-[12px]" aria-label="Close photo check">
						<Icon name="x" size={14} />
					</button>
				</div>
				<CropPhotoDiagnosisCard
					compact={true}
					onDiagnosed={(diag) => {
						if (diag && !diag.insufficient_evidence && !inputText.trim()) {
							inputText = `My leaf photo showed "${diag.primary_issue}" (${Math.round((diag.confidence || 0) * 100)}%). What should I check in my fields?`;
						}
					}}
				/>
			</div>
		{/if}

		<form
			onsubmit={(e) => { e.preventDefault(); sendPrompt(); }}
			class="p-3 border-t border-[var(--border-hairline)] bg-[var(--bg-card)] flex items-center gap-2 shrink-0"
		>
			<button
				type="button"
				onclick={() => (photoCheckOpen = !photoCheckOpen)}
				class="flex h-[46px] w-[46px] shrink-0 items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-page)] text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)] cursor-pointer"
				aria-label="Crop photo check"
				title="Check leaf photo"
			>
				<Icon name="camera" size={18} />
			</button>
			<input
				type="text"
				bind:value={inputText}
				placeholder="Ask about irrigation, crops, fertilizers, weather, or farm history..."
				class="v-input flex-1 min-w-0 min-h-[46px]"
				disabled={sending}
			/>
			<button type="submit" disabled={sending || !inputText.trim()} class="v-btn-primary min-h-[46px] px-4 shrink-0">
				<Icon name="send" size={16} />
				<span class="hidden sm:inline">Send</span>
			</button>
		</form>
	</section>

	<!-- Right Panel: Persistent Verified Farmer Memory & Farm Tasks -->
	{#if memoryOpen}
		<aside class="v-card p-4 flex flex-col gap-3 lg:w-[310px] shrink-0 max-h-[75dvh] lg:max-h-[calc(100dvh-130px)] overflow-y-auto">
			<div class="flex items-center justify-between gap-2">
				<div class="inline-flex rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-0.5 text-[12.5px]">
					<button
						type="button"
						onclick={() => (rightTab = 'memory')}
						class="rounded-md px-2.5 py-1.5 font-medium cursor-pointer {rightTab === 'memory' ? 'bg-[var(--bg-card)] text-[var(--text-primary)] shadow-sm' : 'text-[var(--text-secondary)]'}"
					>
						Memory ({memoryFacts.length})
					</button>
					<button
						type="button"
						onclick={() => (rightTab = 'tasks')}
						class="rounded-md px-2.5 py-1.5 font-medium cursor-pointer {rightTab === 'tasks' ? 'bg-[var(--bg-card)] text-[var(--text-primary)] shadow-sm' : 'text-[var(--text-secondary)]'}"
					>
						Tasks ({farmTasks.filter((t) => t.status === 'pending').length})
					</button>
				</div>
				<button type="button" onclick={() => (memoryOpen = false)} class="v-btn-ghost p-2" aria-label="Close panel">
					<Icon name="x" size={16} />
				</button>
			</div>

			{#if rightTab === 'tasks'}
				<div class="space-y-2">
					<p class="text-[12px] text-[var(--text-secondary)]">Tasks & reminders confirmed from Verdant.</p>
					{#if farmTasks.length === 0}
						<p class="text-[12.5px] text-[var(--text-muted)] text-center py-4">No farm tasks yet. Ask Verdant to create a task or reminder.</p>
					{:else}
						{#each farmTasks as t (t.id)}
							<div class="rounded-xl border border-[var(--border-hairline)] p-3 space-y-1.5 text-[13px] {t.status === 'completed' ? 'opacity-65' : ''}">
								<div class="flex items-start justify-between gap-2">
									<button
										type="button"
										onclick={() => toggleTaskComplete(t)}
										class="text-left font-medium text-[var(--text-primary)] hover:text-[var(--accent)] cursor-pointer {t.status === 'completed' ? 'line-through' : ''}"
									>
										{t.title}
									</button>
									<span class="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10.5px] font-medium text-[var(--accent)] shrink-0">
										{t.task_type}
									</span>
								</div>
								<div class="flex items-center justify-between text-[11.5px] text-[var(--text-muted)]">
									<span>{t.field_name || 'Whole farm'}</span>
									<span>{t.status}</span>
								</div>
							</div>
						{/each}
					{/if}
				</div>
			{:else}
				<div>
					<h2 class="text-[15px] font-semibold text-[var(--text-primary)]">Verified Farm Memory</h2>
					<p class="text-[12px] text-[var(--text-secondary)]">Only farmer-confirmed facts enter memory.</p>
				</div>

			<form onsubmit={addMemoryFact} class="space-y-2 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-3">
				<select bind:value={newFactKey} class="v-input min-h-[40px] text-[13px]" onchange={() => {
					const map: Record<string, string> = {
						water_source: 'Primary Water Source',
						irrigation_method: 'Irrigation Method',
						soil_observation: 'Observed Soil Note',
						farming_practice: 'Farming Practice',
						daily_water_budget: 'Daily Water Limit'
					};
					newFactLabel = map[newFactKey] || newFactKey;
				}}>
					<option value="water_source">Water source</option>
					<option value="irrigation_method">Irrigation method</option>
					<option value="soil_observation">Soil observation</option>
					<option value="farming_practice">Farming practice</option>
					<option value="daily_water_budget">Daily water budget</option>
				</select>
				<input type="text" bind:value={newFactValue} placeholder="e.g. Borewell + drip 4 L/hr" class="v-input min-h-[40px] text-[13px]" />
				<button type="submit" class="v-btn-primary w-full justify-center min-h-[40px] text-[13px]">Save verified fact</button>
			</form>

			<div class="space-y-2">
				{#if memoryFacts.length === 0}
					<p class="text-[12.5px] text-[var(--text-muted)] text-center py-3">No saved farm memory facts yet.</p>
				{:else}
					{#each memoryFacts as fact (fact.id)}
						<div class="rounded-xl border border-[var(--border-hairline)] p-3 space-y-1.5 text-[13px]">
							<div class="flex items-center justify-between gap-2">
								<span class="font-semibold text-[var(--text-primary)]">{fact.fact_label || fact.fact_key}</span>
								<span class="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10.5px] font-medium text-[var(--accent)]">
									{fact.provenance}
								</span>
							</div>
							{#if editingFactId === fact.id}
								<form onsubmit={(e) => { e.preventDefault(); saveFactCorrection(fact.id); }} class="flex gap-1.5 pt-1">
									<input type="text" bind:value={editingFactVal} class="v-input min-h-[36px] text-[12.5px]" />
									<button type="submit" class="v-btn-primary px-2.5 text-[12px]">Save</button>
								</form>
							{:else}
								<p class="text-[var(--text-secondary)] break-words">
									{typeof fact.fact_value === 'string' ? fact.fact_value : JSON.stringify(fact.fact_value)}
								</p>
								<div class="flex gap-2 pt-1 text-[11.5px]">
									<button
										type="button"
										onclick={() => {
											editingFactId = fact.id;
											editingFactVal = typeof fact.fact_value === 'string' ? fact.fact_value : JSON.stringify(fact.fact_value);
										}}
										class="text-[var(--accent)] hover:underline cursor-pointer"
									>
										Correct
									</button>
									<button type="button" onclick={() => deleteMemoryFact(fact.id)} class="text-[var(--status-danger-text)] hover:underline cursor-pointer">
										Remove
									</button>
								</div>
							{/if}
						</div>
					{/each}
				{/if}
			</div>
			{/if}
		</aside>
	{/if}
</div>
