<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError, setUnauthorizedHandler } from './lib/api'
  import type { Branding, Me } from './lib/types'
  import Dashboard from './components/Dashboard.svelte'
  import TemplateManager from './components/TemplateManager.svelte'
  import BrandingSettings from './components/BrandingSettings.svelte'
  import SystemSettings from './components/SystemSettings.svelte'
  import UserAdmin from './components/UserAdmin.svelte'
  import PrintPage from './components/PrintPage.svelte'
  import ConnectorPage from './components/ConnectorPage.svelte'
  import NotificationPage from './components/NotificationPage.svelte'
  import AuditPage from './components/AuditPage.svelte'
  import ToastHost from './components/ToastHost.svelte'
  import {
    Button,
    Content,
    Header,
    HeaderGlobalAction,
    HeaderUtilities,
    InlineNotification,
    PasswordInput,
    SideNav,
    SideNavItems,
    SideNavLink,
    TextInput,
    Theme,
  } from 'carbon-components-svelte'
  import DashboardIcon from 'carbon-icons-svelte/lib/Dashboard.svelte'
  import CatalogIcon from 'carbon-icons-svelte/lib/Catalog.svelte'
  import PrinterIcon from 'carbon-icons-svelte/lib/Printer.svelte'
  import DataBaseIcon from 'carbon-icons-svelte/lib/DataBase.svelte'
  import NotificationIcon from 'carbon-icons-svelte/lib/Notification.svelte'
  import UserMultipleIcon from 'carbon-icons-svelte/lib/UserMultiple.svelte'
  import ColorPaletteIcon from 'carbon-icons-svelte/lib/ColorPalette.svelte'
  import DocumentSecurityIcon from 'carbon-icons-svelte/lib/DocumentSecurity.svelte'
  import SettingsIcon from 'carbon-icons-svelte/lib/Settings.svelte'
  import LogoutIcon from 'carbon-icons-svelte/lib/Logout.svelte'
  import ChevronLeftIcon from 'carbon-icons-svelte/lib/ChevronLeft.svelte'
  import ChevronRightIcon from 'carbon-icons-svelte/lib/ChevronRight.svelte'
  import ArrowUpIcon from 'carbon-icons-svelte/lib/ArrowUp.svelte'

  type Route = { name: string; id?: string }

  function parseRoute(): Route {
    const p = window.location.pathname.replace(/\/+$/, '') || '/'
    if (p.startsWith('/designer/')) return { name: 'designer', id: decodeURIComponent(p.slice('/designer/'.length)) }
    if (p === '/templates') return { name: 'templates' }
    if (p === '/print') return { name: 'print' }
    if (p === '/connectors') return { name: 'connectors' }
    if (p === '/notifications') return { name: 'notifications' }
    if (p === '/settings') return { name: 'settings' }
    if (p === '/branding') return { name: 'branding' }
    if (p === '/users') return { name: 'users' }
    if (p === '/audit') return { name: 'audit' }
    if (p === '/login') return { name: 'login' }
    return { name: 'overview' }
  }

  const fallbackBranding: Branding = {
    displayName: 'SLD-Network',
    legalName: 'Simple Label Designer',
    primaryColor: '#0f766e',
    accentColor: '#14b8a6',
    loginMessage: '',
    supportEmail: '',
  }

  let branding = $state<Branding>(fallbackBranding)
  let me = $state<Me | null>(null)
  let loading = $state(true)
  let route = $state<Route>(parseRoute())
  let loginUsername = $state('')
  let loginPassword = $state('')
  let loginBusy = $state(false)
  let loginError = $state('')
  let DesignerPage = $state<any>(null)
  let designerLoading = $state(false)
  let isSideNavOpen = $state(false)
  let showBackToTop = $state(false)
  function initialNavRail(): boolean {
    if (typeof window === 'undefined') return false
    try {
      return window.localStorage.getItem('sld-nav-rail') === '1'
    } catch {
      return false
    }
  }

  let navRail = $state(initialNavRail())
  let viewportWidth = $state(typeof window === 'undefined' ? 0 : window.innerWidth)
  const navRailActive = $derived(navRail && viewportWidth >= 1056)
  const RailIcon = $derived(navRail ? ChevronRightIcon : ChevronLeftIcon)
  let lastSessionRefresh = 0
  let sessionRefreshBusy = false

  const pageTitle = $derived.by(() => {
    switch (route.name) {
      case 'templates': return 'Templates'
      case 'print': return 'Print'
      case 'connectors': return 'Connectors'
      case 'notifications': return 'Notifications'
      case 'designer': return 'Designer'
      case 'settings': return 'Settings'
      case 'branding': return 'Branding'
      case 'users': return 'Users & roles'
      case 'audit': return 'Audit'
      default: return 'Overview'
    }
  })

  const initials = $derived.by(() => {
    const name = me?.user.displayName || me?.user.username || '?'
    return name.split(/\s+/).map((p) => p[0]).join('').slice(0, 2).toUpperCase()
  })

  function can(permission: string) {
    return me?.permissions.includes(permission) ?? false
  }

  function navigate(path: string) {
    if (window.location.pathname !== path) history.pushState({}, '', path)
    route = parseRoute()
  }

  function toggleNavRail() {
    navRail = !navRail
    try {
      localStorage.setItem('sld-nav-rail', navRail ? '1' : '0')
    } catch {
      // Ignore private-mode storage errors; the toggle still works for this page.
    }
  }

  async function refreshBranding() {
    try {
      branding = await api.getBranding()
    } catch {
      branding = fallbackBranding
    }
  }

  async function boot() {
    await refreshBranding()
    try {
      me = await api.me()
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 401) {
        loginError = String(err)
      }
      me = null
    }
    if (!me && route.name !== 'login') {
      history.replaceState({}, '', '/login')
      route = parseRoute()
    }
    if (me && route.name === 'login') navigate('/')
    loading = false
  }

  async function doLogin(event: SubmitEvent) {
    event.preventDefault()
    loginBusy = true
    loginError = ''
    try {
      me = await api.login(loginUsername.trim(), loginPassword)
      loginPassword = ''
      lastSessionRefresh = Date.now()
      navigate('/')
    } catch (err) {
      loginError = err instanceof ApiError ? err.message : String(err)
    } finally {
      loginBusy = false
    }
  }

  function handleSessionExpired() {
    if (!me) return
    me = null
    loginError = 'Your session expired. Sign in again.'
    navigate('/login')
  }

  async function noteActivity() {
    if (!me || sessionRefreshBusy) return
    const now = Date.now()
    if (now - lastSessionRefresh < 60_000) return
    lastSessionRefresh = now
    sessionRefreshBusy = true
    try {
      await api.refreshSession()
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) handleSessionExpired()
    } finally {
      sessionRefreshBusy = false
    }
  }

  async function doLogout() {
    try {
      await api.logout()
    } catch {
      // The local session is still cleared below.
    }
    me = null
    lastSessionRefresh = 0
    navigate('/login')
  }

  function navLink(event: MouseEvent, path: string) {
    event.preventDefault()
    navigate(path)
  }

  onMount(() => {
    setUnauthorizedHandler(handleSessionExpired)
    const onResize = () => { viewportWidth = window.innerWidth }
    onResize()
    boot()
    const onPop = () => (route = parseRoute())
    const onActivity = () => { void noteActivity() }
    const onScroll = () => { showBackToTop = window.scrollY > 240 }
    onScroll()
    window.addEventListener('popstate', onPop)
    window.addEventListener('scroll', onScroll, { passive: true })
    window.addEventListener('pointerdown', onActivity, { capture: true, passive: true })
    window.addEventListener('keydown', onActivity, { capture: true })
    window.addEventListener('wheel', onActivity, { capture: true, passive: true })
    window.addEventListener('touchstart', onActivity, { capture: true, passive: true })
    window.addEventListener('mousemove', onActivity, { capture: true, passive: true })
    window.addEventListener('resize', onResize)
    return () => {
      setUnauthorizedHandler(null)
      window.removeEventListener('popstate', onPop)
      window.removeEventListener('scroll', onScroll)
      window.removeEventListener('pointerdown', onActivity, { capture: true })
      window.removeEventListener('keydown', onActivity, { capture: true })
      window.removeEventListener('wheel', onActivity, { capture: true })
      window.removeEventListener('touchstart', onActivity, { capture: true })
      window.removeEventListener('mousemove', onActivity, { capture: true })
      window.removeEventListener('resize', onResize)
    }
  })

  $effect(() => {
    if (route.name === 'designer' && route.id && can('template.write') && !DesignerPage && !designerLoading) {
      designerLoading = true
      import('./components/DesignerPage.svelte')
        .then((module) => { DesignerPage = module.default })
        .catch((err) => { loginError = String(err) })
        .finally(() => { designerLoading = false })
    }
  })

  $effect(() => {
    document.title = `SLD Network | ${branding.legalName || branding.displayName}`
    if (branding.faviconUrl) {
      document.querySelector("link[rel='icon']")?.setAttribute('href', branding.faviconUrl)
    }
  })
