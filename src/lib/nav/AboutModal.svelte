<script lang="ts">
	import Icon from "../Icon.svelte";
	import Modal from "../Modal.svelte";

	interface Props {
		onClose: () => void;
	}

	let { onClose }: Props = $props();
</script>

<Modal title="About" {onClose} maxWidth="400px">
	<div class="content">
		<div class="inner">
			<p>
				A personal fork of
				<a href="https://github.com/sbondCo/Watcharr" target="_blank"
					>Watcharr</a
				>, kept to track watched movies and TV shows.
			</p>
			<div class="horizontal-icon-list">
				<a
					href="https://github.com/simonbcn/Watcharr"
					target="_blank"
					title="Source code of this fork"
				>
					<Icon i="github" wh={60} />
					Source<br />
					Code
				</a>
			</div>
			<h5 class="norm">Movie and show data comes from:</h5>
			<div class="horizontal-icon-list">
				<a href="https://www.themoviedb.org/" target="_blank" title="TMDB">
					<Icon i="tmdb" wh={60} />
				</a>
			</div>
			<p class="notice">
				This product uses the TMDB API but is not endorsed or certified by TMDB.
			</p>
			<h5 class="norm">
				<a
					href="https://github.com/simonbcn/Watcharr/blob/tmdb-lang/ATTRIBUTION.md"
					target="_blank"
				>
					See the attribution file.
				</a>
			</h5>
		</div>
	</div>
</Modal>

<style lang="scss">
	p {
		margin: 8px 0px;

		> a {
			text-decoration: underline;
		}

		&.notice {
			font-size: 12px;
			text-align: center;
		}
	}

	h5.norm {
		margin: 8px 0px;

		> a {
			text-decoration: underline;
		}
	}

	div.horizontal-icon-list {
		display: flex;
		justify-content: center;
		align-items: center;
		padding-bottom: 20px;
		padding-top: 5px;

		> a {
			display: flex;
			flex-flow: column;
			align-items: center;
			gap: 5px;
			margin: 0 10px;
			text-align: center;
		}
	}

	a {
		transition: opacity 150ms ease-in;

		&:hover {
			opacity: 0.5;
		}
	}
</style>
