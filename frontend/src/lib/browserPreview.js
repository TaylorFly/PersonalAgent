import { onScopeDispose, ref, watch } from 'vue'
import { api } from '../api.js'

// 每个组件实例只对应一个 Bot 的一次任务执行。关闭或卸载时释放画面。
export function useBrowserPreview(props) {
  const opened = ref(false)
  const image = ref('')
  const failed = ref(false)

  function clear() {
    if (image.value) URL.revokeObjectURL(image.value)
    image.value = ''
  }
  onScopeDispose(clear)

  watch(() => opened.value && props.frame, async (frame, _, cleanup) => {
    failed.value = false
    if (!frame) return clear()
    const ctrl = new AbortController()
    cleanup(() => ctrl.abort())
    const blob = await api.preview(props.botId, frame.job, frame.epoch, ctrl.signal).catch(() => null)
    if (ctrl.signal.aborted) return
    // 新帧就绪后再替换，避免页面每更新一次就闪回加载提示。
    clear()
    if (blob) image.value = URL.createObjectURL(blob)
    else failed.value = true
  })
  return { opened, image, failed }
}
