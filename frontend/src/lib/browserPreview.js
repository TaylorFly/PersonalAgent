import { api } from '../api.js'

export function browserPreview(botId, update) {
  let controller, image
  return {
    async load({ job, epoch }) {
      controller?.abort()
      controller = new AbortController()
      const { signal } = controller
      const blob = await api.preview(botId, job, epoch, signal).catch(() => null)
      if (signal.aborted) return
      // 新帧就绪前保留上一帧，避免连续刷新时闪烁。
      if (image) URL.revokeObjectURL(image)
      image = blob ? URL.createObjectURL(blob) : ''
      update(image)
    },
    close() {
      controller?.abort()
      if (image) URL.revokeObjectURL(image)
      image = ''
    },
  }
}
