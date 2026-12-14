<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import {
  Bell,
  BookOpen,
  Bug,
  FolderGit2,
  Layers,
  LogIn,
  LogOut,
  Menu,
  Moon,
  Plus,
  Search,
  Settings,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Sun,
  X,
} from 'lucide-vue-next'
import { apiGet, apiPost } from './api/client'
import { authState, initAuth, login, logout } from './stores/auth'
import { notify } from './stores/toast'
import type { Notification, Project } from './types'
import Button from './components/ui/Button.vue'
import Badge from './components/ui/Badge.vue'
import Input from './components/ui/Input.vue'
import Dialog from './components/ui/Dialog.vue'
import Alert from './components/ui/Alert.vue'
import Toaster from './components/ui/Toaster.vue'
import QuickScanModal from './components/QuickScanModal.vue'

const route = useRoute()
const router = useRouter()
const loginForm = ref({ login: 'admin', password: '' })
const loginErr = ref('')
const pwModalOpen = ref(false)
const pwForm = ref({ currentPassword: '', newPassword: '' })
const pwErr = ref('')

const mobileNavOpen = ref(false)
const scanModalOpen = ref(false)
const commandOpen = ref(false)
const commandQuery = ref('')
const quickProjects = ref<Project[]>([])

const notificationsOpen = ref(false)
const notifications = ref<Notification[]>([])
const unreadCount = ref(0)

const isDark = ref(false)

const navItems = [
  { to: '/projects', label: 'Projects', icon: FolderGit2 },
  { to: '/issues', label: 'Issues', icon: Bug },
  { to: '/portfolios', label: 'Portfolios', icon: Layers },
  { to: '/quality-gates', label: 'Quality Gates', icon: ShieldAlert },
  { to: '/rules', label: 'Rules', icon: BookOpen },
  { to: '/profiles', label: 'Profiles', icon: SlidersHorizontal },
  { to: '/admin', label: 'Admin', icon: Settings },
]

const filteredPages = computed(() => {
  const q = commandQuery.value.trim().toLowerCase()
  if (!q) return navItems
  return navItems.filter((item) => item.label.toLowerCase().includes(q) || item.to.toLowerCase().includes(q))
})

function onCommandEnter() {
  if (filteredProjects.value.length > 0) {
    jumpTo(`/project/${encodeURIComponent(filteredProjects.value[0].key)}`)
    return
  }
  if (filteredPages.value.length > 0) {
    jumpTo(filteredPages.value[0].to)
  }
}

const filteredProjects = computed(() => {
  const q = commandQuery.value.trim().toLowerCase()
  if (!q) return quickProjects.value.slice(0, 8)
  return quickProjects.value.filter(
    (p) => p.name.toLowerCase().includes(q) || p.key.toLowerCase().includes(q),
  )
})

function applyTheme(dark: boolean) {
  isDark.value = dark
  document.documentElement.classList.toggle('dark', dark)
  localStorage.setItem('undie_theme', dark ? 'dark' : 'light')
}

function toggleTheme() {
  applyTheme(!isDark.value)
}

async function openCommandPalette() {
  commandOpen.value = true
  commandQuery.value = ''
  try {
    const res = await apiGet<{ projects: Project[] }>('/api/projects/search')
    quickProjects.value = res.projects || []
  } catch {
    // ignore
  }
}

function jumpTo(path: string) {
  commandOpen.value = false
  mobileNavOpen.value = false
  router.push(path)
}

function onGlobalKey(ev: KeyboardEvent) {
  if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === 'k') {
    ev.preventDefault()
    openCommandPalette()
  }
}

async function loadNotifications() {
  if (!authState.user) {
    notifications.value = []
    unreadCount.value = 0
    return
  }
  try {
    const res = await apiGet<{ notifications: Notification[]; unreadCount: number }>('/api/notifications')
    notifications.value = res.notifications || []
    unreadCount.value = res.unreadCount || 0
  } catch {
    // ignore
  }
}

