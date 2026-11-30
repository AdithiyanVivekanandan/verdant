import { env } from '$env/dynamic/private';
import { json } from '@sveltejs/kit';
import type { RequestHandler } from './$types';

export const POST: RequestHandler = async ({ request }) => {
	const apiOrigin = (env.VERDANT_API_URL || 'http://127.0.0.1:8004').replace(/\/+$/, '');
	const backendUrl = `${apiOrigin}/api/v1/copilot/chat`;
	const requestId = request.headers.get('x-request-id') || crypto.randomUUID();
	const authHeader = request.headers.get('authorization');

	if (!authHeader) {
		return json({ detail: 'Authentication token is required.', request_id: requestId }, { status: 401 });
	}

	let body: any;
	try {
		body = await request.json();
	} catch {
		return json({ detail: 'Invalid JSON request body.', request_id: requestId }, { status: 400 });
	}

	if (!body?.message || typeof body.message !== 'string' || !body.message.trim()) {
		return json({ detail: 'Message is required.', request_id: requestId }, { status: 400 });
	}

	try {
		const upstream = await fetch(backendUrl, {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json',
				Authorization: authHeader,
				'X-Request-ID': requestId
			},
			body: JSON.stringify({
				message: body.message.trim(),
				language: body.language || 'en',
				session_id: body.session_id || undefined,
				conversation_id: body.conversation_id || undefined,
				client_idempotency_key: body.client_idempotency_key || undefined,
				asr_confidence: body.asr_confidence ?? undefined,
				farmer_context: body.farmer_context || body.farmerContext || undefined
			}),
			signal: AbortSignal.timeout(45000)
		});

		const text = await upstream.text();
		let payload: any;
		try {
			payload = text ? JSON.parse(text) : {};
		} catch {
			payload = { detail: text || 'Unexpected response from AI orchestrator.' };
		}

		return json(payload, {
			status: upstream.status,
			headers: {
				'X-Request-ID': upstream.headers.get('X-Request-ID') || requestId
			}
		});
	} catch (err: any) {
		const isTimeout = err?.name === 'TimeoutError' || err?.name === 'AbortError';
		return json(
			{
				detail: isTimeout
					? 'The AI orchestration request timed out.'
					: 'Failed to connect to the Verdant AI orchestrator.',
				request_id: requestId
			},
			{ status: isTimeout ? 504 : 502 }
		);
	}
};
