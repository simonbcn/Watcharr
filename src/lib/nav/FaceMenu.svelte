<script lang="ts">
	import { store } from "@/store.svelte";
	import Menu, { type MenuConfig } from "../Menu.svelte";
	import { userHasPermission } from "../util/helpers";
	import { UserPermission, UserType } from "@/types";
	import ProxyUserLogoutModal from "../logout/ProxyUserLogoutModal.svelte";
	import { goto } from "$app/navigation";
	import { clearWatcharrData } from "../logout";
	import AboutModal from "./AboutModal.svelte";
	import { resolve } from "$app/paths";

	interface Props extends Pick<MenuConfig, "trackEl" | "offsetPosForScroll"> {}

	let { trackEl, offsetPosForScroll }: Props = $props();

	let user = $derived(store.userInfo);
	let proxyUserLogoutShown = $state(false);
	let aboutModalOpen = $state(false);

	function logout() {
		if (user?.type === UserType.Proxy) {
			// Proxy users logout flow is different.
			proxyUserLogoutShown = true;
			return;
		}
		clearWatcharrData();
		goto(resolve("/login"));
	}

	function profile() {
		goto(resolve("/profile"));
	}

	function settings() {
		goto(resolve("/settings"));
	}

	function serverSettings() {
		goto(resolve("/server"));
	}

	function requestManagement() {
		goto(resolve("/arr_requests"));
	}

	function closeAbout() {
		aboutModalOpen = false;
	}
</script>

<Menu width="150px" {trackEl} {offsetPosForScroll}>
	{#if user?.username}
		<h5 title={user.username}>Hi {user.username}!</h5>
	{/if}
	<button class="plain" onclick={() => profile()}>Profile</button>
	<button class="plain" onclick={() => settings()}>Settings</button>
	{#if user && userHasPermission(user.permissions, UserPermission.PERM_ADMIN)}
		<button class="plain" onclick={() => serverSettings()}>Server</button>
		{#if store.serverFeatures?.sonarr || store.serverFeatures?.radarr}
			<!-- At least one (sonarr/radarr) should be enabled for requests menu item to display. -->
			<button class="plain" onclick={() => requestManagement()}>
				Requests
			</button>
		{/if}
	{/if}
	<button class="plain logout" onclick={() => logout()}>Logout</button>
	{#if proxyUserLogoutShown}
		<ProxyUserLogoutModal onClose={() => (proxyUserLogoutShown = false)} />
	{/if}
	<span class="menu-note">
		<button
			class="menu-footer"
			onclick={() => {
				aboutModalOpen = !aboutModalOpen;
			}}
		>
			about
		</button>
		|
		<a
			class="menu-footer"
			href="https://github.com/sbondCo/Watcharr/releases"
			target="_blank"
		>
			v{__WATCHARR_VERSION__}
		</a>
	</span>
</Menu>

{#if aboutModalOpen}
	<AboutModal onClose={closeAbout} />
{/if}

<style lang="scss">
	button.plain.logout {
		&:hover {
			color: white;
			background-color: $error;
		}
	}
</style>
