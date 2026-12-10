<template>
  <svg viewBox="0 0 48 48" fill="none" aria-hidden="true">
    <g v-if="name === 'bolt'">
      <path d="m28 3-20 24a2 2 0 0 0 1.5 3H21l-2 14 22-26H27l3-13c.4-1.8-.8-2.8-2-2Z" fill="#ffbd5a" />
      <path d="M28 3 15 25h13l-9 19 22-26H27l3-13c.4-1.8-.8-2.8-2-2Z" fill="#ffd486" />
    </g>
    <g v-else-if="name === 'coins'" fill="#ffbd65" stroke="#fff9ed" stroke-width="1.6">
      <path d="M5 18h24v18c0 4-24 4-24 0Z" />
      <ellipse cx="17" cy="18" rx="12" ry="5" fill="#ffd08c" />
      <path d="M5 25c0 6 24 6 24 0M5 31c0 6 24 6 24 0" />
      <path d="M23 10h21v18c0 6-21 6-21 0Z" />
      <ellipse cx="33.5" cy="10" rx="10.5" ry="5" fill="#ffd38f" />
      <path d="M24 17c3 4 17 4 20-1M30 25c6 1 12-1 14-3" />
    </g>
    <g v-else-if="name === 'models'">
      <rect x="4" y="4" width="18" height="18" rx="6" fill="#8e7bff" />
      <rect x="26" y="4" width="18" height="18" rx="6" fill="#6fbdff" />
      <rect x="4" y="26" width="18" height="18" rx="6" fill="#a092ff" />
      <rect x="26" y="26" width="18" height="18" rx="6" fill="#77caff" />
      <path d="m13 10 3 3-3 3-3-3Zm20 0h4v6h-4ZM11 32h4v6h-4Zm24-1 4 7h-8Z" fill="white" />
    </g>
    <g v-else-if="name === 'shield'">
      <path d="M24 3c-6 4-12 6-19 6v14c0 11 11 18 19 22 8-4 19-11 19-22V9c-7 0-13-2-19-6Z" fill="#80d4e2" />
      <path d="M24 3v42c8-4 19-11 19-22V9c-7 0-13-2-19-6Z" fill="#67c8da" />
      <path d="m15 24 6 6 12-13" stroke="white" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" />
    </g>
    <g v-else-if="name === 'headset'" stroke="#8974ff" stroke-width="4.5" stroke-linecap="round">
      <path d="M7 26v-4a17 17 0 0 1 34 0v5M41 32v4c0 5-6 7-13 7" />
      <rect x="3" y="22" width="10" height="17" rx="5" fill="#a397ff" stroke="none" />
      <rect x="35" y="22" width="10" height="17" rx="5" fill="#8b7aff" stroke="none" />
      <rect x="20" y="39" width="12" height="6" rx="3" fill="#7a65ed" stroke="none" />
      <circle cx="20" cy="25" r="1.5" fill="#8974ff" stroke="none" />
      <circle cx="28" cy="25" r="1.5" fill="#8974ff" stroke="none" />
    </g>
    <g v-else-if="name === 'chart'">
      <rect x="5" y="29" width="9" height="15" rx="2" fill="#a193ff" />
      <rect x="19" y="21" width="9" height="23" rx="2" fill="#8875ff" />
      <rect x="33" y="12" width="9" height="32" rx="2" fill="#7366f0" />
      <path d="m7 23 14-10 8 2L42 4m-8 0h8v8" stroke="#9888ff" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" />
    </g>
    <g v-else-if="name === 'rocket'">
      <path d="M21 14C29 4 41 4 44 4c0 3 0 15-10 23L23 34 14 25Z" fill="#8877ff" />
      <path d="m22 13-9 1c-5 1-8 6-9 12l10-1Zm12 14-1 9c-1 5-6 8-12 9l2-11Z" fill="#a197ff" />
      <circle cx="32" cy="16" r="4.5" fill="#e6e4ff" />
      <path d="M15 33c-6 0-8 7-9 10 4-1 10-3 10-9" fill="#a5bbff" />
      <path d="m14 27 8 8" stroke="#e9e7ff" stroke-width="3" stroke-linecap="round" />
    </g>
    <g v-else-if="name === 'puzzle'">
      <path d="M17 8c-2-7 13-7 11 0l-1 5h10v10l5-1c8-2 8 13 0 11l-5-1v11H26l1-5c2-8-13-8-11 0l1 5H6V32l5 1c8 2 8-13 0-11l-5 1V13h12Z" fill="#8d7aff" />
      <path d="M27 13h10v10l5-1c8-2 8 13 0 11l-5-1v11H26l1-5c1-4-2-6-5-6V13Z" fill="#7a68f1" />
    </g>
    <g v-else-if="name === 'heart'">
      <path d="M24 43C17 36 3 26 3 15 3 2 19 0 24 12 29 0 45 2 45 15c0 11-14 21-21 28Z" fill="#ff677e" />
      <path d="M24 43V12C29 0 45 2 45 15c0 11-14 21-21 28Z" fill="#ff526d" />
      <path d="M11 16c0-4 2-6 5-6" stroke="#ffebef" stroke-width="3" stroke-linecap="round" />
    </g>
  </svg>
</template>

<script setup lang="ts">
defineProps<{
  name: 'bolt' | 'coins' | 'models' | 'shield' | 'headset' | 'chart' | 'rocket' | 'puzzle' | 'heart'
}>()
</script>
