<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { uploadCandidate } from '../api/candidates'

const props = defineProps<{
  visible: boolean
  jobId: string
}>()

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void
  (e: 'uploaded', candidate: any): void
}>()

const name = ref('')
const resumeText = ref('')
const submitting = ref(false)

const handleSubmit = async () => {
  if (!name.value.trim()) {
    ElMessage.warning('请输入候选人姓名')
    return
  }
  if (!resumeText.value.trim()) {
    ElMessage.warning('请输入简历内容')
    return
  }
  submitting.value = true
  try {
    const candidate = await uploadCandidate(
      props.jobId,
      resumeText.value.trim(),
      name.value.trim() || undefined,
    )
    ElMessage.success('简历提交成功，正在分析...')
    emit('uploaded', candidate)
    handleClose()
  } catch (e: any) {
    ElMessage.error(e.response?.data?.error || '提交失败')
  } finally {
    submitting.value = false
  }
}

const handleClose = () => {
  name.value = ''
  resumeText.value = ''
  emit('update:visible', false)
}
</script>

<template>
  <el-dialog
    :model-value="visible"
    title="提交候选人简历"
    width="600px"
    @close="handleClose"
  >
    <el-form label-width="80px">
      <el-form-item label="候选人姓名" required>
        <el-input v-model="name" placeholder="请输入候选人姓名" maxlength="50" />
      </el-form-item>
      <el-form-item label="简历内容">
        <el-input
          v-model="resumeText"
          type="textarea"
          :rows="15"
          placeholder="请粘贴候选人简历全文..."
        />
      </el-form-item>
    </el-form>

    <template #footer>
      <el-button @click="handleClose">取消</el-button>
      <el-button type="primary" :loading="submitting" @click="handleSubmit">
        提交并分析
      </el-button>
    </template>
  </el-dialog>
</template>
