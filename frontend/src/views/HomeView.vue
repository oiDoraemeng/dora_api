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
  <div v-else data-testid="default-home" class="gugu-home" :class="{ 'dark-theme': isDark }">
    <div class="ambient-light ambient-top" aria-hidden="true"></div>
    <div class="ambient-light ambient-bottom" aria-hidden="true"></div>

    <header class="gugu-header">
      <nav class="gugu-nav" :aria-label="siteName">
        <router-link to="/home" class="brand-link">
          <span class="brand-mark"><img :src="siteLogo || '/logo.svg'" alt="" /></span>
          <span class="brand-copy">
            <span class="brand-name">{{ siteName }}</span>
            <span class="brand-caption">AI GATEWAY</span>
          </span>
        </router-link>

        <div class="nav-actions">
          <router-link v-if="showModelPlazaEntry" to="/model-plaza" class="nav-text-link">
            <Icon name="grid" size="sm" />
            <span>{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="nav-text-link">
            <Icon name="book" size="sm" />
            <span>{{ t('home.docs') }}</span>
          </a>
          <LocaleSwitcher />
          <button
            class="theme-button"
            type="button"
            :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="sm" />
            <Icon v-else name="moon" size="sm" />
          </button>
          <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="login-button">
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
            <Icon name="arrowRight" size="sm" />
          </router-link>
        </div>
      </nav>
    </header>

    <main class="gugu-main">
      <section class="hero-section" :aria-label="siteName">
        <div class="hero-copy">
          <p class="hero-eyebrow"><span></span>{{ t('home.gugu.eyebrow') }}</p>
          <h1>
            <span>{{ t('home.gugu.headlineStart') }}</span>
            <span class="hero-accent">{{ t('home.gugu.headlineEnd') }}</span>
          </h1>
          <p class="hero-subtitle">{{ t('home.heroSubtitle') }}</p>
          <p class="hero-description">{{ t('home.heroDescription') }}</p>
          <p class="configured-subtitle">{{ siteSubtitle }}</p>

          <div class="hero-actions">
            <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="primary-action">
              {{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}
              <Icon name="arrowRight" size="sm" />
            </router-link>
            <a href="#models" class="secondary-action">
              {{ t('home.providers.title') }}
              <Icon name="arrowDown" size="sm" />
            </a>
          </div>

          <div class="hero-benefits">
            <span><Icon name="check" size="xs" />{{ t('home.tags.subscriptionToApi') }}</span>
            <span><Icon name="check" size="xs" />{{ t('home.tags.realtimeBilling') }}</span>
          </div>
        </div>

        <div class="hero-visual">
          <div class="stage-card">
            <div class="stage-glow" aria-hidden="true"></div>
            <div class="stage-stars" aria-hidden="true"><span>✦</span><span>✧</span><span>·</span></div>
            <div class="stage-header">
              <span class="stage-brand"><i></i> GUGU CHARACTER</span>
              <span class="stage-version">3D / 01</span>
            </div>
            <div class="stage-ring" aria-hidden="true"></div>
            <div class="stage-ring stage-ring-inner" aria-hidden="true"></div>
            <GuguScene />
            <div class="stage-note"><span class="note-dot"></span>{{ t('home.gugu.greeting') }}<span>♡</span></div>
            <div class="stage-footer">
              <span><span class="online-dot"></span> READY TO CONNECT</span>
              <span>{{ t('home.gugu.dragHint') }}</span>
            </div>
          </div>
        </div>
      </section>

      <section id="models" class="model-strip" :aria-label="t('home.providers.title')">
        <p class="model-strip-label">{{ t('home.providers.description') }}</p>
        <div class="model-list">
          <span class="model-name claude-mark">✳ <span>{{ t('home.providers.claude') }}</span></span>
          <span class="model-name openai-mark">◎ <span>OpenAI</span></span>
          <span class="model-name gemini-mark">✦ <span>{{ t('home.providers.gemini') }}</span></span>
          <span class="model-name antigravity-mark">◈ <span>{{ t('home.providers.antigravity') }}</span></span>
          <span class="model-more">+ {{ t('home.providers.more') }}</span>
        </div>
      </section>

      <section id="features" class="features-section">
        <div class="section-heading">
          <div>
            <p class="section-eyebrow">{{ t('home.gugu.sectionEyebrow') }}</p>
            <h2>{{ t('home.solutions.title') }}</h2>
          </div>
          <p>{{ t('home.solutions.subtitle') }}</p>
        </div>

        <div class="feature-grid">
          <article class="feature-card">
            <div class="feature-icon icon-one"><Icon name="server" size="lg" /></div>
            <h3>{{ t('home.features.unifiedGateway') }}</h3>
            <p>{{ t('home.features.unifiedGatewayDesc') }}</p>
          </article>
          <article class="feature-card">
            <div class="feature-icon icon-two"><Icon name="shield" size="lg" /></div>
            <h3>{{ t('home.features.multiAccount') }}</h3>
            <p>{{ t('home.features.multiAccountDesc') }}</p>
          </article>
          <article class="feature-card">
            <div class="feature-icon icon-three"><Icon name="chart" size="lg" /></div>
            <h3>{{ t('home.features.balanceQuota') }}</h3>
            <p>{{ t('home.features.balanceQuotaDesc') }}</p>
          </article>
        </div>
      </section>

      <section class="closing-section">
        <div>
          <p class="closing-eyebrow">{{ siteName }}</p>
          <h2>{{ t('home.cta.title') }}</h2>
          <p>{{ t('home.cta.description') }}</p>
        </div>
        <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="primary-action">
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.cta.button') }}
          <Icon name="arrowRight" size="sm" />
        </router-link>
        <span class="closing-orbit" aria-hidden="true"></span>
      </section>
    </main>

    <footer class="gugu-footer">
      <span>&copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</span>
      <div>
        <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">{{ t('home.docs') }}</a>
        <a :href="githubUrl" target="_blank" rel="noopener noreferrer">GitHub</a>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import GuguScene from '@/components/landing/GuguScene.vue'
import { resolveDisplaySiteName } from '@/utils/brand'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => resolveDisplaySiteName(appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API'))
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))

// GitHub URL
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.gugu-home {
  --ink: #292238;
  --muted: #756d80;
  --line: #e6dfec;
  --rose: #e35b9a;
  --violet: #8755d6;
  position: relative;
  min-height: 100vh;
  overflow: hidden;
  isolation: isolate;
  background:
    radial-gradient(ellipse at 78% 8%, #f9e4f2 0, transparent 34%),
    linear-gradient(135deg, #fffdfb 0%, #fbf8ff 54%, #f2f0ff 100%);
  color: var(--ink);
}

.gugu-home.dark-theme {
  --ink: #f4eff8;
  --muted: #b8aec2;
  --line: #403749;
  --rose: #ed94bc;
  --violet: #c4a0fb;
  background: #191620;
}

.ambient-light {
  position: absolute;
  z-index: -1;
  width: 560px;
  aspect-ratio: 1;
  pointer-events: none;
  filter: blur(115px);
  opacity: .27;
}
.ambient-top { top: 70px; right: -300px; background: #d9bcfa; }
.ambient-bottom { top: 720px; left: -350px; background: #f7c9d9; opacity: .19; }
.dark-theme .ambient-light { opacity: .1; }

.gugu-header { position: relative; z-index: 5; padding: 17px clamp(20px, 5vw, 72px); }
.gugu-nav { display: flex; max-width: 1320px; align-items: center; justify-content: space-between; gap: 24px; margin: 0 auto; }
.brand-link { display: inline-flex; min-width: 0; align-items: center; gap: 11px; color: var(--ink); text-decoration: none; }
.brand-mark { display: grid; width: 42px; height: 42px; flex: 0 0 auto; place-items: center; overflow: hidden; border: 1px solid #e9e2ec; border-radius: 14px; background: white; box-shadow: 0 6px 20px #35264312; }
.brand-mark img { width: 100%; height: 100%; object-fit: contain; }
.brand-copy { display: grid; min-width: 0; gap: 3px; }
.brand-name { max-width: 220px; overflow: hidden; font-size: 15px; font-weight: 730; letter-spacing: -.02em; text-overflow: ellipsis; white-space: nowrap; }
.brand-caption { color: var(--muted); font-family: ui-monospace, monospace; font-size: 8px; letter-spacing: 1.7px; }
.nav-actions { display: flex; align-items: center; gap: 9px; }
.nav-text-link { display: inline-flex; min-height: 38px; align-items: center; gap: 7px; padding: 0 10px; border-radius: 10px; color: var(--muted); font-size: 12px; text-decoration: none; transition: color .2s, background .2s; }
.nav-text-link:hover { background: #f2ecf8; color: var(--violet); }
.dark-theme .nav-text-link:hover { background: #302a37; }
.theme-button { display: grid; width: 38px; height: 38px; place-items: center; border: 1px solid transparent; border-radius: 11px; background: transparent; color: var(--muted); transition: background .2s, color .2s; }
.theme-button:hover { background: #f0eaf6; color: var(--ink); }
.dark-theme .theme-button:hover { background: #302a37; }
.login-button { display: inline-flex; min-height: 40px; align-items: center; gap: 8px; padding: 0 16px; border: 1px solid #e8ddea; border-radius: 12px; background: #fff; color: #49345f; font-size: 12px; font-weight: 680; text-decoration: none; box-shadow: 0 5px 16px #3526430d; transition: transform .2s, box-shadow .2s; }
.login-button:hover { transform: translateY(-1px); box-shadow: 0 9px 22px #3526431c; }
.dark-theme .login-button { border-color: #50445a; background: #28232e; color: #e8d8fa; }

.gugu-main { position: relative; z-index: 1; width: min(1320px, calc(100% - 64px)); margin: 0 auto; }
.hero-section { display: grid; min-height: min(790px, calc(100svh - 76px)); grid-template-columns: minmax(0, .9fr) minmax(0, 1.1fr); align-items: center; gap: clamp(34px, 5vw, 78px); padding: 24px 0 48px; }
.hero-copy { position: relative; z-index: 2; max-width: 550px; padding: 15px 0 25px; animation: copy-arrive .65s both; }
.hero-eyebrow { display: inline-flex; align-items: center; gap: 9px; margin: 0 0 24px; padding: 9px 12px; border: 1px solid #e9dced; border-radius: 999px; background: #fffafedb; color: #79529c; font-family: ui-monospace, monospace; font-size: 10px; letter-spacing: .7px; }
.hero-eyebrow > span { position: relative; width: 7px; height: 7px; border-radius: 50%; background: #e45e9b; }
.hero-eyebrow > span::after { position: absolute; inset: -4px; border: 1px solid #e45e9b77; border-radius: 50%; content: ''; animation: signal-pulse 2.2s ease-out infinite; }
.hero-copy h1 { display: grid; margin: 0; font-size: clamp(52px, 6.2vw, 82px); font-weight: 760; letter-spacing: -.075em; line-height: 1.08; }
.hero-accent { background: linear-gradient(96deg, #e25198 4%, #9a57d7 78%); background-clip: text; -webkit-text-fill-color: transparent; }
.hero-subtitle { margin: 25px 0 0; color: var(--ink); font-size: 19px; font-weight: 670; letter-spacing: -.035em; }
.hero-description { max-width: 465px; margin: 12px 0 0; color: var(--muted); font-size: 14px; line-height: 1.9; }
.configured-subtitle { margin: 8px 0 0; color: var(--muted); font-size: 11px; opacity: .75; }
.hero-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 23px; margin-top: 29px; }
.primary-action { display: inline-flex; min-height: 50px; align-items: center; justify-content: center; gap: 15px; padding: 0 21px; border: 0; border-radius: 14px; background: linear-gradient(112deg, #8150cf, #d653a0); color: #fff; font-size: 13px; font-weight: 680; text-decoration: none; box-shadow: 0 12px 28px #a84caa38; transition: transform .2s, box-shadow .2s; }
.primary-action:hover { transform: translateY(-2px); box-shadow: 0 16px 32px #a84caa48; }
.secondary-action { display: inline-flex; align-items: center; gap: 9px; color: var(--muted); font-size: 12px; text-decoration: none; transition: color .2s; }
.secondary-action:hover { color: var(--violet); }
.hero-benefits { display: flex; flex-wrap: wrap; gap: 20px; margin-top: 25px; color: var(--muted); font-size: 11px; }
.hero-benefits > span { display: inline-flex; align-items: center; gap: 7px; }
.hero-benefits :deep(svg) { color: #a55dc4; }

.hero-visual { position: relative; min-width: 0; height: 590px; perspective: 1000px; }
.stage-card { position: absolute; inset: 0; overflow: hidden; border: 1px solid #fff; border-radius: 34px; background: linear-gradient(145deg, #fff8fc 0%, #f2ecff 58%, #e9e5ff 100%); box-shadow: 0 28px 80px #65527a18, inset 0 1px #ffffffd9; isolation: isolate; }
.stage-card::before { position: absolute; z-index: 0; inset: 0; background-image: linear-gradient(#fff6 1px, transparent 1px), linear-gradient(90deg, #fff6 1px, transparent 1px); background-size: 48px 48px; content: ''; mask-image: linear-gradient(180deg, #0005, transparent 83%); }
.stage-card::after { position: absolute; z-index: 0; inset: 12px; border: 1px solid #fff8; border-radius: 25px; content: ''; pointer-events: none; }
.dark-theme .stage-card { border-color: #ffffff19; background: linear-gradient(145deg, #342b3e, #302943 55%, #28263b); box-shadow: 0 25px 70px #0005, inset 0 1px #ffffff18; }
.dark-theme .stage-card::before { background-image: linear-gradient(#ffffff09 1px, transparent 1px), linear-gradient(90deg, #ffffff09 1px, transparent 1px); }
.dark-theme .stage-card::after { border-color: #ffffff12; }
.stage-glow { position: absolute; z-index: 1; top: 18%; left: 14%; width: 72%; aspect-ratio: 1; border-radius: 50%; background: radial-gradient(circle, #fff 0, #f9e5f4 35%, #dac8f2a8 61%, transparent 75%); filter: blur(4px); }
.dark-theme .stage-glow { background: radial-gradient(circle, #a27bae85 0, #755e9d52 45%, transparent 74%); }
.stage-stars { position: absolute; z-index: 3; inset: 0; color: #e2a84d; pointer-events: none; }
.stage-stars span { position: absolute; text-shadow: 0 5px 14px #d29f5840; animation: sparkle 3.7s ease-in-out infinite; }
.stage-stars span:nth-child(1) { top: 28%; left: 10%; font-size: 25px; }
.stage-stars span:nth-child(2) { top: 46%; right: 8%; color: #d776b5; font-size: 33px; animation-delay: -1.8s; }
.stage-stars span:nth-child(3) { bottom: 22%; left: 20%; color: #a379d0; font-size: 40px; animation-delay: -2.5s; }
.stage-header { position: absolute; z-index: 4; top: 26px; right: 29px; left: 29px; display: flex; align-items: center; justify-content: space-between; color: #806b8a; font-family: ui-monospace, monospace; font-size: 9px; letter-spacing: 1.25px; pointer-events: none; }
.stage-brand { display: inline-flex; align-items: center; gap: 8px; }
.stage-brand i { width: 7px; height: 7px; border-radius: 50%; background: #da5ca2; box-shadow: 0 0 0 4px #da5ca222; }
.stage-version { padding: 7px 9px; border: 1px solid #ffffffc7; border-radius: 8px; background: #ffffff68; }
.dark-theme .stage-header { color: #d9cbe4; }
.dark-theme .stage-version { border-color: #ffffff20; background: #ffffff0c; }
.stage-ring { position: absolute; z-index: 1; top: 17%; left: 12%; width: 76%; aspect-ratio: 1; border: 1px solid #b68bc844; border-radius: 50%; transform: rotate(-18deg) scaleY(.62); }
.stage-ring::before { position: absolute; top: 13%; left: 14%; width: 9px; height: 9px; border: 2px solid #c277be; border-radius: 50%; background: #fff; content: ''; box-shadow: 0 0 0 5px #c277be1a; }
.stage-ring-inner { top: 23%; left: 18%; width: 64%; border-style: dashed; border-color: #d491bf54; transform: rotate(27deg) scaleY(.72); animation: orbit-turn 48s linear infinite; }
.stage-ring-inner::before { top: 78%; left: auto; right: 8%; width: 6px; height: 6px; border: 0; background: #e6a548; box-shadow: 0 0 0 4px #e6a54820; }
.stage-note { position: absolute; z-index: 4; top: 22%; right: 3%; display: inline-flex; align-items: center; gap: 9px; padding: 12px 15px; border: 1px solid #ffffffd9; border-radius: 15px 15px 5px 15px; background: #fffdf2e8; color: #74526f; font-size: 11px; box-shadow: 0 12px 28px #674a7a1a; transform: rotate(3deg); animation: bubble-float 4.4s ease-in-out infinite; pointer-events: none; }
.stage-note > span:last-child { color: #dd679e; font-size: 16px; }
.note-dot { width: 6px; height: 6px; border-radius: 50%; background: #e45f9c; box-shadow: 0 0 0 4px #e45f9c20; }
.dark-theme .stage-note { border-color: #ffffff21; background: #332c3be8; color: #ead8eb; }
.stage-footer { position: absolute; z-index: 4; right: 29px; bottom: 24px; left: 29px; display: flex; align-items: center; justify-content: space-between; gap: 14px; color: #87778e; font-size: 9px; letter-spacing: .4px; pointer-events: none; }
.stage-footer > span:first-child { display: inline-flex; align-items: center; gap: 7px; font-family: ui-monospace, monospace; font-size: 8px; letter-spacing: 1px; }
.online-dot { width: 6px; height: 6px; border-radius: 50%; background: #55b988; box-shadow: 0 0 0 4px #55b98820; }
.dark-theme .stage-footer { color: #c6b8cf; }

.model-strip { display: flex; align-items: center; gap: 42px; padding: 23px 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); scroll-margin-top: 24px; }
.model-strip-label { max-width: 115px; flex: 0 0 auto; margin: 0; color: var(--muted); font-size: 10px; line-height: 1.7; }
.model-list { display: flex; min-width: 0; flex: 1; align-items: center; justify-content: space-between; gap: 20px; }
.model-name { display: inline-flex; align-items: center; gap: 8px; color: #5f536a; font-size: 15px; font-weight: 620; letter-spacing: -.03em; }
.dark-theme .model-name { color: #d8cce1; }
.claude-mark { font-family: Georgia, serif; }.claude-mark:first-letter { color: #bd7856; }
.openai-mark { color: #658276; }.gemini-mark { color: #667bb0; }.antigravity-mark { color: #a0529c; }
.model-more { color: var(--muted); font-size: 11px; }

.features-section { padding: 104px 0 78px; scroll-margin-top: 30px; }
.section-heading { display: flex; align-items: flex-end; justify-content: space-between; gap: 32px; margin-bottom: 30px; }
.section-eyebrow { margin: 0 0 12px; color: var(--violet); font-family: ui-monospace, monospace; font-size: 9px; letter-spacing: 1.4px; }
.section-heading h2 { margin: 0; color: var(--ink); font-size: 32px; font-weight: 690; letter-spacing: -.05em; }
.section-heading > p { max-width: 300px; margin: 0; color: var(--muted); font-size: 12px; line-height: 1.8; }
.feature-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }
.feature-card { min-height: 210px; padding: 24px; border: 1px solid var(--line); border-radius: 19px; background: #ffffffba; transition: transform .25s, box-shadow .25s, border-color .25s; }
.dark-theme .feature-card { background: #28232ebd; }
.feature-card:hover { transform: translateY(-5px); border-color: #cfb3e7; box-shadow: 0 18px 36px #49365b12; }
.feature-icon { display: grid; width: 43px; height: 43px; place-items: center; margin-bottom: 19px; border: 1px solid #e7d9ed; border-radius: 14px; background: #f7f0fb; color: #965cbd; }
.icon-two { border-color: #dce8e0; background: #f0f6f1; color: #668d78; }
.icon-three { border-color: #e1dbf1; background: #f3f0fb; color: #7a6eb1; }
.dark-theme .feature-icon { border-color: #574861; background: #382e40; color: #d2b5f0; }
.feature-card h3 { margin: 0 0 9px; color: var(--ink); font-size: 15px; font-weight: 680; }
.feature-card p { margin: 0; color: var(--muted); font-size: 11px; line-height: 1.85; }

.closing-section { position: relative; display: flex; min-height: 192px; align-items: center; justify-content: space-between; gap: 28px; margin: 0 0 82px; padding: 35px 43px; overflow: hidden; border: 1px solid #e5d6f1; border-radius: 24px; background: linear-gradient(112deg, #f3eafa, #fbeaf3 55%, #eeeaff); isolation: isolate; }
.dark-theme .closing-section { border-color: #4d4056; background: linear-gradient(112deg, #30283a, #352b3a 55%, #29263a); }
.closing-section > div:first-child { position: relative; z-index: 1; }
.closing-eyebrow { margin: 0 0 9px; color: var(--violet); font-family: ui-monospace, monospace; font-size: 9px; letter-spacing: 1.5px; }
.closing-section h2 { margin: 0; color: var(--ink); font-size: 26px; font-weight: 690; letter-spacing: -.04em; }
.closing-section p:not(.closing-eyebrow) { max-width: 470px; margin: 9px 0 0; color: var(--muted); font-size: 11px; line-height: 1.8; }
.closing-section .primary-action { position: relative; z-index: 1; flex: 0 0 auto; }
.closing-orbit { position: absolute; z-index: -1; top: 50%; right: 30%; width: 230px; aspect-ratio: 1; border: 1px solid #ae85ca3d; border-radius: 50%; transform: translate(50%, -50%); }
.closing-orbit::after { position: absolute; inset: 17px; border: 1px dashed #d18bb93a; border-radius: 50%; content: ''; }
.gugu-footer { display: flex; max-width: 1320px; align-items: center; justify-content: space-between; gap: 20px; margin: 0 auto; padding: 22px clamp(20px, 5vw, 72px) 28px; border-top: 1px solid var(--line); color: var(--muted); font-size: 10px; }
.gugu-footer > div { display: flex; gap: 18px; }
.gugu-footer a { color: inherit; text-decoration: none; }
.gugu-footer a:hover { color: var(--violet); }

@keyframes bubble-float { 0%, 100% { transform: translateY(0) rotate(3deg); } 50% { transform: translateY(-7px) rotate(1deg); } }
@keyframes orbit-turn { to { transform: rotate(360deg) scaleY(.72); } }
@keyframes sparkle { 0%, 100% { opacity: .5; transform: scale(.82) rotate(-9deg); } 50% { opacity: 1; transform: scale(1.14) rotate(9deg); } }
@keyframes signal-pulse { 0% { opacity: .55; transform: scale(.65); } 100% { opacity: 0; transform: scale(1.55); } }
@keyframes copy-arrive { from { opacity: 0; transform: translateY(14px); } to { opacity: 1; transform: translateY(0); } }

@media (max-width: 1000px) {
  .gugu-main { width: min(900px, calc(100% - 48px)); }
  .hero-section { grid-template-columns: minmax(0, .9fr) minmax(0, 1.1fr); gap: 25px; }
  .hero-visual { height: 540px; }
  .hero-copy h1 { font-size: clamp(48px, 6vw, 68px); }
  .model-strip { gap: 24px; }
  .model-name { font-size: 13px; }
}

@media (max-width: 740px) {
  .gugu-header { padding: 13px 18px; }
  .gugu-nav { gap: 10px; }
  .brand-link { gap: 8px; }
  .brand-mark { width: 36px; height: 36px; border-radius: 11px; }
  .brand-name { max-width: 125px; font-size: 13px; }
  .brand-caption { font-size: 7px; }
  .nav-actions { gap: 3px; }
  .nav-text-link { display: none; }
  .theme-button { width: 34px; height: 36px; }
  .login-button { min-height: 36px; gap: 5px; padding: 0 10px; font-size: 11px; }
  .gugu-main { width: calc(100% - 36px); }
  .hero-section { min-height: auto; grid-template-columns: 1fr; gap: 22px; padding: 30px 0 26px; }
  .hero-copy { max-width: 590px; margin: 0 auto; padding: 0; text-align: center; }
  .hero-eyebrow { margin-bottom: 16px; font-size: 9px; }
  .hero-copy h1 { font-size: clamp(40px, 8.8vw, 56px); line-height: 1.11; }
  .hero-subtitle { margin-top: 14px; font-size: 16px; }
  .hero-description { margin: 9px auto 0; font-size: 12px; }
  .configured-subtitle { font-size: 10px; }
  .hero-actions { justify-content: center; gap: 17px; margin-top: 19px; }
  .primary-action { min-height: 46px; gap: 10px; padding: 0 17px; font-size: 12px; }
  .hero-benefits { justify-content: center; gap: 15px; margin-top: 16px; }
  .hero-visual { width: min(540px, 100%); height: 470px; margin: 0 auto; }
  .stage-card { border-radius: 27px; }
  .stage-card::after { inset: 9px; border-radius: 20px; }
  .stage-header { top: 21px; right: 22px; left: 22px; font-size: 8px; }
  .stage-ring { top: 18%; left: 9%; width: 82%; }
  .stage-ring-inner { top: 23%; left: 16%; width: 68%; }
  .stage-note { top: 23%; right: 1%; gap: 7px; padding: 10px 11px; font-size: 9px; }
  .stage-footer { right: 21px; bottom: 20px; left: 21px; font-size: 8px; }
  .stage-footer > span:first-child { font-size: 7px; }
  .model-strip { flex-direction: column; align-items: flex-start; gap: 14px; padding: 19px 0; }
  .model-strip-label { max-width: none; }
  .model-list { width: 100%; flex-wrap: wrap; justify-content: flex-start; gap: 13px 21px; }
  .model-name { font-size: 14px; }
  .model-more { font-size: 10px; }
  .features-section { padding: 65px 0 46px; }
  .section-heading { align-items: flex-start; flex-direction: column; gap: 11px; margin-bottom: 22px; }
  .section-heading h2 { font-size: 25px; }
  .feature-grid { grid-template-columns: 1fr; gap: 11px; }
  .feature-card { min-height: 0; padding: 19px; }
  .feature-icon { width: 38px; height: 38px; margin-bottom: 13px; }
  .feature-card h3 { font-size: 14px; }
  .feature-card p { font-size: 11px; }
  .closing-section { min-height: 0; align-items: flex-start; flex-direction: column; gap: 20px; margin-bottom: 50px; padding: 25px 22px; border-radius: 18px; }
  .closing-section h2 { font-size: 22px; }
  .closing-section p:not(.closing-eyebrow) { max-width: 450px; }
  .closing-orbit { right: 4%; width: 180px; }
  .gugu-footer { align-items: flex-start; flex-direction: column; gap: 10px; padding: 19px 20px 24px; font-size: 9px; }
}

@media (max-width: 390px) {
  .brand-name { max-width: 100px; }
  .brand-caption { display: none; }
  .gugu-main { width: calc(100% - 30px); }
  .hero-visual { height: 430px; }
  .stage-note { top: 21%; }
  .stage-footer { right: 16px; left: 16px; }
}

@media (prefers-reduced-motion: reduce) {
  .gugu-home *, .gugu-home *::before, .gugu-home *::after { animation-duration: .01ms !important; animation-iteration-count: 1 !important; scroll-behavior: auto !important; }
  .hero-copy { animation: none; }
}
</style>
