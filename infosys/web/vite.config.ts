import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

const apiProxyTarget = process.env.API_PROXY_TARGET || 'http://127.0.0.1:8004';

export default defineConfig({
	plugins: [tailwindcss(), sveltekit()],
	server: {
		proxy: {
			'/api/v1': {
				target: apiProxyTarget,
				changeOrigin: true,
				ws: true
			}
		}
	},
	preview: {
		proxy: {
			'/api/v1': {
				target: apiProxyTarget,
				changeOrigin: true,
				ws: true
			}
		}
	}
});
