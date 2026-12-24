<!-- An illustration. The marks do not report the state of the instance. -->
<svg viewBox="-400 -400 800 800" aria-hidden="true" fill="none">
	<defs>
		<pattern id="grid" width="56" height="56" patternUnits="userSpaceOnUse">
			<path d="M56 0H0V56" stroke="currentColor" stroke-opacity=".14" />
			<path d="M-3 0H3M0 -3V3" stroke="currentColor" stroke-opacity=".52" />
		</pattern>
		<radialGradient id="glass">
			<stop stop-color="#104737" stop-opacity=".85" />
			<stop offset=".7" stop-color="#0a2b26" stop-opacity=".64" />
			<stop offset="1" stop-color="#0d3a2f" stop-opacity=".46" />
		</radialGradient>
		<radialGradient id="light">
			<stop stop-color="currentColor" stop-opacity=".58" />
			<stop offset="1" stop-color="currentColor" stop-opacity="0" />
		</radialGradient>
		<g id="terrain" stroke="currentColor">
			{#each Array(36) as _, i}
				<path opacity={i % 5 === 0 ? .32 : .17}
					transform="translate({-i * 6} {i * 6}) scale({1 + i * .013} {1 + i * .012})"
					d="M-900 -420 C-610 -318 -538 -508 -440 -371 S-320 -275 -302 -175
						S-160 -170 -196 -75 S-120 26 -68 12 C46 -21 -16 142 70 144
						S187 181 164 247 S268 306 278 395 S426 368 450 472 S672 542 930 526" />
			{/each}
		</g>
	</defs>
	<use href="#terrain" transform="translate(-60 42)" />
	<use href="#terrain" transform="rotate(168) translate(-74 94)" />
	<path d="M-900 -900H900V900H-900Z" fill="url(#grid)" />
	<g stroke="currentColor">
		<circle r="336" stroke-dasharray="2 8" opacity=".38" />
		<circle r="282" opacity=".32" />
		<circle r="272" pathLength="360" stroke-dasharray=".22 .78" stroke-width="6" opacity=".48" />
		<circle r="270" pathLength="360" stroke-dasharray=".34 4.66" stroke-width="12" opacity=".85" />
		<circle r="256" fill="url(#glass)" opacity=".92" />
		{#each [64,128,192] as radius}
			<circle r={radius} opacity=".42" />
			<circle r={radius - 32} stroke-dasharray="1 5" opacity=".38" />
		{/each}
		<path d="M-290 0H290M0 -290V290" opacity=".45" />
		<path d="M-181 -181L181 181M-181 181L181 -181" stroke-dasharray="3 6" opacity=".5" />
	</g>
	<g fill="currentColor" text-anchor="middle" dominant-baseline="central" font-family="var(--mono)">
		{#each ['N','045','E','135','S','225','W','315'] as label, i}
			<text transform="rotate({i * 45}) translate(0 -307) rotate({i * -45})"
				font-size={i % 2 ? 11 : 15} opacity={i % 2 ? .72 : 1}>{label}</text>
		{/each}
	</g>
	<path d="M0 0L221.7 -128" stroke="#88ffdb" stroke-width="2" />
	<g color="#94ffde">
		<circle r="6" fill="currentColor" />
		<circle r="15" stroke="currentColor" />
	</g>
	{#each [[151,-109], [-107,-65], [-174,69], [-43,173], [88,75]] as [x,y]}
		<g transform="translate({x} {y})" color={y === 75 ? '#ffb56a' : '#58fac2'}>
			<circle r="30" fill="url(#light)" />
			<circle r="5" fill="currentColor" />
			<circle r="13" stroke="currentColor" opacity=".7" />
		</g>
	{/each}
</svg>
<div class="beam" aria-hidden="true"></div>

<style>
	svg {
		display: block;
		width: 100%;
		height: 100%;
		overflow: visible;
		color: #4fc4a5;
	}
	.beam {
		position: absolute;
		inset: 18%;
		border-radius: 50%;
		background: conic-gradient(from 330deg, transparent, #39ffb024 56deg, #40ffb982 90deg, transparent 90deg);
	}
</style>
