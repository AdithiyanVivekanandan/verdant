<script lang="ts">
	import { onMount } from 'svelte';
	import { loadVerdant3DEngine, type Verdant3DEngine } from '$lib/wasm/verdant3d';

	interface Props {
		variant?: 'hero' | 'card';
		moisturePct?: number | null;
		rainMm?: number;
		windMs?: number;
		badgeCode?: string;
		class?: string;
	}

	let {
		variant = 'hero',
		moisturePct = 46,
		rainMm = 0,
		windMs = 1.2,
		badgeCode = '',
		class: className = ''
	}: Props = $props();

	let canvasEl: HTMLCanvasElement | undefined = $state();
	let wasmActive = $state(false);
	let tiltX = $state(0.06);
	let tiltY = $state(0);

	let moistureNorm = $derived.by(() => {
		const m = moisturePct ?? 45;
		return Math.max(0, Math.min(1, m / 100));
	});

	function handlePointerMove(e: PointerEvent) {
		if (!canvasEl) return;
		const rect = canvasEl.getBoundingClientRect();
		const nx = (e.clientX - rect.left) / Math.max(1, rect.width) - 0.5;
		const ny = (e.clientY - rect.top) / Math.max(1, rect.height) - 0.5;
		tiltX = nx * 0.28;
		tiltY = ny * 0.16;
	}

	function handlePointerLeave() {
		tiltX = 0.06;
		tiltY = 0;
	}

	onMount(() => {
		let engine: Verdant3DEngine | null = null;
		let raf = 0;
		let destroyed = false;
		const reducedMotion =
			typeof window !== 'undefined' &&
			window.matchMedia('(prefers-reduced-motion: reduce)').matches;
		const start = performance.now();

		const drawFrame = (nowMs: number) => {
			if (destroyed || !canvasEl || !engine) return;
			const rect = canvasEl.getBoundingClientRect();
			const w = Math.max(80, Math.round(rect.width));
			const h = Math.max(60, Math.round(rect.height));
			const dpr = Math.min(window.devicePixelRatio || 1, 2);

			if (canvasEl.width !== Math.round(w * dpr) || canvasEl.height !== Math.round(h * dpr)) {
				canvasEl.width = Math.round(w * dpr);
				canvasEl.height = Math.round(h * dpr);
			}

			const ctx = canvasEl.getContext('2d');
			if (!ctx) return;

			ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
			ctx.clearRect(0, 0, w, h);

			const isDark = document.documentElement.classList.contains('dark');
			const timeSec = reducedMotion ? 0.5 : (nowMs - start) * 0.001;
			const cols = variant === 'hero' ? 24 : 14;
			const rows = variant === 'hero' ? 8 : 6;
			const verts = engine.computeTerrain(w, h, timeSec, moistureNorm, rainMm, tiltX, tiltY, cols, rows);

			// 1. Atmospheric sky + distant sunlit ridges
			const skyGrad = ctx.createLinearGradient(0, 0, 0, h * 0.62);
			if (isDark) {
				skyGrad.addColorStop(0, '#13201A');
				skyGrad.addColorStop(1, '#1C3025');
			} else {
				skyGrad.addColorStop(0, rainMm >= 3 ? '#DCE7EA' : '#F3EFE2');
				skyGrad.addColorStop(1, rainMm >= 3 ? '#C6D8DA' : '#EAE9D8');
			}
			ctx.fillStyle = skyGrad;
			ctx.fillRect(0, 0, w, h);

			// Soft warm sun glow behind valley
			const sunX = variant === 'hero' ? w * 0.68 : w * 0.62;
			const sunY = variant === 'hero' ? h * 0.34 : h * 0.28;
			const sunR = Math.min(w, h) * (variant === 'hero' ? 0.45 : 0.42);
			const sunGrad = ctx.createRadialGradient(sunX, sunY, 2, sunX, sunY, sunR);
			sunGrad.addColorStop(0, isDark ? 'rgba(212, 180, 108, 0.26)' : 'rgba(244, 212, 134, 0.52)');
			sunGrad.addColorStop(1, 'rgba(244, 212, 134, 0)');
			ctx.fillStyle = sunGrad;
			ctx.fillRect(0, 0, w, h);

			// Distant mountain ridge silhouette
			ctx.beginPath();
			ctx.moveTo(0, h * 0.52);
			ctx.quadraticCurveTo(w * 0.35, h * 0.36, w * 0.62, h * 0.19);
			ctx.quadraticCurveTo(w * 0.82, h * 0.31, w, h * 0.44);
			ctx.lineTo(w, h);
			ctx.lineTo(0, h);
			ctx.closePath();
			ctx.fillStyle = isDark ? 'rgba(42, 66, 52, 0.55)' : 'rgba(176, 198, 178, 0.52)';
			ctx.fill();

			// 2. WASM-projected 3D terraced strips (back-to-front painter's order)
			for (let r = 0; r < rows - 1; r++) {
				const depthT = r / (rows - 1);
				ctx.beginPath();
				for (let c = 0; c < cols; c++) {
					const idx = (r * cols + c) * 3;
					const x = verts[idx];
					const y = verts[idx + 1];
					if (c === 0) ctx.moveTo(x, y);
					else ctx.lineTo(x, y);
				}
				for (let c = cols - 1; c >= 0; c--) {
					const idx = ((r + 1) * cols + c) * 3;
					ctx.lineTo(verts[idx], verts[idx + 1]);
				}
				ctx.closePath();

				const dryness = Math.max(0, Math.min(1, (0.42 - moistureNorm) * 2.2));
				const greenHue = Math.round(98 - dryness * 34 + depthT * 8);
				const sat = Math.round((variant === 'card' ? 46 : 38) + moistureNorm * 14);
				const light = isDark
					? Math.round(16 + depthT * 14)
					: Math.round(62 - depthT * 20);
				ctx.fillStyle = `hsl(${greenHue}, ${sat}%, ${light}%)`;
				ctx.fill();

				// Delicate terrace contour line separating paddies
				ctx.strokeStyle = isDark
					? 'rgba(220, 238, 224, 0.14)'
					: 'rgba(255, 253, 246, 0.56)';
				ctx.lineWidth = variant === 'hero' ? 1.15 : 1;
				ctx.stroke();
			}

			// 3. Tiny farmhouse & shade tree focal anchor in Hero variant (mirrors desktop mockup)
			if (variant === 'hero' && w >= 220) {
				const fx = w * 0.54;
				const fy = h * 0.49;
				// Tree canopy
				ctx.fillStyle = isDark ? '#325E3B' : '#58823B';
				ctx.beginPath();
				ctx.arc(fx - 26, fy - 7, 10, 0, Math.PI * 2);
				ctx.arc(fx - 19, fy - 12, 8.5, 0, Math.PI * 2);
				ctx.arc(fx - 14, fy - 6, 7.5, 0, Math.PI * 2);
				ctx.fill();
				ctx.fillStyle = isDark ? '#2B3A2C' : '#5E4B39';
				ctx.fillRect(fx - 21, fy - 2, 3, 9);

				// Farmhouse roof + wall
				ctx.fillStyle = isDark ? '#4F4236' : '#8A6A4B';
				ctx.beginPath();
				ctx.moveTo(fx + 6, fy);
				ctx.lineTo(fx + 18, fy - 9);
				ctx.lineTo(fx + 30, fy);
				ctx.closePath();
				ctx.fill();
				ctx.fillStyle = isDark ? '#3A342D' : '#EDE4D3';
				ctx.fillRect(fx + 9, fy, 18, 9);
			}

			// 4. WASM-computed 3D rainfall streaks if rain forecasted / active
			if (rainMm > 0.15) {
				const drops = engine.computeRain(w, h, timeSec, rainMm, windMs);
				ctx.lineCap = 'round';
				ctx.lineWidth = 1.2;
				for (let i = 0; i < drops.length; i += 4) {
					const x = drops[i];
					const y = drops[i + 1];
					const len = drops[i + 2];
					const alpha = drops[i + 3];
					ctx.strokeStyle = isDark
						? `rgba(148, 203, 232, ${alpha})`
						: `rgba(74, 134, 178, ${alpha})`;
					ctx.beginPath();
					ctx.moveTo(x, y);
					ctx.lineTo(x - windMs * 1.1, y + len);
					ctx.stroke();
				}
			}

			if (!reducedMotion && !destroyed) {
				raf = requestAnimationFrame(drawFrame);
			}
		};

		loadVerdant3DEngine().then((loaded) => {
			if (destroyed || !loaded) return;
			engine = loaded;
			wasmActive = true;
			raf = requestAnimationFrame(drawFrame);
		});

		return () => {
			destroyed = true;
			if (raf) cancelAnimationFrame(raf);
		};
	});
