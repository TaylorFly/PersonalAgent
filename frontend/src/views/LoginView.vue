<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AuthCard from '../components/AuthCard.vue'
import { api, auth } from '../api'

const router = useRouter()
const route = useRoute()

const account = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  if (!account.value.trim() || !password.value) {
    error.value = '请填写账号和密码'
    return
  }

  busy.value = true
  error.value = ''
  try {
    const data = await api.login(account.value.trim(), password.value)
    auth.save(data.token, account.value.trim())
    const next = String(route.query.next || '')
    router.replace(next.startsWith('/') ? next : '/chat')
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AuthCard title="登录">
    <form class="form" @submit.prevent="submit">
      <div class="field">
        <label for="account">账号</label>
        <input id="account" v-model="account" class="input" autocomplete="username" />
      </div>

      <div class="field">
        <label for="password">密码</label>
        <input
          id="password"
          v-model="password"
          class="input"
          type="password"
          autocomplete="current-password"
        />
      </div>

      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <button class="btn btn--block" :disabled="busy">
        {{ busy ? '登录中…' : '登录' }}
      </button>

      <p class="switch">没有账号？<RouterLink to="/register">注册</RouterLink></p>
    </form>
  </AuthCard>
</template>

<style scoped>
.form {
  display: grid;
  gap: 14px;
}
.switch {
  font-size: 13px;
  color: var(--dim);
  text-align: center;
}
.switch a {
  color: var(--text);
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
