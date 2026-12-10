<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page -->
  <div
    v-else
    id="home"
    data-testid="default-home"
    class="gateway-home"
    :class="{ 'dark-theme': isDark }"
  >
    <div class="hero-artwork" aria-hidden="true">
      <img :src="heroBackground" alt="" fetchpriority="high" decoding="async" />
    </div>
    <div class="hero-wash" aria-hidden="true"></div>
    <div class="hero-sparkles" aria-hidden="true">
      <span v-for="sparkle in 6" :key="sparkle" class="hero-sparkle"></span>
      <span class="hero-shooting-star"></span>
    </div>

    <header class="gateway-header">
      <nav class="gateway-nav" aria-label="DomiAPI">
        <a href="#home" class="brand-link" @click="mobileMenuOpen = false">
          <img :src="domiLogo" alt="" class="brand-mark" />
          <span class="brand-name">Domi<span>API</span></span>
        </a>

        <div id="landing-navigation" class="main-navigation" :class="{ 'is-open': mobileMenuOpen }">
          <a href="#home" class="nav-link is-active" aria-current="page" @click="mobileMenuOpen = false">
            <Icon name="home" size="sm" />
            {{ t('home.cloud.navHome') }}
          </a>
          <router-link
            v-if="modelPlazaEnabled"
            :to="modelPlazaPath"
            class="nav-link"
            @click="mobileMenuOpen = false"
          >
            {{ t('nav.modelPlaza') }}
          </router-link>
          <button v-else type="button" class="nav-link unavailable-link" :title="t('home.cloud.comingSoon')" disabled>
            {{ t('nav.modelPlaza') }}
          </button>
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="nav-link" @click="mobileMenuOpen = false">
            {{ t('home.cloud.apiDocs') }}
            <Icon name="externalLink" size="xs" />
          </a>
          <button v-else type="button" class="nav-link unavailable-link" :title="t('home.cloud.comingSoon')" disabled>
            {{ t('home.cloud.apiDocs') }}
          </button>
          <a href="#advantages" class="nav-link" @click="mobileMenuOpen = false">
            {{ t('home.cloud.navAdvantages') }}
          </a>
        </div>

        <div class="gateway-nav-actions">
          <LocaleSwitcher />
          <button
            class="gateway-theme-button"
            type="button"
            :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="login-button" :class="{ 'is-dashboard': isAuthenticated }">
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
          <router-link v-if="registrationEnabled && !isAuthenticated" to="/register" class="register-button">
            {{ t('home.cloud.register') }}
          </router-link>
          <button
            type="button"
            class="mobile-menu-button"
            aria-controls="landing-navigation"
            :aria-expanded="mobileMenuOpen"
            :aria-label="t('home.cloud.toggleMenu')"
            @click="mobileMenuOpen = !mobileMenuOpen"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
              <path v-if="mobileMenuOpen" d="m6 6 12 12M6 18 18 6" stroke-linecap="round" />
              <path v-else d="M4 6h16M4 12h16M4 18h16" stroke-linecap="round" />
            </svg>
          </button>
        </div>
      </nav>
    </header>

    <main class="gateway-main">
      <section class="gateway-hero" aria-label="DomiAPI">
        <div class="hero-copy">
          <p class="hero-brand">
            DomiAPI
            <svg class="brand-swoosh" viewBox="0 0 230 110" fill="none" aria-hidden="true">
              <path d="M36 21C93 0 174 8 190 38C210 73 133 99 77 101" />
              <path class="swoosh-star" d="M193 35L198 47L211 51L198 55L193 68L189 55L176 51L189 47Z" />
              <circle cx="24" cy="27" r="3" />
              <circle cx="11" cy="37" r="2" />
            </svg>
          </p>
          <h1>
            <span class="headline-first">{{ t('home.cloud.headlineStart') }}</span>
            <span class="hero-headline-tail">
              {{ t('home.cloud.headlineLead') }} <em>AI</em> {{ t('home.cloud.headlineEnd') }}
            </span>
          </h1>
          <p class="hero-description">{{ t('home.cloud.description') }}</p>
          <div class="hero-actions">
            <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="primary-action">
              <DomiFeatureIcon name="rocket" />
              {{ isAuthenticated ? t('home.goToDashboard') : t('home.cloud.startConnecting') }}
              <Icon name="chevronRight" size="sm" />
            </router-link>
            <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="secondary-action">
              <Icon name="book" size="md" />
              {{ t('home.cloud.docsButton') }}
            </a>
            <button v-else type="button" class="secondary-action" :title="t('home.cloud.comingSoon')" disabled>
              <Icon name="book" size="md" />
              {{ t('home.cloud.docsButton') }}
            </button>
          </div>
        </div>
        <div class="hero-note" aria-hidden="true">
          <span>{{ t('home.cloud.noteLine1') }}<br />{{ t('home.cloud.noteLine2') }}</span>
          <svg viewBox="0 0 32 32" fill="none"><path d="M16 27S3 19 3 10c0-7 10-9 13-2 3-7 13-5 13 2 0 9-13 17-13 17Z" stroke="currentColor" stroke-width="2.2" stroke-linejoin="round" /></svg>
        </div>
      </section>

      <section id="services" class="service-strip" :aria-label="t('home.cloud.servicesLabel')">
        <article v-for="item in serviceBenefits" :key="item.key" class="service-item">
          <DomiFeatureIcon :name="item.icon" class="service-icon" />
          <div>
            <h2>{{ t('home.cloud.benefits.' + item.key + '.title') }}</h2>
            <p>{{ t('home.cloud.benefits.' + item.key + '.description') }}</p>
          </div>
        </article>
      </section>

      <section id="advantages" class="advantages-section" aria-labelledby="advantages-title">
        <div class="section-heading">
          <div class="section-ornament" aria-hidden="true">
            <span></span>
            <svg viewBox="0 0 40 30" fill="none"><path d="M14 14a9 9 0 0 1 18-2 7 7 0 0 1 0 14H11a8 8 0 0 1 0-16" stroke="currentColor" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round" /><path d="M21 16v5h6" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" /></svg>
            <span></span>
          </div>
          <h2 id="advantages-title">{{ t('home.cloud.whyTitle') }} <span>DomiAPI</span></h2>
        </div>
        <div class="advantages-layout">
          <div class="advantage-cards">
            <article v-for="(item, index) in platformAdvantages" :key="item.key" class="advantage-card" :style="{ '--card-index': index }">
              <DomiFeatureIcon :name="item.icon" class="advantage-icon" />
              <div>
                <h3>{{ t('home.cloud.advantages.' + item.key + '.title') }}</h3>
                <p>{{ t('home.cloud.advantages.' + item.key + '.description') }}</p>
              </div>
            </article>
          </div>
          <p class="handwritten-note">
            {{ t('home.cloud.sloganLine1') }}<br />
            {{ t('home.cloud.sloganLine2') }}
            <svg viewBox="0 0 230 24" fill="none" aria-hidden="true"><path d="M5 20C76-1 158 0 225 6" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
          </p>
        </div>
      </section>
    </main>

    <div class="page-clouds" aria-hidden="true"><span></span><span></span></div>
    <footer class="gateway-footer">
      <span>&copy; {{ currentYear }} DomiAPI</span>
      <span class="footer-divider"></span>
      <span>{{ t('home.cloud.footerTagline') }}</span>
    </footer>
  </div>
