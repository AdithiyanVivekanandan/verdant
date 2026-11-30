<script lang="ts">
  import { goto } from '$app/navigation';
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import VerdantLogo from '$lib/components/VerdantLogo.svelte';
  import { api, ApiError, setAuthToken } from '$lib/api';

  let email = $state('');
  let password = $state('');
  let showPassword = $state(false);
  let loading = $state(false);
  let error = $state('');
  let registeredMessage = $state(false);

  onMount(() => {
    if (typeof window !== 'undefined') {
      registeredMessage = new URLSearchParams(window.location.search).get('registered') === '1';
    }
  });

  async function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    loading = true;
    try {
      const res = await api.post<{ access_token?: string; user?: any }>(
        '/api/v1/auth/login',
        { email: email.trim(), password },
        { skipAuth: true }
      );
      if (res?.access_token) {
        setAuthToken(res.access_token);
        goto('/');
      } else {
        error = 'Authentication response did not include an access token.';
      }
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Sign-in failed. Check your email and password.';
    } finally {
      loading = false;
    }
  }

  async function handleDevWorkspaceLogin() {
    error = '';
    loading = true;
    try {
      setAuthToken('demo-token');
      await api.get('/api/v1/auth/me');
      goto('/');
    } catch (err: any) {
      setAuthToken(null);
      error = err instanceof ApiError ? err.message : 'Development workspace login is unavailable on this server.';
    } finally {
      loading = false;
    }
  }
</script>

<svelte:head>
  <title>Sign in - Verdant</title>
</svelte:head>

<div class="min-h-screen w-full flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
  <div class="w-full max-w-4xl grid grid-cols-1 md:grid-cols-12 gap-8 items-center">
    <div class="md:col-span-6 space-y-5">
      <VerdantLogo size={48} showTagline={true} wordmarkClass="text-[30px]" />

      <h1 class="font-editorial text-[30px] sm:text-[34px] font-medium tracking-[-0.025em] text-[var(--text-primary)] leading-[1.14]">
        Know when to water each field, and how much.
      </h1>

      <p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
        Track soil moisture, check local rain forecasts, and see clear daily advice for every field in English, Hindi, or Kannada.
      </p>

      <div class="grid grid-cols-2 gap-3 pt-2 text-[12.5px]">
        <div class="v-card p-3.5">
          <div class="font-semibold text-[var(--text-primary)]">Clear daily advice</div>
          <p class="text-[var(--text-secondary)] mt-0.5">Soil moisture and upcoming rain combined into simple next steps</p>
        </div>
        <div class="v-card p-3.5">
          <div class="font-semibold text-[var(--text-primary)]">Speak or type</div>
          <p class="text-[var(--text-secondary)] mt-0.5">Ask about any field in English, Hindi, or Kannada</p>
        </div>
      </div>
    </div>

    <div class="md:col-span-6 v-card p-6 sm:p-7 space-y-5">
      <div>
        <h2 class="text-[18px] font-semibold text-[var(--text-primary)]">Sign in</h2>
        <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">Use your Verdant / Supabase account credentials</p>
      </div>

      {#if registeredMessage}
        <div class="rounded-lg border border-[var(--status-ok-text)]/30 bg-[var(--status-ok-bg)] p-3 text-[12.5px] text-[var(--status-ok-text)]">
          Account created. Sign in with your email and password.
        </div>
      {/if}

      {#if error}
        <div role="alert" class="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] p-3 text-[12.5px] text-[var(--status-danger-text)]">
          {error}
        </div>
      {/if}

      <form onsubmit={handleSubmit} class="space-y-4">
        <div>
          <label for="login-email" class="block text-[13px] font-medium text-[var(--text-primary)] mb-1">Email</label>
          <input id="login-email" type="email" required bind:value={email} placeholder="you@farm.org" class="v-input min-h-[44px]" />
        </div>

        <div>
          <label for="login-pass" class="block text-[13px] font-medium text-[var(--text-primary)] mb-1">Password</label>
          <div class="relative">
            <input
              id="login-pass"
              type={showPassword ? 'text' : 'password'}
              required
              bind:value={password}
              class="v-input min-h-[44px] pr-11"
            />
            <button
              type="button"
              onclick={() => (showPassword = !showPassword)}
              class="absolute right-1.5 top-1/2 -translate-y-1/2 h-9 w-9 flex items-center justify-center text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              aria-label={showPassword ? 'Hide password' : 'Show password'}
            >
              <Icon name={showPassword ? 'eye-off' : 'eye'} size={16} />
            </button>
          </div>
        </div>

        <button type="submit" disabled={loading} class="v-btn-primary w-full min-h-[46px] justify-center text-[14px]">
          {loading ? 'Signing in...' : 'Sign in'}
        </button>
      </form>

      <div class="pt-3 border-t border-[var(--border-hairline)] space-y-3">
        <button type="button" disabled={loading} onclick={handleDevWorkspaceLogin} class="v-btn-secondary w-full min-h-[44px] justify-center text-[13px]">
          Continue with demo farm
        </button>
        <p class="text-center text-[12.5px] text-[var(--text-secondary)]">
          Need an account? <a href="/auth/register" class="text-[var(--accent)] hover:underline">Create account</a>
        </p>
      </div>
    </div>
  </div>
</div>
