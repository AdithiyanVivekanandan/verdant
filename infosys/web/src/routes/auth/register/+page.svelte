<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, ApiError, setAuthToken } from '$lib/api';

  let fullName = $state('');
  let email = $state('');
  let password = $state('');
  let confirmPassword = $state('');
  let preferredLanguage = $state('en');
  let loading = $state(false);
  let error = $state('');

  async function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    if (password !== confirmPassword) {
      error = 'Passwords do not match.';
      return;
    }

    loading = true;
    try {
      const res = await api.post<{ access_token?: string }>(
        '/api/v1/auth/register',
        {
          email: email.trim(),
          password,
          full_name: fullName.trim(),
          preferred_language: preferredLanguage
        },
        { skipAuth: true }
      );
      if (res?.access_token) {
        setAuthToken(res.access_token);
        goto('/');
      } else {
        goto('/login?registered=1');
      }
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Account registration failed.';
    } finally {
      loading = false;
    }
  }
</script>

<svelte:head>
  <title>Create account - Verdant</title>
</svelte:head>

<div class="min-h-screen w-full flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
  <div class="w-full max-w-md v-card p-6 sm:p-7 space-y-5">
    <div>
      <h1 class="text-[20px] font-semibold text-[var(--text-primary)]">Create account</h1>
      <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">Register your Verdant farm account</p>
    </div>

    {#if error}
      <div role="alert" class="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] p-3 text-[12.5px] text-[var(--status-danger-text)]">
        {error}
      </div>
    {/if}

    <form onsubmit={handleSubmit} class="space-y-4">
      <div>
        <label for="reg-name" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Full name</label>
        <input id="reg-name" type="text" required bind:value={fullName} class="v-input" />
      </div>

      <div>
        <label for="reg-email" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Email</label>
        <input id="reg-email" type="email" required bind:value={email} class="v-input" />
      </div>

      <div>
        <label for="reg-lang" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Preferred language</label>
        <select id="reg-lang" bind:value={preferredLanguage} class="v-input">
          <option value="en">English (EN)</option>
          <option value="hi">हिंदी (Hindi)</option>
          <option value="kn">ಕನ್ನಡ (Kannada)</option>
          <option value="ta">தமிழ் (Tamil)</option>
        </select>
      </div>

      <div>
        <label for="reg-pass" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Password</label>
        <input id="reg-pass" type="password" required minlength="6" bind:value={password} class="v-input" />
      </div>

      <div>
        <label for="reg-confirm" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Confirm password</label>
        <input id="reg-confirm" type="password" required minlength="6" bind:value={confirmPassword} class="v-input" />
      </div>

      <button type="submit" disabled={loading} class="v-btn-primary w-full min-h-[46px] justify-center text-[14px]">
        {loading ? 'Creating account...' : 'Create account'}
      </button>
    </form>

    <p class="text-center text-[12px] text-[var(--text-secondary)]">
      Already have an account? <a href="/login" class="text-[var(--accent)] hover:underline">Sign in</a>
    </p>
  </div>
</div>