</script>

<Theme theme="g10">
{#if loading}
  <div class="login-shell">
    <div class="login-brand">
      <div class="brand-mark">
        {#if branding.logoUrl}<img class="brand-logo" src={branding.logoUrl} alt="" />{/if}
        <span>{branding.displayName}</span>
      </div>
      <div>
        <h1>Loading workspace…</h1>
        <p>Preparing the label operations console.</p>
      </div>
      <span class="small">SLD-Network</span>
    </div>
    <div class="login-panel"><div class="login-card"><p class="muted">Connecting…</p></div></div>
  </div>
{:else if !me}
  <div class="login-shell">
    <section class="login-brand">
      <div class="brand-lockup">
        <div class="brand-mark">
          {#if branding.logoUrl}<img class="brand-logo" src={branding.logoUrl} alt="" />{/if}
          <span>{branding.displayName}</span>
        </div>
      </div>
      <div class="login-hero">
        <h1>Label operations, under control.</h1>
        <p>
          Design centrally, manage printers and agents, and keep every print job auditable across the factory.
        </p>
      </div>
      <div class="brand-footer">SIMPLE LABEL DESIGNER - NETWORK EDITION</div>
    </section>
    <section class="login-panel">
      <form class="login-card stack carbon-login" onsubmit={doLogin}>
        <div>
          <h2>Sign in</h2>
          <p class="muted">{branding.loginMessage || 'Use your local SLD-Network account.'}</p>
        </div>
        {#if loginError}
          <InlineNotification kind="error" title="Sign in failed" subtitle={loginError} lowContrast hideCloseButton />
        {/if}
        <TextInput id="login-username" labelText="Username" bind:value={loginUsername} autocomplete="username" placeholder="username" />
        <PasswordInput id="login-password" labelText="Password" bind:value={loginPassword} autocomplete="current-password" placeholder="••••••••" />
        <Button type="submit" disabled={loginBusy}>
          {loginBusy ? 'Signing in…' : 'Sign in'}
        </Button>
        <p class="login-note">
          Accounts are managed by your IT administrator.
          {#if branding.supportEmail} Support: <a href={`mailto:${branding.supportEmail}`}>{branding.supportEmail}</a>.{/if}
        </p>
      </form>
    </section>
  </div>
{:else if route.name === 'designer' && route.id}
  {#if !can('template.write')}
    <div class="panel panel-pad" style="margin:24px auto;max-width:520px">
      <h2>Template editing is not available</h2>
      <p class="muted">Your role can print and view templates but cannot open the designer.</p>
      <button class="btn primary" onclick={() => navigate('/templates')}>Back to templates</button>
    </div>
  {:else if DesignerPage}
    <DesignerPage templateId={route.id} permissions={me.permissions} user={me.user} onlogout={doLogout} onback={() => navigate('/templates')} />
  {:else}
    <div class="route-loading"><p class="muted">{loginError || 'Loading editor…'}</p></div>
  {/if}
{:else}
  <Header
    bind:isSideNavOpen
    theme="classic"
    companyName={branding.displayName}
    href="/"
  >
    <svelte:fragment slot="company">
      {#if branding.logoUrl}<img class="header-logo" src={branding.logoUrl} alt="" />{/if}
      <span>{branding.displayName}</span>
    </svelte:fragment>
    <HeaderUtilities>
      <span class="header-user">{me.user.displayName || me.user.username}</span>
      <HeaderGlobalAction icon={LogoutIcon} iconDescription="Sign out" on:click={doLogout} />
    </HeaderUtilities>
  </Header>

  <SideNav bind:isOpen={isSideNavOpen} theme="classic" rail={navRailActive}>
    <SideNavItems>
      <SideNavLink icon={DashboardIcon} href="/" text="Overview" isSelected={route.name === 'overview'} on:click={(e) => navLink(e, '/')} />
      {#if can('template.read')}
        <SideNavLink icon={CatalogIcon} href="/templates" text="Templates" isSelected={route.name === 'templates' || route.name === 'designer'} on:click={(e) => navLink(e, '/templates')} />
      {/if}
      {#if can('job.read')}
        <SideNavLink icon={PrinterIcon} href="/print" text="Print" isSelected={route.name === 'print'} on:click={(e) => navLink(e, '/print')} />
      {/if}
      {#if can('connector.read')}
        <SideNavLink icon={DataBaseIcon} href="/connectors" text="Connectors" isSelected={route.name === 'connectors'} on:click={(e) => navLink(e, '/connectors')} />
      {/if}
      {#if can('notification.read')}
        <SideNavLink icon={NotificationIcon} href="/notifications" text="Notifications" isSelected={route.name === 'notifications'} on:click={(e) => navLink(e, '/notifications')} />
      {/if}
      {#if can('user.read')}
        <SideNavLink icon={UserMultipleIcon} href="/users" text="Users & roles" isSelected={route.name === 'users'} on:click={(e) => navLink(e, '/users')} />
      {/if}
      {#if can('branding.manage')}
        <SideNavLink icon={ColorPaletteIcon} href="/branding" text="Branding" isSelected={route.name === 'branding'} on:click={(e) => navLink(e, '/branding')} />
      {/if}
      {#if can('audit.read')}
        <SideNavLink icon={DocumentSecurityIcon} href="/audit" text="Audit" isSelected={route.name === 'audit'} on:click={(e) => navLink(e, '/audit')} />
      {/if}
      {#if can('settings.read')}
        <SideNavLink icon={SettingsIcon} href="/settings" text="Settings" isSelected={route.name === 'settings'} on:click={(e) => navLink(e, '/settings')} />
      {/if}
    </SideNavItems>
    <div class="side-nav-footer">
      <button
        type="button"
        class="side-nav-rail-toggle"
        title={navRail ? 'Expand navigation' : 'Collapse navigation'}
        aria-label={navRail ? 'Expand navigation' : 'Collapse navigation'}
        onclick={toggleNavRail}
      >
        <RailIcon size={16} />
        <span class="side-nav-rail-label">{navRail ? 'Expand' : 'Collapse'}</span>
      </button>
    </div>
  </SideNav>

  <Content>
    {#if route.name === 'templates'}
      <TemplateManager permissions={me.permissions} />
    {:else if route.name === 'print'}
      <PrintPage permissions={me.permissions} currentUserId={me.user.id} />
    {:else if route.name === 'connectors'}
      <ConnectorPage permissions={me.permissions} />
    {:else if route.name === 'notifications'}
      <NotificationPage permissions={me.permissions} />
    {:else if route.name === 'users'}
      <UserAdmin currentUserId={me.user.id} permissions={me.permissions} />
    {:else if route.name === 'settings'}
      {#if can('settings.read')}
        <SystemSettings permissions={me.permissions} />
      {:else}
        <div class="panel panel-pad"><h2>No access</h2><p class="muted">Settings are managed by IT/Admin.</p></div>
      {/if}
    {:else if route.name === 'branding'}
      {#if can('branding.manage')}
        <BrandingSettings branding={branding} onupdated={refreshBranding} />
      {:else}
        <div class="panel panel-pad"><h2>No access</h2><p class="muted">Branding is managed by IT/Admin.</p></div>
      {/if}
    {:else if route.name === 'audit'}
      <AuditPage permissions={me.permissions} />
    {:else}
      <Dashboard branding={branding} me={me} onnavigate={navigate} />
    {/if}
  </Content>
  <ToastHost />
  {#if showBackToTop}
    <button
      type="button"
      class="back-to-top"
      title="Back to top"
      aria-label="Back to top"
      onclick={() => window.scrollTo({ top: 0, behavior: 'smooth' })}
    >
      <ArrowUpIcon size={20} />
    </button>
  {/if}
{/if}
</Theme>