async function markAllRead() {
  await apiPost('/api/notifications/read', {})
  await loadNotifications()
  notify('All notifications marked as read')
}

async function openNotification(n: Notification) {
  notificationsOpen.value = false
  if (!n.read) {
    try {
      await apiPost('/api/notifications/read', { id: n.id })
      await loadNotifications()
    } catch {
      // ignore
    }
  }
  if (n.link) router.push(n.link)
}

async function handleLogin() {
  loginErr.value = ''
  try {
    await login(loginForm.value.login, loginForm.value.password)
    loginForm.value.password = ''
    notify('Signed in')
    await loadNotifications()
  } catch (e: any) {
    loginErr.value = e.message || 'Sign in failed'
  }
}

async function handleChangePassword() {
  pwErr.value = ''
  try {
    await apiPost('/api/authentication/change_password', pwForm.value)
    authState.defaultPasswordWarning = false
    pwModalOpen.value = false
    pwForm.value = { currentPassword: '', newPassword: '' }
    notify('Password updated')
  } catch (e: any) {
    pwErr.value = e.message || 'Failed to update password'
  }
}

function onScanSubmitted(key: string) {
  router.push(`/project/${encodeURIComponent(key)}`)
}

watch(() => authState.user, loadNotifications)

onMounted(async () => {
  const saved = localStorage.getItem('undie_theme')
  applyTheme(saved === 'dark')
  window.addEventListener('keydown', onGlobalKey)
  await initAuth()
  await loadNotifications()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKey)
})
</script>

