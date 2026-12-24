<!-- Decorative artwork only. The marks echo the two colors of the logo. -->
<svg viewBox="-220 -240 440 480" fill="none" aria-hidden="true">
	<defs>
		<pattern id="grid" width="36" height="36" patternUnits="userSpaceOnUse">
			<path d="M36 0H0V36" stroke="currentColor" stroke-opacity=".14" />
		</pattern>
		<linearGradient id="beam" x1="0" y1="0" x2="0.56" y2="0.82">
			<stop stop-color="#37efab" stop-opacity="0" offset=".23" />
			<stop stop-color="#37efab" stop-opacity=".12" offset=".75" />
			<stop stop-color="#37efab" stop-opacity=".5" offset="1" />
		</linearGradient>
		<radialGradient id="light">
			<stop stop-color="currentColor" stop-opacity=".55" />
			<stop offset="1" stop-color="currentColor" stop-opacity="0" />
		</radialGradient>
		<g id="coast" stroke="currentColor" stroke-width=".8">
			{#each Array(28) as _, i}
				<path transform="translate({-i * 4} {i * 5})"
					d="M-390 -118Q-210 -182 -169 -113T-82 -30C-5 -19 -43 71 30 88S110 89 128 158S271 189 338 258" />
			{/each}
		</g>
	</defs>
	<path fill="url(#grid)" d="M-250 -280H250V280H-250Z" />
	<g opacity=".16">
		<use href="#coast" transform="translate(-32 35)" />
		<use href="#coast" transform="rotate(168) translate(-70 90)" />
	</g>
	<g transform="translate(0 16)">
		<g stroke="currentColor">
			<circle r="156" fill="#051918" fill-opacity=".54" stroke-opacity=".58" />
			<circle r="166" stroke-dasharray="1 3" pathLength="720" stroke-width="5" opacity=".42" />
			<circle r="166" stroke-dasharray="1 29" pathLength="720" stroke-width="11" opacity=".8" />
			<circle r="117" opacity=".36" />
			<circle r="78" opacity=".42" />
			<circle r="39" opacity=".46" />
			<path d="M-156 0H156M0 -156V156" opacity=".5" />
			<path d="M-110 -110L110 110M-110 110L110 -110" stroke-dasharray="2 5" opacity=".45" />
		</g>
		<g fill="currentColor" text-anchor="middle" font-size="10" font-family="var(--mono)">
			<text y="-181">N</text>
			<text x="185" y="4">E</text>
			<text y="192">S</text>
			<text x="-185" y="4">W</text>
		</g>
		<path d="M0 0L-27 -153.6A156 156 0 0 1 135 -78Z" fill="url(#beam)" />
		<path d="M0 0L135 -78" stroke="#78ffce" stroke-width="1.5" />
		{#each [[0, 0], [91, -62], [-85, -47], [-53, 71], [51, 35]] as [x, y]}
			<g transform="translate({x} {y})" color={y === 35 ? '#ffb56a' : '#58fac2'}>
				<circle r="17" fill="url(#light)" />
				<circle r="3.5" fill="currentColor" />
				<circle r="9" stroke="currentColor" opacity=".6" />
			</g>
		{/each}
	</g>
</svg>

<style>
	svg {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		color: #50cdab;
	}
	@media (max-width: 760px) {
		svg {
			inset: -103px -46px auto auto;
			width: 300px;
			height: 328px;
		}
	}
</style>