</template>
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import DomiFeatureIcon from '@/components/common/DomiFeatureIcon.vue'
import domiLogo from '@/assets/domi-logo.svg'
import heroBackground from '@/assets/home-cloud-hero.png'
import { resolveDisplaySiteName } from '@/utils/brand'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()
const mobileMenuOpen = ref(false)
const serviceBenefits = [
  { key: 'speed', icon: 'bolt' },
  { key: 'value', icon: 'coins' },
  { key: 'models', icon: 'models' },
  { key: 'security', icon: 'shield' },
  { key: 'support', icon: 'headset' },
] as const
const platformAdvantages = [
  { key: 'billing', icon: 'chart' },
  { key: 'global', icon: 'rocket' },
  { key: 'simple', icon: 'puzzle' },
  { key: 'reliable', icon: 'heart' },
] as const
const authStore = useAuthStore()
const appStore = useAppStore()

const siteName = computed(() =>
  resolveDisplaySiteName(appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API'),
)
const siteLogo = computed(() =>
  sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', {
    allowRelative: true,
    allowDataUrl: true,
  }),
)
const siteSubtitle = computed(() =>
  appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform',
)
const docUrl = computed(() =>
  sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''),
)
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

const isDark = ref(document.documentElement.classList.contains('dark'))
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const modelPlazaPath = computed(() =>
  !isAuthenticated.value && modelPlazaRequiresAuth.value
    ? { path: '/login', query: { redirect: '/model-plaza' } }
    : { path: '/model-plaza' },
)
const registrationEnabled = computed(() =>
  appStore.cachedPublicSettings?.registration_enabled === true && !appStore.backendModeEnabled,
)
const dashboardPath = computed(() => authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
const currentYear = computed(() => new Date().getFullYear())

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

onMounted(() => {
  const savedTheme = localStorage.getItem('theme')
  isDark.value = savedTheme === 'dark'
    || (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', isDark.value)

  authStore.checkAuth()
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.gateway-home {
  --ink: #132e76;
  --muted-ink: #5d75ad;
  --blue: #2b6aff;
  position: relative;
  min-height: 100svh;
  overflow: hidden;
  isolation: isolate;
  background:
    radial-gradient(ellipse at 30% 83%, #e9eaff88, transparent 50%),
    linear-gradient(180deg, #d3e9ff, #f4f6ff 65%, #f1f3ff);
  color: var(--ink);
  font-family: "Inter", "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
}
.hero-artwork, .hero-wash, .hero-sparkles {
  position: absolute;
  inset: 0 0 auto;
  height: max(580px, 42vw);
  pointer-events: none;
}
.hero-artwork { z-index: -3; }
.hero-artwork img {
  display: block;
  width: 100%;
  height: auto;
  mask-image: linear-gradient(#000 83%, transparent);
  animation: sky-drift 18s ease-in-out infinite alternate;
}
.hero-wash {
  z-index: -2;
  background: linear-gradient(90deg, #f6f8ffcf, #f1f6ff63 29%, #edf5ff12 44%, transparent 52%);
}
.hero-sparkles { z-index: -1; overflow: hidden; }
.gateway-header {
  position: relative;
  z-index: 10;
  padding: 13px clamp(24px, 3.8vw, 76px);
}
.gateway-nav {
  display: flex;
  max-width: 1440px;
  min-height: 62px;
  align-items: center;
  justify-content: space-between;
  gap: 28px;
  margin: 0 auto;
}
.brand-link {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 7px;
  text-decoration: none;
}
.brand-mark {
  width: 69px;
  height: 63px;
  filter: drop-shadow(0 4px 9px #50bcf524);
  transition: transform .3s ease;
}
.brand-link:hover .brand-mark { transform: translateY(-3px) rotate(-5deg); }
.brand-name {
  color: #123379;
  font-family: "Avenir Next", "Segoe UI Variable", "Segoe UI", sans-serif;
  font-size: clamp(28px, 2.25vw, 38px);
  font-weight: 700;
  line-height: 1;
  letter-spacing: -1.6px;
}
.brand-name > span { color: #1849a4; font-weight: 650; }
.main-navigation {
  display: flex;
  align-items: center;
  gap: clamp(18px, 2.25vw, 38px);
  margin-right: auto;
  margin-left: clamp(10px, 2vw, 36px);
}
.nav-link {
  position: relative;
  display: inline-flex;
  min-height: 44px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--ink);
  font-size: 14px;
  font-weight: 650;
  text-decoration: none;
  white-space: nowrap;
  transition: color .2s ease;
}
.nav-link:not(:disabled):hover, .nav-link.is-active { color: var(--blue); }
.nav-link.is-active::after {
  position: absolute;
  right: -10px;
  bottom: 0;
  left: -10px;
  height: 2px;
  border-radius: 2px;
  background: var(--blue);
  content: "";
}
.unavailable-link { cursor: not-allowed; color: #506b9d; }
.gateway-nav-actions { display: flex; align-items: center; gap: 14px; }
.gateway-theme-button, .mobile-menu-button {
  display: grid;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  place-items: center;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--ink);
  transition: background .2s, transform .2s;
}
.gateway-theme-button:hover { background: #ffffff70; transform: rotate(12deg); }
.login-button, .register-button {
  display: inline-flex;
  min-width: 77px;
  height: 39px;
  align-items: center;
  justify-content: center;
  padding: 0 19px;
  border: 1px solid #7f9ee1;
  border-radius: 24px;
  background: #ffffffd9;
  color: #17377e;
  font-size: 14px;
  font-weight: 650;
  text-decoration: none;
  white-space: nowrap;
  transition: transform .2s, box-shadow .2s, background .2s;
}
.register-button, .login-button.is-dashboard {
  border-color: transparent;
  background: #306eff;
  color: white;
  box-shadow: 0 5px 15px #3679ff1f;
}
.login-button:hover, .register-button:hover { transform: translateY(-2px); box-shadow: 0 6px 18px #3269db24; }
.mobile-menu-button { display: none; }
.mobile-menu-button svg { width: 22px; height: 22px; }
.gateway-main { position: relative; z-index: 1; width: min(1440px, 92.4%); margin: 0 auto; }
.gateway-hero {
  position: relative;
  display: flex;
  min-height: clamp(395px, 31vw, 530px);
  align-items: flex-start;
  padding: clamp(35px, 3.7vw, 62px) 12px 50px;
}
.hero-copy { width: 43%; max-width: 680px; animation: copy-arrive .7s ease both; }
.hero-brand {
  position: relative;
  display: inline-block;
  margin: 0 0 22px;
  color: #0d2c76;
  font-family: "Avenir Next", "Segoe UI", sans-serif;
  font-size: clamp(58px, 4.8vw, 84px);
  font-style: italic;
  font-weight: 750;
  line-height: 1.15;
  letter-spacing: -.055em;
}
.brand-swoosh {
  position: absolute;
  z-index: -1;
  top: -25px;
  right: -101px;
  width: 183px;
  height: 99px;
  overflow: visible;
  color: #65aafa;
  transform: rotate(-6deg);
}
.brand-swoosh > path:first-child { stroke: currentColor; stroke-width: 2; stroke-linecap: round; }
.brand-swoosh .swoosh-star, .brand-swoosh circle { fill: currentColor; }
.gateway-hero h1 {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  column-gap: .14em;
  margin: 0;
  color: var(--ink);
  font-size: clamp(28px, 2.45vw, 41px);
  font-weight: 800;
  line-height: 1.65;
  letter-spacing: -.045em;
}
.headline-first { white-space: nowrap; }
.hero-headline-tail { position: relative; display: inline-block; white-space: nowrap; }
.hero-headline-tail::after {
  position: absolute;
  right: 2px;
  bottom: -6px;
  left: 10%;
  height: 13px;
  border-top: 3px solid #64a6fa;
  border-radius: 70% 60% 0 0;
  content: "";
  transform: rotate(-4deg);
}
.hero-headline-tail em {
  display: inline-block;
  padding: 0 .04em;
  background: linear-gradient(120deg, #648aff, #7775ff 45%, #43b9ff);
  background-clip: text;
  color: transparent;
  font-style: italic;
  font-weight: 850;
  letter-spacing: 0;
}
.hero-description {
  max-width: 97%;
  margin: 27px 0 0;
  color: #3c5897;
  font-size: clamp(14px, 1.05vw, 17px);
  line-height: 1.95;
}
.hero-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 17px; margin-top: 28px; }
.primary-action, .secondary-action {
  display: inline-flex;
  min-height: 48px;
  align-items: center;
  justify-content: center;
  gap: 9px;
  padding: 0 25px;
  border: 1px solid #8ea5e4;
  border-radius: 30px;
  background: #ffffff70;
  color: #14357f;
  font-size: 15px;
  font-weight: 650;
  text-decoration: none;
  white-space: nowrap;
  transition: transform .2s ease, box-shadow .2s ease, background .2s ease;
}
.primary-action {
  border-color: #3274ff;
  background: linear-gradient(120deg, #2b6aff, #3c7bff);
  color: white;
  box-shadow: 0 8px 24px #4f83ff26, inset 0 1px 0 #ffffff40;
}
.primary-action > svg:first-child { width: 23px; height: 23px; filter: brightness(0) invert(1); }
.primary-action:hover { transform: translateY(-3px); box-shadow: 0 12px 28px #3977ff3b; }
.secondary-action:not(:disabled):hover { background: #fff; transform: translateY(-3px); }
.secondary-action:disabled { cursor: not-allowed; }
.hero-note {
  position: absolute;
  top: -7px;
  right: calc(.8% - 85px);
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 12px 20px;
  border: 1px solid #ffffff86;
  border-radius: 14px 14px 14px 3px;
  background: #f0f7ff42;
  color: #245bb7;
  font-family: "KaiTi", "STKaiti", cursive;
  font-size: clamp(17px, 1.35vw, 23px);
  font-weight: 600;
  line-height: 1.5;
  letter-spacing: .06em;
  transform: rotate(-7deg);
  animation: note-float 6s ease-in-out infinite;
}
.hero-note svg { width: 26px; height: 26px; }
.service-strip {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  padding: 28px 16px;
  border: 1px solid #ffffffed;
  border-radius: 22px;
  background: #ffffffdb;
  box-shadow: 0 12px 36px #7798d80a;
  backdrop-filter: blur(16px);
  scroll-margin-top: 20px;
}
.service-item { position: relative; display: flex; min-width: 0; align-items: center; gap: 15px; padding: 0 22px; }
.service-item + .service-item::before {
  position: absolute;
  top: 3px;
  bottom: 3px;
  left: 0;
  width: 1px;
  background: #e1e7ff;
  content: "";
}
.service-icon { width: 42px; height: 42px; flex-shrink: 0; filter: drop-shadow(0 3px 2px #6573bc0c); }
.service-item h2 { margin: 0 0 5px; color: var(--ink); font-size: clamp(15px, 1.12vw, 19px); font-weight: 650; line-height: 1.4; }
.service-item p { margin: 0; color: #788cc1; font-size: clamp(11px, .87vw, 14px); line-height: 1.6; }
.advantages-section { position: relative; padding: 29px 0 39px; scroll-margin-top: 24px; }
.section-heading { text-align: center; }
.section-ornament { display: flex; width: min(340px, 70%); align-items: center; justify-content: center; gap: 12px; margin: 0 auto 10px; color: #347dff; }
.section-ornament svg { width: 29px; height: 25px; flex-shrink: 0; }
.section-ornament span { height: 1px; flex: 1; background: linear-gradient(90deg, #91a9fa55, #83a4ff); }
.section-ornament span:last-child { transform: rotate(180deg); }
.section-heading h2 { margin: 0; color: var(--ink); font-size: clamp(26px, 2vw, 34px); font-weight: 750; letter-spacing: -.025em; line-height: 1.5; }
.section-heading h2 > span { letter-spacing: -.035em; }
.advantages-layout { display: flex; align-items: center; gap: 4%; margin-top: 24px; }
.advantage-cards { display: grid; flex: 1; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 18px; }
.advantage-card {
  display: flex;
  min-width: 0;
  min-height: 104px;
  align-items: center;
  gap: 14px;
  padding: 22px;
  border: 1px solid #ffffffeb;
  border-radius: 20px;
  background: #ffffffd6;
  box-shadow: 0 8px 28px #8e9fd009;
  animation: copy-arrive .7s ease both;
  animation-delay: calc(.1s * var(--card-index) + .2s);
  transition: transform .3s ease, background .3s ease, box-shadow .3s ease;
}
.advantage-card:hover { transform: translateY(-6px); background: #ffffff; box-shadow: 0 14px 30px #587ae215; }
.advantage-icon { width: 38px; height: 38px; flex-shrink: 0; transition: transform .3s ease; }
.advantage-card:hover .advantage-icon { transform: rotate(-7deg) scale(1.08); }
.advantage-card h3 { margin: 0 0 6px; color: var(--ink); font-size: clamp(15px, 1.1vw, 18px); font-weight: 700; white-space: nowrap; }
.advantage-card p { margin: 0; color: #7a8dbd; font-size: clamp(11px, .85vw, 14px); line-height: 1.7; }
.handwritten-note {
  position: relative;
  width: 17%;
  flex-shrink: 0;
  margin: 0 0 3px;
  color: #2166d6;
  font-family: "KaiTi", "STKaiti", "Comic Sans MS", cursive;
  font-size: clamp(18px, 1.6vw, 27px);
  line-height: 1.8;
  letter-spacing: .07em;
  transform: rotate(-8deg);
}
.handwritten-note::before { position: absolute; top: -10px; right: 8px; width: 22px; height: 20px; background: linear-gradient(110deg, transparent 39%, #498aff 40% 49%, transparent 50%); content: ""; transform: rotate(12deg); }
.handwritten-note svg { position: absolute; right: 0; bottom: -16px; width: 100%; height: 22px; color: #77abff; }
.page-clouds { position: absolute; z-index: -1; right: 0; bottom: 0; left: 0; height: 210px; overflow: hidden; pointer-events: none; }
.page-clouds span { position: absolute; bottom: -140px; width: 340px; height: 220px; border-radius: 50%; background: #ffffffb8; box-shadow: -70px -30px 0 0 #ffffffb8, 80px -30px 0 10px #ffffffb8, 130px 15px 0 15px #ffffffb8; }
.page-clouds span:first-child { left: -200px; transform: rotate(15deg); }
.page-clouds span:last-child { right: -155px; transform: rotate(-18deg); }
.gateway-footer { position: relative; display: flex; align-items: center; justify-content: center; gap: 12px; padding: 16px 20px 22px; color: #889dc6; font-size: 11px; line-height: 1.7; }
.footer-divider { width: 1px; height: 10px; background: #b5c8ec; }
.hero-sparkle { position: absolute; top: 18%; left: 55%; width: 6px; height: 6px; background: #fff; box-shadow: 0 0 12px 3px #ffffff80; clip-path: polygon(50% 0, 60% 38%, 100% 50%, 60% 62%, 50% 100%, 40% 62%, 0 50%, 40% 38%); animation: sparkle 4s ease-in-out infinite; }
.hero-sparkle:nth-child(2) { top: 35%; left: 88%; width: 11px; height: 11px; animation-delay: -1.5s; }
.hero-sparkle:nth-child(3) { top: 10%; left: 75%; animation-delay: -.8s; }
.hero-sparkle:nth-child(4) { top: 51%; left: 49%; animation-delay: -2.6s; }
.hero-sparkle:nth-child(5) { top: 29%; left: 30%; width: 4px; height: 4px; animation-delay: -1.8s; }
.hero-sparkle:nth-child(6) { top: 6%; left: 93%; width: 8px; height: 8px; animation-delay: -3.2s; }
.hero-shooting-star { position: absolute; top: 7%; left: 62%; width: 140px; height: 1px; opacity: 0; background: linear-gradient(90deg, transparent, #fff); box-shadow: 1px 0 3px #fff; transform: rotate(-18deg); animation: shooting-star 11s ease-in-out infinite; }
.gateway-home :is(a, button):focus-visible { outline: 3px solid #4789ff; outline-offset: 5px; }
.dark-theme { --ink: #d6e6ff; --muted-ink: #a1b8dc; --blue: #97bdff; background: linear-gradient(#25466b, #182c4b 68%, #1d2c4c); }
.dark-theme .hero-artwork { opacity: .7; }
.dark-theme .hero-wash { background: linear-gradient(90deg, #192d4bce, #1c355957 35%, transparent 57%); }
.dark-theme .brand-name, .dark-theme .brand-name > span, .dark-theme .hero-brand { color: #e0ecff; }
.dark-theme .hero-description, .dark-theme .unavailable-link { color: #c2d5f4; }
.dark-theme .service-strip, .dark-theme .advantage-card { border-color: #95b7ee24; background: #243b5ee8; box-shadow: none; }
.dark-theme .service-item + .service-item::before { background: #92b3ed33; }
.dark-theme .service-item p, .dark-theme .advantage-card p { color: #b1c6ea; }
.dark-theme .advantage-card:hover { background: #2e486c; }
.dark-theme .secondary-action { border-color: #99b3df; background: #243e62ab; color: #e0ecff; }
.dark-theme .secondary-action:not(:disabled):hover { background: #37577c; }
.dark-theme .hero-note { border-color: #d5e9ff60; background: #cce0ffb3; color: #15478e; }
.dark-theme .handwritten-note { color: #8fb7ff; }
.dark-theme .page-clouds { opacity: .07; }
.dark-theme .gateway-theme-button { color: #e4eeff; }
.dark-theme .gateway-footer { color: #97afd7; }
.dark-theme .gateway-nav-actions :deep(button > span) { color: #d6e6ff; }
@keyframes sky-drift { from { transform: scale(1); } to { transform: scale(1.012) translateY(-2px); } }
@keyframes sparkle { 0%, 100% { opacity: .25; transform: scale(.65); } 45% { opacity: 1; transform: scale(1.15); } }
@keyframes shooting-star { 0%, 75%, 100% { opacity: 0; transform: translate(0, 0) rotate(-18deg); } 78% { opacity: .8; } 85% { opacity: 0; transform: translate(200px, -65px) rotate(-18deg); } }
@keyframes note-float { 0%, 100% { transform: rotate(-7deg) translateY(0); } 50% { transform: rotate(-5deg) translateY(-5px); } }
@keyframes copy-arrive { from { opacity: 0; transform: translateY(14px); } to { opacity: 1; transform: translateY(0); } }

@media (min-width: 1800px) {
  .hero-artwork img { max-height: 800px; object-fit: cover; object-position: center top; }
  .gateway-hero { min-height: 565px; }
}
@media (max-width: 1200px) {
  .gateway-nav { gap: 18px; }
  .brand-mark { width: 58px; height: 56px; }
  .brand-name { font-size: 29px; }
  .main-navigation { gap: 22px; margin-left: 12px; }
  .gateway-nav-actions { gap: 8px; }
  .gateway-hero { padding-top: 28px; padding-bottom: 42px; }
  .hero-copy { width: 43%; }
  .hero-brand { margin-bottom: 16px; font-size: 58px; }
  .gateway-hero h1 { font-size: 29px; line-height: 1.55; }
  .hero-description { margin-top: 22px; }
  .hero-actions { gap: 12px; margin-top: 24px; }
  .primary-action, .secondary-action { min-height: 45px; padding: 0 19px; font-size: 14px; }
  .service-strip { padding: 24px 8px; }
  .service-item { gap: 10px; padding: 0 14px; }
  .service-icon { width: 34px; height: 34px; }
  .advantage-cards { gap: 13px; }
  .advantage-card { min-height: 108px; gap: 10px; padding: 17px 14px; }
  .advantage-icon { width: 31px; height: 31px; }
  .advantages-layout { gap: 3%; }
  .handwritten-note { font-size: 18px; }
}
@media (max-width: 1000px) {
  .gateway-nav { flex-wrap: wrap; gap: 8px 20px; }
  .gateway-nav-actions { margin-left: auto; }
  .main-navigation { order: 3; width: 100%; justify-content: center; gap: 40px; margin: 0; }
  .gateway-header { padding-top: 10px; padding-bottom: 0; }
  .nav-link { min-height: 40px; font-size: 13px; }
  .gateway-hero { padding-top: 25px; }
  .hero-copy { width: 44%; }
  .gateway-hero h1 { display: block; font-size: 28px; }
  .headline-first { display: block; }
  .hero-description { font-size: 13px; }
  .hero-note { top: 0; right: 0; gap: 8px; padding: 9px 13px; font-size: 15px; }
  .hero-note svg { width: 21px; }
  .service-strip { grid-template-columns: repeat(6, minmax(0, 1fr)); row-gap: 24px; }
  .service-item { grid-column: span 2; padding: 0 20px; }
  .service-item:nth-child(4) { grid-column: 2 / span 2; }
  .service-item:nth-child(4)::before { display: none; }
  .advantages-layout { flex-direction: column; gap: 24px; }
  .advantage-cards { width: 100%; gap: 15px; }
  .handwritten-note { width: auto; align-self: flex-end; margin-right: 16px; font-size: 21px; }
  .handwritten-note br { display: none; }
  .handwritten-note svg { bottom: -12px; }
}
@media (max-width: 760px) {
  .gateway-header { padding: 10px 20px; background: #f5f9ff80; backdrop-filter: blur(10px); }
  .gateway-nav { min-height: 48px; flex-wrap: nowrap; gap: 10px; }
  .brand-mark { width: 52px; height: 48px; }
  .brand-link { gap: 4px; }
  .brand-name { font-size: 26px; letter-spacing: -1px; }
  .gateway-nav-actions { gap: 8px; }
  .gateway-nav-actions :deep(button) { padding-right: 5px; padding-left: 5px; }
  .gateway-theme-button { width: 30px; height: 30px; }
  .login-button, .register-button { min-width: 65px; height: 34px; padding: 0 13px; font-size: 13px; }
  .register-button { display: none; }
  .mobile-menu-button { display: grid; width: 29px; height: 32px; }
  .main-navigation {
    position: absolute;
    top: calc(100% + 7px);
    right: 20px;
    left: 20px;
    display: none;
    width: auto;
    align-items: stretch;
    flex-direction: column;
    gap: 4px;
    padding: 12px;
    border: 1px solid #ffffffc9;
    border-radius: 18px;
    background: #f7fbfffa;
    box-shadow: 0 12px 40px #345b9e26;
  }
  .main-navigation.is-open { display: flex; }
  .nav-link { min-height: 44px; justify-content: flex-start; gap: 8px; padding: 0 14px; border-radius: 10px; font-size: 14px; }
  .nav-link.is-active { background: #e8f0ff; }
  .nav-link.is-active::after { display: none; }
  .gateway-main { width: calc(100% - 40px); }
  .gateway-hero { min-height: 725px; padding: 33px 5px 335px; }
  .hero-copy { width: min(100%, 520px); max-width: none; }
  .hero-brand { margin-bottom: 16px; font-size: 61px; }
  .brand-swoosh { top: -25px; right: -91px; width: 167px; }
  .gateway-hero h1 { display: flex; column-gap: .15em; font-size: clamp(25px, 4.9vw, 32px); line-height: 1.6; }
  .headline-first { display: inline; }
  .hero-description { max-width: 470px; margin-top: 24px; font-size: 14px; line-height: 1.9; }
  .hero-actions { gap: 13px; margin-top: 25px; }
  .primary-action, .secondary-action { min-height: 46px; padding: 0 23px; font-size: 14px; }
  .hero-note { display: none; }
  .hero-artwork { top: 340px; height: 480px; overflow: hidden; }
  .hero-artwork img { width: 100%; height: 100%; object-fit: cover; object-position: 75% center; mask-image: linear-gradient(transparent, #000 15%, #000 77%, transparent); }
  .hero-wash { height: 490px; background: linear-gradient(#edf5ff 56%, #edf5ffb3 75%, transparent); }
  .hero-sparkles { top: 330px; height: 400px; }
  .service-strip { padding: 25px 6px; border-radius: 20px; }
  .service-item { gap: 12px; padding: 0 14px; }
  .service-item h2 { font-size: 15px; }
  .service-item p { font-size: 11px; }
  .service-icon { width: 34px; height: 34px; }
  .advantages-section { padding-top: 33px; padding-bottom: 30px; }
  .section-heading h2 { font-size: 27px; }
  .advantage-cards { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
  .advantage-card { min-height: 111px; padding: 20px 16px; gap: 12px; }
  .advantage-card h3 { font-size: 16px; }
  .advantage-card p { font-size: 12px; }
  .advantage-icon { width: 35px; height: 35px; }
  .handwritten-note { margin-top: 4px; margin-right: 12px; font-size: 21px; }
  .dark-theme .gateway-header { background: #1a315880; }
  .dark-theme .main-navigation { border-color: #5475aa; background: #20395d; }
  .dark-theme .nav-link.is-active { background: #304f7e; }
  .dark-theme .hero-wash { background: linear-gradient(#203b61 56%, #203b61d9 75%, transparent); }
}
@media (max-width: 580px) {
  .gateway-header { padding: 9px 14px; }
  .gateway-nav { gap: 5px; }
  .brand-mark { width: 44px; height: 44px; }
  .brand-name { font-size: 24px; }
  .gateway-nav-actions { gap: 4px; }
  .gateway-nav-actions :deep(button) { gap: 2px; }
  .gateway-theme-button { width: 27px; }
  .login-button { min-width: 53px; height: 32px; padding: 0 11px; font-size: 12px; }
  .gateway-main { width: calc(100% - 32px); }
  .gateway-hero { min-height: 733px; padding: 31px 7px 330px; }
  .hero-brand { font-size: 57px; }
  .gateway-hero h1 { font-size: 28px; }
  .hero-description { margin-top: 24px; font-size: 13px; line-height: 1.9; }
  .hero-actions { margin-top: 24px; gap: 12px; }
  .primary-action, .secondary-action { min-height: 44px; padding: 0 19px; font-size: 13px; }
  .hero-note { bottom: 265px; }
  .hero-artwork { top: 380px; height: 445px; }
  .hero-wash { height: 480px; }
  .service-strip { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 22px 0; padding: 24px 6px; }
  .service-item { grid-column: auto; align-items: flex-start; gap: 9px; padding: 0 10px; }
  .service-item:nth-child(4) { grid-column: auto; }
  .service-item:nth-child(odd)::before { display: none; }
  .service-item:nth-child(4)::before { display: block; }
  .service-item:last-child { grid-column: 1 / -1; justify-content: center; }
  .service-item h2 { font-size: 14px; }
  .service-item p { font-size: 10px; }
  .service-icon { width: 30px; height: 32px; }
  .section-heading h2 { font-size: 25px; }
  .advantage-cards { gap: 12px; }
  .advantage-card { align-items: flex-start; flex-direction: column; gap: 11px; min-height: 155px; padding: 20px 17px; border-radius: 18px; }
  .advantage-card h3 { font-size: 15px; }
  .advantage-card p { font-size: 12px; }
  .handwritten-note { align-self: center; margin: 5px 0 0; font-size: 19px; }
  .gateway-footer { gap: 9px; padding-bottom: 20px; font-size: 10px; }
}
@media (max-width: 370px) {
  .brand-name { font-size: 21px; }
  .brand-mark { width: 38px; }
  .gateway-nav-actions { gap: 1px; }
  .gateway-nav-actions :deep(button > svg) { width: 12px; }
  .gateway-hero h1 { font-size: 25px; }
  .primary-action, .secondary-action { padding: 0 14px; }
}
@media (prefers-reduced-motion: reduce) {
  .gateway-home *, .gateway-home *::before, .gateway-home *::after { animation: none !important; transition: none !important; }
}
</style>