</script>

<div
	class="relative overflow-hidden select-none {className}"
	onpointermove={handlePointerMove}
	onpointerleave={handlePointerLeave}
	aria-hidden="true"
>
	<!-- Crisp instant SVG fallback before WASM streams in (~0ms paint) -->
	<svg
		viewBox="0 0 400 200"
		preserveAspectRatio="xMidYMid slice"
		class="absolute inset-0 h-full w-full transition-opacity duration-300 {wasmActive ? 'opacity-0' : 'opacity-100'}"
	>
		<defs>
			<linearGradient id="vfb-sky" x1="0" y1="0" x2="0" y2="1">
				<stop offset="0%" stop-color="#F2EEE1" />
				<stop offset="100%" stop-color="#E1E6D6" />
			</linearGradient>
		</defs>
		<rect width="400" height="200" fill="url(#vfb-sky)" />
		<path d="M0 112 Q160 66 260 44 T400 92 L400 200 L0 200 Z" fill="#C4D5BF" />
		<path d="M0 130 C90 105 220 112 400 92 L400 200 L0 200 Z" fill="#82AB5B" />
		<path d="M0 156 C120 124 260 138 400 120 L400 200 L0 200 Z" fill="#5D8C47" />
	</svg>

	<canvas
		bind:this={canvasEl}
		class="relative block h-full w-full"
	></canvas>

	{#if variant === 'card' && badgeCode}
		<span
			class="absolute bottom-2 left-2 rounded-md bg-[#11261B]/82 backdrop-blur-xs px-2 py-0.5 font-mono text-[10.5px] font-bold tracking-wider text-[#F4F7F4] border border-white/15"
		>
			{badgeCode}
		</span>
	{/if}
</div>
