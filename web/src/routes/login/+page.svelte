<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api.ts';
	import Logo from '#lib/components/Logo.svelte';
	import Radar from './Radar.svelte';

	let reveal = $state(false);
	let key = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		reveal = false;
		busy = true;
		error = '';
		try {
			await api.post('/api/session', { key });
			const next = page.url.searchParams.get('next');
			// Only a path of this site: never an address handed in through the link.
			await goto(next && next.startsWith('/') && !next.startsWith('//') ? next : '/');
		} catch (err) {
			error = err instanceof ApiError && err.status === 401 ? 'Invalid API key. Check the key and try again.' : String(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Sign in · Recon</title></svelte:head>

<div class="wrap">
	<div class="entry">
		<div class="art">
			<Radar />
			<div class="brand"><Logo size={30} /> Recon</div>
		</div>
		<form onsubmit={submit}>
			<h1>Sign in</h1>
			<p class="muted">Use your API key to access Recon.</p>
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
					aria-describedby={error ? 'login-error' : undefined}
					oninput={() => (error = '')}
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
</div>

<style>
	.wrap {
		min-height: 100%;
		display: grid;
		place-items: center;
		padding: 24px;
		background:
			radial-gradient(circle, #c0e8e811 1px, transparent 1px) center / 22px 22px,
			radial-gradient(ellipse at 32% 45%, #10322b80, transparent 60%);
	}
	.entry {
		display: grid;
		grid-template-columns: 1fr 1.05fr;
		width: min(924px, 100%);
		min-height: 490px;
		border: 1px solid var(--line-strong);
		border-radius: 20px;
		overflow: hidden;
		background: var(--surface);
		box-shadow: 0 32px 90px #0006;
	}
	.art {
		position: relative;
		overflow: hidden;
		background: radial-gradient(ellipse, #0d4134, #092320 65%, #091d1b);
		border-right: 1px solid #65deb426;
	}
	.brand {
		position: relative;
		display: flex;
		align-items: center;
		gap: 9px;
		margin: 25px 28px;
		font-weight: 650;
		font-size: 21px;
		letter-spacing: -.04em;
	}
	form {
		display: flex;
		flex-direction: column;
		justify-content: center;
		min-width: 0;
		padding: clamp(32px, 5vw, 60px);
	}
	h1 {
		font-size: 30px;
		letter-spacing: -.035em;
		color: var(--text-strong);
	}
	p {
		margin: 8px 0 0;
		overflow-wrap: anywhere;
	}
	label {
		font-size: 13px;
		font-weight: 550;
		margin: 32px 0 8px;
	}
	.field {
		position: relative;
		display: flex;
		align-items: center;
		color: var(--faint);
	}
	svg {
		width: 18px;
		height: 18px;
		stroke: currentColor;
		stroke-width: 1.8;
		stroke-linecap: round;
		stroke-linejoin: round;
		fill: none;
	}
	.key {
		position: absolute;
		left: 14px;
		pointer-events: none;
	}
	input {
		width: 100%;
		height: 46px;
		padding: 0 46px 0 42px;
		background: var(--bg);
		font-size: 16px;
	}
	input::placeholder {
		color: var(--faint);
		font-size: 14px;
	}
	.reveal {
		position: absolute;
		right: 2px;
		width: 42px;
		height: 42px;
		display: grid;
		place-items: center;
		color: var(--muted);
		cursor: pointer;
		background: none;
		border: none;
		border-radius: 6px;
	}
	.reveal:hover {
		color: var(--text-strong);
	}
	.btn {
		margin-top: 20px;
		justify-content: center;
		height: 44px;
		gap: 9px;
		font-size: 14px;
		font-weight: 600;
	}
	.btn:disabled {
		opacity: .8;
	}
	.session {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 6px;
		font-size: 12px;
		color: var(--faint);
		margin-top: 22px;
	}
	.session svg {
		width: 14px;
		height: 14px;
	}
	@media (max-width: 760px) {
		.wrap { padding: 16px; }
		.entry {
			grid-template-columns: minmax(0, 1fr);
			width: min(430px, 100%);
			min-height: 0;
		}
		.art {
			height: clamp(96px, 18svh, 150px);
			display: flex;
			align-items: center;
			border: 0;
			border-bottom: 1px solid #65deb426;
		}
		.brand {
			margin: 0;
			padding-left: 22px;
			width: 100%;
			height: 100%;
			background: linear-gradient(90deg, #091d1b 15%, transparent 85%);
		}
		form { padding: 30px clamp(20px, 6vw, 32px); }
		h1 { font-size: 26px; }
		label { margin-top: 24px; }
	}
</style>
