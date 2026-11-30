<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import AuthCard from '../components/AuthCard.vue'
import { api, auth } from '../api'

const router = useRouter()

const account = ref('')
const password = ref('')
const confirm = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  if (!/^[A-Za-z0-9_]{3,32}$/.test(account.value.trim())) {
    error.value = '账号 3–32 位，字母、数字或下划线'
    return
  }
  if (password.value.length < 8) {
    error.value = '密码至少 8 位'
    return
  }
  if (password.value !== confirm.value) {
    error.value = '两次密码不一致'
    return
  }

  busy.value = true
  error.value = ''
  try {
    const name = account.value.trim()
    await api.register(name, password.value)
    const data = await api.login(name, password.value) // 注册完直接登录
    auth.save(data.token, name)
    router.replace('/chat')
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AuthCard title="注册">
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
          autocomplete="new-password"
        />
      </div>

      <div class="field">
        <label for="confirm">确认密码</label>
        <input
          id="confirm"
          v-model="confirm"
          class="input"
          type="password"
          autocomplete="new-password"
        />
      </div>

      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <button class="btn btn--block" :disabled="busy">
        {{ busy ? '创建中…' : '创建账号' }}
      </button>

      <p class="switch">已有账号？<RouterLink to="/login">登录</RouterLink></p>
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