<template>
  <div class="flex min-h-screen flex-col bg-background text-foreground">
    <!-- Top Menu Bar -->
    <header class="sticky top-0 z-30 border-b border-border bg-card/95 backdrop-blur">
      <div class="flex h-14 w-full items-center justify-between gap-3 px-4 sm:px-6">
        <div class="flex min-w-0 items-center gap-4">
          <Button variant="ghost" size="icon" class="lg:hidden" @click="mobileNavOpen = true">
            <Menu class="h-5 w-5" />
          </Button>
          <RouterLink to="/projects" class="flex shrink-0 items-center gap-2 font-bold">
            <ShieldCheck class="h-6 w-6 text-primary" />
            <span>Undie</span>
          </RouterLink>

          <nav class="hidden items-center gap-1 lg:flex">
            <RouterLink
              v-for="item in navItems"
              :key="item.to"
              :to="item.to"
              class="flex items-center gap-1.5 whitespace-nowrap rounded-md px-2.5 py-1.5 text-sm font-medium transition-colors"
              :class="
                route.path.startsWith(item.to)
                  ? 'bg-accent text-accent-foreground'
                  : 'text-muted-foreground hover:bg-accent/60 hover:text-foreground'
              "
            >
              <component :is="item.icon" class="h-4 w-4 shrink-0" />
              <span>{{ item.label }}</span>
            </RouterLink>
          </nav>
        </div>

        <div class="flex shrink-0 items-center gap-2">
          <button
            class="hidden h-8 items-center gap-2 rounded-md border border-input bg-background px-2.5 text-xs text-muted-foreground transition-colors hover:bg-accent sm:flex cursor-pointer"
            title="Quick jump (Ctrl+K)"
            @click="openCommandPalette"
          >
            <Search class="h-3.5 w-3.5" />
            <span class="hidden xl:inline">Search...</span>
            <kbd class="rounded border border-border bg-card px-1 py-0.5 font-mono text-[10px]">Ctrl+K</kbd>
          </button>

          <Button size="sm" @click="scanModalOpen = true">
            <Plus class="h-4 w-4" />
            <span class="hidden sm:inline">Scan</span>
          </Button>

          <Button
            variant="ghost"
            size="icon"
            class="h-8 w-8"
            :title="isDark ? 'Switch to Light Theme' : 'Switch to Dark Theme'"
            @click="toggleTheme"
          >
            <Moon v-if="isDark" class="h-4 w-4" />
            <Sun v-else class="h-4 w-4" />
          </Button>

          <template v-if="authState.user">
            <PopoverRoot v-model:open="notificationsOpen">
              <PopoverTrigger as-child>
                <Button
                  variant="ghost"
                  size="icon"
                  class="relative h-8 w-8"
                  title="Notifications"
                  @click="loadNotifications()"
                >
                  <Bell class="h-4 w-4" />
                  <span
                    v-if="unreadCount > 0"
                    class="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-bold text-destructive-foreground"
                  >
                    {{ unreadCount }}
                  </span>
                </Button>
              </PopoverTrigger>

              <PopoverPortal>
                <PopoverContent
                  align="end"
                  :side-offset="8"
                  class="z-50 w-96 max-w-[calc(100vw-2rem)] overflow-hidden rounded-xl border border-border bg-card text-card-foreground shadow-lg focus:outline-none"
                >
                  <div class="flex items-center justify-between border-b border-border bg-muted/40 px-4 py-2.5">
                    <div class="flex items-center gap-2">
                      <span class="text-xs font-semibold">Notifications</span>
                      <Badge v-if="unreadCount > 0" variant="destructive" class="px-1.5 py-0 text-[10px]">
                        {{ unreadCount }} new
                      </Badge>
                    </div>
                    <Button v-if="unreadCount > 0" variant="ghost" size="xs" @click="markAllRead">
                      Mark all read
                    </Button>
                  </div>

                  <div v-if="notifications.length === 0" class="px-4 py-8 text-center text-xs text-muted-foreground">
                    You're all caught up — no notifications yet.
                  </div>

                  <div v-else class="max-h-96 divide-y divide-border overflow-auto">
                    <button
                      v-for="n in notifications"
                      :key="n.id"
                      class="flex w-full cursor-pointer flex-col gap-0.5 px-4 py-3 text-left text-xs transition-colors hover:bg-accent/70"
                      :class="n.read ? 'opacity-65' : 'bg-accent/30'"
                      @click="openNotification(n)"
                    >
                      <div class="flex items-center justify-between gap-2">
                        <span class="font-semibold">{{ n.title }}</span>
                        <span v-if="!n.read" class="h-2 w-2 shrink-0 rounded-full bg-primary" />
                      </div>
                      <div v-if="n.body" class="text-muted-foreground">{{ n.body }}</div>
                      <div class="mt-0.5 text-[10px] text-muted-foreground">{{ new Date(n.createdAt).toLocaleString() }}</div>
                    </button>
                  </div>
                </PopoverContent>
              </PopoverPortal>
            </PopoverRoot>
            <div class="hidden items-center gap-1.5 text-xs md:flex">
              <span class="font-semibold">{{ authState.user.login }}</span>
              <Badge variant="outline" class="text-[10px] uppercase">{{ authState.user.role }}</Badge>
            </div>
            <Button variant="outline" size="xs" @click="logout(); notify('Signed out', 'default')">
              <LogOut class="h-3.5 w-3.5" />
              <span class="hidden sm:inline">Sign out</span>
            </Button>
          </template>
          <Button v-else size="sm" variant="outline" @click="authState.loginModalOpen = true">
            <LogIn class="h-3.5 w-3.5" />
            Sign in
          </Button>
        </div>
      </div>
    </header>

    <!-- Mobile Navigation Drawer -->
    <div v-if="mobileNavOpen" class="fixed inset-0 z-50 flex lg:hidden">
      <div class="fixed inset-0 bg-black/50" @click="mobileNavOpen = false" />
      <aside class="relative z-10 flex w-64 flex-col border-r border-border bg-card">
        <div class="flex h-14 items-center justify-between border-b border-border px-4">
          <span class="flex items-center gap-2 font-bold">
            <ShieldCheck class="h-5 w-5 text-primary" /> Undie
          </span>
          <button @click="mobileNavOpen = false"><X class="h-4 w-4" /></button>
        </div>
        <div class="flex-1 space-y-1 p-3">
          <button
            class="mb-2 flex w-full items-center gap-2 rounded-md border border-input bg-background px-2.5 py-2 text-xs text-muted-foreground"
            @click="mobileNavOpen = false; openCommandPalette()"
          >
            <Search class="h-3.5 w-3.5" /> Quick jump (Ctrl+K)
          </button>
          <button
            v-for="item in navItems"
            :key="item.to"
            class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm font-medium"
            :class="route.path.startsWith(item.to) ? 'bg-accent text-accent-foreground' : 'text-muted-foreground'"
            @click="jumpTo(item.to)"
          >
            <component :is="item.icon" class="h-4 w-4 shrink-0" />
            <span>{{ item.label }}</span>
          </button>
        </div>
      </aside>
    </div>

    <!-- Default Admin Password Guardrail -->
    <div
      v-if="authState.user && authState.defaultPasswordWarning"
      class="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-300 sm:px-6"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span>
          Security warning: the bootstrap <strong>admin</strong> account is still using the default password.
        </span>
        <Button size="xs" variant="outline" @click="pwModalOpen = true">Change Password</Button>
      </div>
    </div>

    <!-- Main Content -->
    <main class="w-full flex-1 px-4 py-6 sm:px-6 lg:px-8">
      <RouterView />
    </main>

    <!-- Command Palette -->
    <Dialog :open="commandOpen" title="Quick Jump" description="Search projects, pages, or trigger quick actions." max-width-class="max-w-lg" @update:open="commandOpen = $event">
      <div class="space-y-3">
        <Input v-model="commandQuery" placeholder="Type a project name or page (Enter to open top match)..." @keyup.enter="onCommandEnter" />
        <div class="max-h-80 space-y-1 overflow-auto">
          <div class="px-2 py-1 text-[10px] font-semibold uppercase text-muted-foreground">Quick Actions</div>
          <div class="grid grid-cols-2 gap-1.5 px-1 pb-2">
            <button
              class="flex items-center gap-2 rounded-md border border-border bg-muted/40 px-2.5 py-2 text-left text-xs hover:bg-accent cursor-pointer"
              @click="commandOpen = false; scanModalOpen = true"
            >
              <Plus class="h-3.5 w-3.5 text-primary" />
              <span>Scan a Project</span>
            </button>
            <button
              class="flex items-center gap-2 rounded-md border border-border bg-muted/40 px-2.5 py-2 text-left text-xs hover:bg-accent cursor-pointer"
              @click="jumpTo('/projects/new')"
            >
              <FolderGit2 class="h-3.5 w-3.5 text-primary" />
              <span>New Project</span>
            </button>
            <button
              class="flex items-center gap-2 rounded-md border border-border bg-muted/40 px-2.5 py-2 text-left text-xs hover:bg-accent cursor-pointer"
              @click="toggleTheme(); commandOpen = false"
            >
              <Moon v-if="!isDark" class="h-3.5 w-3.5 text-muted-foreground" />
              <Sun v-else class="h-3.5 w-3.5 text-muted-foreground" />
              <span>{{ isDark ? 'Switch to Light Mode' : 'Switch to Dark Mode' }}</span>
            </button>
            <a
              href="/api/docs"
              target="_blank"
              rel="noreferrer"
              class="flex items-center gap-2 rounded-md border border-border bg-muted/40 px-2.5 py-2 text-left text-xs hover:bg-accent"
              @click="commandOpen = false"
            >
              <BookOpen class="h-3.5 w-3.5 text-muted-foreground" />
              <span>OpenAPI Docs</span>
            </a>
          </div>

          <div v-if="filteredProjects.length" class="px-2 py-1 text-[10px] font-semibold uppercase text-muted-foreground">Projects</div>
          <button
            v-for="p in filteredProjects"
            :key="p.id"
            class="flex w-full items-center justify-between rounded-md px-2.5 py-2 text-left text-xs hover:bg-accent cursor-pointer"
            @click="jumpTo(`/project/${encodeURIComponent(p.key)}`)"
          >
            <span class="font-medium">{{ p.name }} <span class="font-mono text-muted-foreground">({{ p.key }})</span></span>
            <Badge :variant="p.qualityGateStatus === 'OK' ? 'success' : p.qualityGateStatus === 'ERROR' ? 'destructive' : 'secondary'">
              {{ p.qualityGateStatus === 'OK' ? 'Passing' : p.qualityGateStatus === 'ERROR' ? 'Failing' : 'Unscanned' }}
            </Badge>
          </button>
          <div v-if="filteredPages.length" class="px-2 pt-2 text-[10px] font-semibold uppercase text-muted-foreground">Pages</div>
          <button
            v-for="item in filteredPages"
            :key="item.to"
            class="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-xs hover:bg-accent cursor-pointer"
            @click="jumpTo(item.to)"
          >
            <component :is="item.icon" class="h-3.5 w-3.5 text-muted-foreground" />
            <span>{{ item.label }}</span>
          </button>
        </div>
      </div>
    </Dialog>

    <!-- Scan Wizard -->
    <QuickScanModal :open="scanModalOpen" @update:open="scanModalOpen = $event" @submitted="onScanSubmitted" />

    <!-- Change Password Dialog -->
    <Dialog
      :open="pwModalOpen"
      title="Update Password"
      description="Replace the default bootstrap admin password with a strong password (minimum 6 characters)."
      max-width-class="max-w-sm"
      @update:open="pwModalOpen = $event"
    >
      <form class="space-y-3" @submit.prevent="handleChangePassword">
        <Alert v-if="pwErr" variant="destructive">{{ pwErr }}</Alert>
        <div>
          <label class="text-xs font-medium">Current Password</label>
          <Input v-model="pwForm.currentPassword" type="password" required class="mt-1" />
        </div>
        <div>
          <label class="text-xs font-medium">New Password</label>
          <Input v-model="pwForm.newPassword" type="password" minlength="6" required class="mt-1" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <Button type="button" variant="outline" @click="pwModalOpen = false">Cancel</Button>
          <Button type="submit">Update Password</Button>
        </div>
      </form>
    </Dialog>

    <!-- Sign In Dialog -->
    <Dialog
      :open="authState.loginModalOpen"
      title="Sign in to Undie"
      description="Default bootstrap credentials: admin / admin"
      max-width-class="max-w-sm"
      @update:open="authState.loginModalOpen = $event"
    >
      <form class="space-y-3" @submit.prevent="handleLogin">
        <Alert v-if="loginErr" variant="destructive">{{ loginErr }}</Alert>
        <div>
          <label class="text-xs font-medium">Login</label>
          <Input v-model="loginForm.login" required class="mt-1" />
        </div>
        <div>
          <label class="text-xs font-medium">Password</label>
          <Input v-model="loginForm.password" type="password" required class="mt-1" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <Button variant="outline" @click="authState.loginModalOpen = false">Cancel</Button>
          <Button type="submit">Sign in</Button>
        </div>
      </form>

      <div v-if="authState.oauthProviders.length" class="mt-4 space-y-2 border-t border-border pt-4">
        <div class="text-center text-[11px] uppercase tracking-wider text-muted-foreground">Or continue with SSO</div>
        <a
          v-for="p in authState.oauthProviders"
          :key="p.name"
          :href="`/api/authentication/oauth/start?provider=${encodeURIComponent(p.name)}`"
          class="flex h-9 w-full items-center justify-center rounded-md border border-input bg-secondary px-3 text-xs font-semibold text-secondary-foreground transition-colors hover:bg-secondary/80"
        >
          Continue with {{ p.displayName }}
        </a>
      </div>
    </Dialog>

    <Toaster />
  </div>
</template>
