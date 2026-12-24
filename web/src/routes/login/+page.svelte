<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api.ts';
	import Logo from '#lib/components/Logo.svelte';
	import Radar from './Radar.svelte';

	let reveal = $state(false);
	let key = $state('');
	let error = $state('');
	let invalid = $state(false);
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		invalid = false;
		reveal = false;
		busy = true;
		error = '';
		try {
			await api.post('/api/session', { key });
			const next = page.url.searchParams.get('next');
			// Only a path of this site: never an address handed in through the link.
			await goto(next && next.startsWith('/') && !next.startsWith('//') ? next : '/');
		} catch (err) {
			invalid = err instanceof ApiError && err.status === 401;
			if (invalid) error = 'Invalid API key. Check the key and try again.';
			else if (err instanceof ApiError) error = err.message;
			else error = 'Could not sign in. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Sign in · Recon</title></svelte:head>

<div class="wrap">
	<div class="art"><Radar /></div>
	<form onsubmit={submit}>
		<div class="brand"><Logo size={34} /> Recon</div>
		<h1>Sign in</h1>
		<p class="muted">Use the API key for your instance.</p>
		<label for="key">API key</label>
		<div class="field">
			<svg class="key" viewBox="0 0 24 24" aria-hidden="true">
				<path d="M10.4 10.6a6 6 0 1 1 3 3L6 21H2v-4h3v-3h2Z" />
				<circle cx="17" cy="7" r="1" />
			</svg>
			<input
				id="key" class="input" type={reveal ? 'text' : 'password'}
				autocomplete="current-password" autocapitalize="off" spellcheck="false"
				placeholder="Enter your API key" bind:value={key} required readonly={busy}
				aria-invalid={invalid}
				aria-describedby={error ? 'login-error' : undefined}
				oninput={() => { error = ''; invalid = false; }}
			/>
			<button class="reveal" type="button" aria-label={reveal ? 'Hide API key' : 'Show API key'}
				disabled={busy} onclick={() => (reveal = !reveal)}>
				<svg viewBox="0 0 24 24" aria-hidden="true">
					{#if reveal}
						<path d="M3 3l18 18M9 5.5C15 4 20 8 22 12a18 18 0 0 1-3 4M6 7Q3 9 2 12q6 10 15 6M10 10a3 3 0 0 0 4 4" />
					{:else}
						<path d="M2 12Q12 -2 22 12Q12 26 2 12Z" />
						<circle cx="12" cy="12" r="3" />
					{/if}
				</svg>
			</button>
		</div>
		{#if error}<p id="login-error" class="error" role="alert">{error}</p>{/if}
		<button class="btn btn-primary" type="submit" disabled={busy || !key}>
			{busy ? 'Signing in…' : 'Sign in'}
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12h16m-7-7 7 7-7 7" /></svg>
		</button>
		<p class="session">
			<svg viewBox="0 0 24 24" aria-hidden="true">
				<rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3" />
			</svg>
			Your session lasts 30 days.
		</p>
	</form>
</div>

<style>
	.wrap {
		position: relative;
		isolation: isolate;
		display: grid;
		grid-template-columns: 54% 46%;
		align-items: center;
		min-height: 100%;
		padding-block: 44px;
		overflow: hidden;
		background: radial-gradient(circle at 28% 50%, #104032, #081f1d min(33vw, 53vh), #071314 min(56vw, 92vh));
	}
	.art {
		position: absolute;
		z-index: -1;
		left: 28%;
		top: 50%;
		width: min(58vw, 94vh, 960px);
		aspect-ratio: 1;
		transform: translate(-50%, -50%);
	}
	.wrap::after {
		content: '';
		position: absolute;
		z-index: -1;
		inset: 0;
		background: linear-gradient(90deg, transparent 42%, var(--bg) 57%);
	}
	form {
		grid-column: 2;
		display: flex;
		flex-direction: column;
		justify-self: center;
		width: min(390px, 76%);
		margin-right: 10%;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 10px;
		font-weight: 650;
		font-size: 23px;
		letter-spacing: -.045em;
		margin-bottom: 48px;
	}
	h1 {
		font-size: 36px;
		font-weight: 580;
		letter-spacing: -.045em;
		color: var(--text-strong);
	}
	p {
		margin: 10px 0 0;
		overflow-wrap: anywhere;
	}
	.muted { font-size: 15px; }
	label {
		font-size: 14px;
		font-weight: 550;
		margin: 32px 0 9px;
	}
	.field {
		position: relative;
		display: flex;
		align-items: center;
		color: var(--muted);
	}
	svg {
		width: 19px;
		height: 19px;
		stroke: currentColor;
		stroke-width: 1.8;
		stroke-linecap: round;
		stroke-linejoin: round;
		fill: none;
	}
	.key {
		position: absolute;
		left: 15px;
		pointer-events: none;
	}
	input {
		width: 100%;
		height: 50px;
		padding: 0 48px 0 46px;
		border-color: color-mix(in oklch, var(--faint) 70%, var(--bg));
		border-radius: 10px;
		font-size: 16px;
	}
	input[aria-invalid='true'] { border-color: var(--bad); }
	input::placeholder {
		color: var(--faint);
		font-size: 14px;
	}
	.reveal {
		position: absolute;
		right: 3px;
		width: 44px;
		height: 44px;
		display: grid;
		place-items: center;
		color: var(--muted);
		cursor: pointer;
		background: none;
		border: none;
		border-radius: 6px;
	}
	.btn {
		margin-top: 20px;
		justify-content: center;
		height: 48px;
		border-radius: 10px;
		gap: 10px;
		font-size: 15px;
		font-weight: 600;
		background: var(--accent-hover);
	}
	.session {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 7px;
		font-size: 13px;
		color: var(--muted);
		margin-top: 22px;
	}
	.session svg {
		width: 15px;
		height: 15px;
	}
	@media (hover: hover) {
		.reveal:hover { color: var(--text-strong); }
		.btn:not(:disabled):hover { background: var(--accent-text); }
	}
	@media (max-width: 820px) {
		.wrap {
			grid-template-columns: minmax(0, 1fr);
			padding: clamp(148px, 24svh, 288px) 24px 48px;
			align-content: center;
		}
		.art {
			left: 50%;
			width: clamp(380px, 56svh, 660px);
			top: 9svh;
		}
		.wrap::after {
			background: linear-gradient(transparent 6svh, var(--bg) min(32svh, 400px));
		}
		form {
			grid-column: 1;
			margin: 0;
			width: min(390px, 100%);
		}
		.brand { margin-bottom: 30px; }
		h1 { font-size: 32px; }
	}
	@media (max-width: 820px) and (max-height: 620px) {
		.wrap { padding-block: 24px; background: var(--bg); }
		.art { display: none; }
		.brand { margin-bottom: 16px; }
		label { margin-top: 18px; }
	}
</style>
