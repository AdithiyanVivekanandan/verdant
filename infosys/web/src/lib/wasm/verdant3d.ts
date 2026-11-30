export interface Verdant3DEngine {
	computeTerrain: (
		width: number,
		height: number,
		timeSec: number,
		moistureNorm: number,
		rainMm: number,
		tiltX: number,
		tiltY: number,
		cols: number,
		rows: number
	) => Float32Array;
	computeRain: (
		width: number,
		height: number,
		timeSec: number,
		rainMm: number,
		windMs: number
	) => Float32Array;
}

let cachedEnginePromise: Promise<Verdant3DEngine | null> | null = null;

/** Loads and caches the tiny Rust-compiled WebAssembly 3D terrain & hydrology kernel. */
export async function loadVerdant3DEngine(): Promise<Verdant3DEngine | null> {
	if (typeof window === 'undefined' || typeof WebAssembly === 'undefined') {
		return null;
	}
	if (cachedEnginePromise) {
		return cachedEnginePromise;
	}

	cachedEnginePromise = (async () => {
		try {
			const url = '/wasm/verdant_3d.wasm';
			let instance: WebAssembly.Instance;

			if (typeof WebAssembly.instantiateStreaming === 'function') {
				try {
					const streamed = await WebAssembly.instantiateStreaming(fetch(url));
					instance = streamed.instance;
				} catch {
					const res = await fetch(url);
					const bytes = await res.arrayBuffer();
					instance = (await WebAssembly.instantiate(bytes)).instance;
				}
			} else {
				const res = await fetch(url);
				const bytes = await res.arrayBuffer();
				instance = (await WebAssembly.instantiate(bytes)).instance;
			}

			const ex = instance.exports as {
				memory: WebAssembly.Memory;
				ptr_vertices: () => number;
				ptr_drops: () => number;
				compute_terrain: (
					w: number,
					h: number,
					t: number,
					m: number,
					r: number,
					tx: number,
					ty: number,
					cols: number,
					rows: number
				) => number;
				compute_rain: (w: number, h: number, t: number, r: number, wind: number) => number;
			};

			const vertPtr = ex.ptr_vertices();
			const dropPtr = ex.ptr_drops();

			return {
				computeTerrain(w, h, t, m, r, tx, ty, cols, rows) {
					const count = ex.compute_terrain(w, h, t, m, r, tx, ty, cols, rows);
					return new Float32Array(ex.memory.buffer, vertPtr, count * 3);
				},
				computeRain(w, h, t, r, wind) {
					const count = ex.compute_rain(w, h, t, r, wind);
					if (count <= 0) return new Float32Array(0);
					return new Float32Array(ex.memory.buffer, dropPtr, count * 4);
				}
			};
		} catch {
			cachedEnginePromise = null;
			return null;
		}
	})();

	return cachedEnginePromise;
}
