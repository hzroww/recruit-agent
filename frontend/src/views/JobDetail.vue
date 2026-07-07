<template>
  <div class="job-detail-page">
    <div class="page-header">
      <el-page-header @back="goBack">
        <template #content>
          <span class="job-title">{{ job?.title }}</span>
          <el-tag
            v-if="job"
            :type="job.type === 'tech' ? 'primary' : 'info'"
            size="small"
            class="job-type-tag"
          >
            {{ job.type === 'tech' ? '技术岗' : '非技术岗' }}
          </el-tag>
        </template>
      </el-page-header>
    </div>

    <el-skeleton v-if="loadingJob" :rows="3" animated />

    <template v-else-if="job">
      <el-descriptions :column="1" border size="small" class="job-info">
        <el-descriptions-item label="岗位描述">{{ job.description }}</el-descriptions-item>
        <el-descriptions-item v-if="job.requirements" label="岗位要求">
          {{ job.requirements }}
        </el-descriptions-item>
        <el-descriptions-item v-if="job.responsibilities" label="岗位职责">
          {{ job.responsibilities }}
        </el-descriptions-item>
      </el-descriptions>

      <div class="status-bar">
        <el-alert
          v-if="!job.scoring_ready"
          title="正在分析岗位要求，分析完成后可上传候选人简历..."
          type="warning"
          show-icon
          :closable="false"
        />
        <el-alert
          v-else-if="candidates.length === 0"
          title="岗位分析完成，请上传候选人简历"
          type="info"
          show-icon
          :closable="false"
        />
        <el-alert
          v-else-if="candidates.some((c) => c.status === 'pending' || c.status === 'analyzing')"
          :title="`${candidates.filter((c) => c.status === 'completed').length}/${candidates.length} 个候选人评估完成`"
          type="warning"
          show-icon
          :closable="false"
        />
        <el-alert
          v-else-if="!candidates.some((c) => c.decision?.final_tier)"
          title="所有候选人评估完成，点击「开始决策」生成最终排名"
          type="success"
          show-icon
          :closable="false"
        >
          <template #default>
            <el-button type="primary" size="small" :loading="deciding" @click="handleDecide">
              开始决策
            </el-button>
          </template>
        </el-alert>
        <el-alert v-else :title="decidedAtTitle" type="success" show-icon :closable="false">
          <template #default>
            <el-button size="small" :loading="deciding" @click="handleDecide">重新决策</el-button>
          </template>
        </el-alert>
      </div>

      <el-tabs v-model="activeTab" class="job-tabs" @tab-change="handleTabChange">
        <el-tab-pane label="候选人" name="candidates">
          <div class="candidates-toolbar">
            <span class="candidate-total">共 {{ candidates.length }} 位候选人</span>
            <el-button type="primary" :icon="UploadFilled" @click="uploaderVisible = true">
              上传简历
            </el-button>
          </div>

          <el-table
            v-loading="loadingCandidates"
            :data="candidates"
            style="width: 100%"
            @row-click="openDetail"
          >
            <el-table-column prop="name" label="姓名" width="140" />
            <el-table-column prop="file_name" label="文件名" min-width="180" show-overflow-tooltip />
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag :type="statusTagType(row.status)" size="small">
                  {{ statusLabel(row.status) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="梯队" width="110">
              <template #default="{ row }">
                <el-tag :type="tierTagType(row.tier)" size="small">{{ tierLabel(row.tier) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="overall_score" label="综合评分" width="100" sortable />
            <el-table-column label="上传时间" width="170">
              <template #default="{ row }">{{ formatDateTime(row.uploaded_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="160" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" @click.stop="openDetail(row)">详情</el-button>
                <el-popconfirm
                  title="确定删除该候选人？"
                  confirm-button-text="删除"
                  @confirm="handleDelete(row)"
                >
                  <template #reference>
                    <el-button link type="danger" @click.stop>删除</el-button>
                  </template>
                </el-popconfirm>
              </template>
            </el-table-column>
          </el-table>

          <el-empty
            v-if="!loadingCandidates && candidates.length === 0"
            description="暂无候选人，点击“上传简历”开始"
          />
        </el-tab-pane>

        <el-tab-pane label="总览" name="report">
          <el-skeleton v-if="loadingReport" :rows="4" animated />
          <template v-else-if="report">
            <el-alert
              v-if="report.decision_pending"
              title="当前为加权分临时排名，点击上方按钮生成 AI 综合评估"
              type="info"
              show-icon
              :closable="false"
              class="report-summary"
            />
            <el-alert
              v-else
              :title="report.recommendation.summary"
              type="success"
              show-icon
              :closable="false"
              class="report-summary"
            />

            <el-row :gutter="16" class="tier-row">
              <el-col :span="8">
                <el-card shadow="never" class="tier-card tier-first">
                  <template #header>第一梯队</template>
                  <el-tag
                    v-for="name in report.recommendation.first_tier"
                    :key="name"
                    class="tier-name-tag"
                    type="success"
                    @click="openDetailByName(name)"
                  >
                    {{ name }}
                  </el-tag>
                  <span v-if="report.recommendation.first_tier.length === 0" class="empty-tier">无</span>
                </el-card>
              </el-col>
              <el-col :span="8">
                <el-card shadow="never" class="tier-card tier-second">
                  <template #header>第二梯队</template>
                  <el-tag
                    v-for="name in report.recommendation.second_tier"
                    :key="name"
                    class="tier-name-tag"
                    type="warning"
                    @click="openDetailByName(name)"
                  >
                    {{ name }}
                  </el-tag>
                  <span v-if="report.recommendation.second_tier.length === 0" class="empty-tier">无</span>
                </el-card>
              </el-col>
              <el-col :span="8">
                <el-card shadow="never" class="tier-card tier-third">
                  <template #header>第三梯队</template>
                  <el-tag
                    v-for="name in report.recommendation.third_tier"
                    :key="name"
                    class="tier-name-tag"
                    type="info"
                    @click="openDetailByName(name)"
                  >
                    {{ name }}
                  </el-tag>
                  <span v-if="report.recommendation.third_tier.length === 0" class="empty-tier">无</span>
                </el-card>
              </el-col>
            </el-row>

            <el-table :data="report.rankings" style="width: 100%; margin-top: 16px">
              <el-table-column prop="rank" label="排名" width="80" />
              <el-table-column prop="name" label="姓名" width="140" />
              <el-table-column label="简历匹配" width="100">
                <template #default="{ row }">{{ row.scores.resume_match }}</template>
              </el-table-column>
              <el-table-column label="技术深度" width="140">
                <template #default="{ row }">{{ row.scores.tech_depth || '—' }}</template>
              </el-table-column>
              <el-table-column label="综合评分" width="100">
                <template #default="{ row }">{{ row.scores.overall }}</template>
              </el-table-column>
              <el-table-column label="决策理由" min-width="180" show-overflow-tooltip>
                <template #default="{ row }">{{ row.rationale || '—' }}</template>
              </el-table-column>
              <el-table-column label="面试重点" min-width="200">
                <template #default="{ row }">
                  <el-tag
                    v-for="f in row.interview_focus"
                    :key="f"
                    size="small"
                    class="focus-tag"
                  >
                    {{ f }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="操作" width="100" fixed="right">
                <template #default="{ row }">
                  <el-button link type="primary" @click="openDetailByName(row.name)">查看详情</el-button>
                </template>
              </el-table-column>
            </el-table>
          </template>
          <el-empty v-else description="暂无数据" />
        </el-tab-pane>
      </el-tabs>
    </template>

    <ResumeUploader v-model:visible="uploaderVisible" :job-id="jobId" @uploaded="handleUploaded" />

    <CandidateDetailDrawer v-model:visible="drawerVisible" :candidate="selectedCandidate" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { UploadFilled } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as jobsApi from '../api/jobs'
import * as candidatesApi from '../api/candidates'
import ResumeUploader from '../components/ResumeUploader.vue'
import CandidateDetailDrawer from '../components/CandidateDetailDrawer.vue'
import type { Candidate, Job, Report } from '../types'

const props = defineProps<{ id: string }>()
const jobId = props.id

const router = useRouter()

const job = ref<Job | null>(null)
const loadingJob = ref(false)

const candidates = ref<Candidate[]>([])
const loadingCandidates = ref(false)

const report = ref<Report | null>(null)
const loadingReport = ref(false)

const activeTab = ref('candidates')
const uploaderVisible = ref(false)
const drawerVisible = ref(false)
const selectedCandidate = ref<Candidate | null>(null)
const deciding = ref(false)

const decidedAtTitle = computed(() => {
  const decidedAt = candidates.value.find((c) => c.decision?.decided_at)?.decision?.decided_at ?? ''
  return `决策完成 · ${decidedAt.slice(0, 10)}`
})

let pollTimer: ReturnType<typeof setInterval> | null = null

function goBack() {
  router.push({ name: 'job-list' })
}

async function loadJob() {
  loadingJob.value = true
  try {
    job.value = await jobsApi.getJob(jobId)
  } finally {
    loadingJob.value = false
  }
}

async function loadCandidates() {
  // 轮询时不设置 loading 状态，避免表格闪烁
  if (!pollTimer) {
    loadingCandidates.value = true
  }
  try {
    candidates.value = await candidatesApi.listCandidates(jobId)

    // 检查是否有未完成的评估
    const hasPending = candidates.value.some(
      (c: Candidate) => c.status === 'pending' || c.status === 'analyzing'
    )
    if (hasPending && !pollTimer) {
      pollTimer = setInterval(loadCandidates, 2000)
    } else if (!hasPending && pollTimer) {
      clearInterval(pollTimer)
      pollTimer = null
    }
  } finally {
    loadingCandidates.value = false
  }
}

async function loadReport() {
  loadingReport.value = true
  try {
    report.value = await jobsApi.getReport(jobId)
  } finally {
    loadingReport.value = false
  }
}

function handleTabChange(name: string | number) {
  if (name === 'report') {
    loadReport()
  }
}

function handleUploaded(_candidate: Candidate) {
  loadCandidates()
  if (activeTab.value === 'report') {
    loadReport()
  }
}

async function handleDecide() {
  try {
    await ElMessageBox.confirm(
      '将对所有已完成候选人进行综合评估，确定最终梯队和排名',
      '确认决策',
      { confirmButtonText: '开始决策', cancelButtonText: '取消', type: 'info' }
    )
  } catch {
    return
  }
  deciding.value = true
  try {
    await jobsApi.triggerDecision(jobId)
    ElMessage.success('决策完成')
    await loadCandidates()
    if (activeTab.value === 'report') {
      await loadReport()
    }
  } catch (e: any) {
    ElMessage.error(e.response?.data?.error || '决策失败，请重试')
  } finally {
    deciding.value = false
  }
}

async function handleDelete(row: Candidate) {
  try {
    await candidatesApi.deleteCandidate(jobId, String(row.id))
    ElMessage.success('已删除')
    loadCandidates()
    if (activeTab.value === 'report') {
      loadReport()
    }
  } catch (e: any) {
    ElMessage.error(e.response?.data?.error || '删除失败')
  }
}

function openDetail(row: Candidate) {
  selectedCandidate.value = row
  drawerVisible.value = true
}

function openDetailByName(name: string) {
  const candidate = candidates.value.find((c) => c.name === name)
  if (candidate) {
    openDetail(candidate)
  }
}

function tierLabel(tier: string) {
  return (
    ({ first: '第一梯队', second: '第二梯队', third: '第三梯队', pending: '待决策' } as Record<string, string>)[
      tier
    ] ??
    (tier || '待决策')
  )
}

function tierTagType(tier: string): 'success' | 'warning' | 'info' {
  return (
    ({ first: 'success', second: 'warning', third: 'info', pending: 'info' } as Record<string, 'success' | 'warning' | 'info'>)[
      tier
    ] ?? 'info'
  )
}

function statusLabel(status: string) {
  return ({ pending: '待处理', completed: '已完成', analyzing: '分析中', failed: '失败' } as Record<string, string>)[status] ?? status
}

function statusTagType(status: string): 'success' | 'warning' | 'danger' | 'info' {
  return (
    ({ pending: 'warning', completed: 'success', analyzing: 'warning', failed: 'danger' } as Record<
      string,
      'success' | 'warning' | 'danger'
    >)[status] ?? 'info'
  )
}

function formatDateTime(iso: string) {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

onMounted(async () => {
  await loadJob()
  await loadCandidates()
})

onUnmounted(() => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
})
</script>

<style scoped>
.job-detail-page {
  max-width: 1080px;
  margin: 0 auto;
}

.page-header {
  margin-bottom: 16px;
}

.job-title {
  font-size: 16px;
  font-weight: 600;
}

.job-type-tag {
  margin-left: 8px;
}

.job-info {
  margin-bottom: 16px;
}

.status-bar {
  margin-bottom: 16px;
}

.job-tabs {
  background: #fff;
  padding: 16px;
  border-radius: 4px;
}

.candidates-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.candidate-total {
  color: #606266;
  font-size: 13px;
}

.report-summary {
  margin-bottom: 16px;
}

.tier-row {
  margin-bottom: 8px;
}

.tier-card :deep(.el-card__header) {
  font-weight: 600;
  padding: 10px 16px;
}

.tier-name-tag {
  margin: 0 6px 6px 0;
  cursor: pointer;
}

.empty-tier {
  color: #c0c4cc;
  font-size: 13px;
}

.focus-tag {
  margin: 0 4px 4px 0;
}
</style>
