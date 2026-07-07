<template>
  <el-drawer
    :model-value="visible"
    :title="candidate ? `${candidate.name} · 评估详情` : '评估详情'"
    size="480px"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
  >
    <template v-if="candidate">
      <div class="summary-row">
        <el-tag :type="tierTagType(candidate.tier)" size="large">{{ tierLabel(candidate.tier) }}</el-tag>
        <span class="overall-score">综合评分 {{ candidate.overall_score }}</span>
        <span class="file-name">{{ candidate.file_name }}</span>
      </div>

      <el-divider content-position="left">简历评估</el-divider>
      <template v-if="candidate.assessment.resume">
        <div class="field-block" v-if="candidate.assessment.resume.dimension_scores?.length">
          <div class="field-label">维度评分</div>
          <div
            class="dimension-row"
            v-for="ds in candidate.assessment.resume.dimension_scores"
            :key="ds.id"
          >
            <span class="dim-name">{{ ds.name }}</span>
            <el-progress
              :percentage="ds.score"
              :color="progressColor(ds.score)"
              :stroke-width="6"
              style="flex: 1; margin: 0 8px"
            />
            <span class="dim-score">{{ ds.score }}</span>
          </div>
          <div class="weighted-total">
            <span class="field-label">加权总分</span>
            <span class="weighted-score">{{ candidate.assessment.resume.match_score }}</span>
          </div>
        </div>
        <div class="field-block" v-else>
          <div class="field-label">岗位匹配度</div>
          <el-progress
            :percentage="candidate.assessment.resume.match_score"
            :color="progressColor(candidate.assessment.resume.match_score)"
          />
        </div>
        <div class="field-block">
          <div class="field-label">技能</div>
          <el-tag
            v-for="skill in candidate.assessment.resume.skills"
            :key="skill"
            class="skill-tag"
            size="small"
          >
            {{ skill }}
          </el-tag>
        </div>
        <div class="field-block">
          <div class="field-label">教育背景</div>
          <div>{{ candidate.assessment.resume.education }}</div>
        </div>
        <div class="field-block" v-if="candidate.assessment.resume.experience.length">
          <div class="field-label">工作经历</div>
          <div v-for="(exp, idx) in candidate.assessment.resume.experience" :key="idx" class="experience-item">
            <div class="experience-title">{{ exp.title }} · {{ exp.company }}（{{ exp.duration }}）</div>
            <ul class="highlight-list">
              <li v-for="(h, i) in exp.highlights" :key="i">{{ h }}</li>
            </ul>
          </div>
        </div>
        <div class="field-block" v-if="candidate.assessment.resume.highlights.length">
          <div class="field-label">亮点</div>
          <ul class="highlight-list success">
            <li v-for="(h, i) in candidate.assessment.resume.highlights" :key="i">{{ h }}</li>
          </ul>
        </div>
        <div class="field-block" v-if="candidate.assessment.resume.concerns.length">
          <div class="field-label">疑点 / 风险</div>
          <ul class="highlight-list warning">
            <li v-for="(c, i) in candidate.assessment.resume.concerns" :key="i">{{ c }}</li>
          </ul>
        </div>
      </template>

      <el-divider content-position="left">面试策略</el-divider>
      <template v-if="candidate.assessment.interview">
        <div class="field-block">
          <div class="field-label">面试评分维度</div>
          <el-tag
            v-for="d in candidate.assessment.interview.score_dimensions"
            :key="d"
            class="skill-tag"
            type="info"
            size="small"
          >
            {{ d }}
          </el-tag>
        </div>
        <div class="field-block" v-if="candidate.assessment.interview.tech_questions.length">
          <div class="field-label">技术问题</div>
          <div
            v-for="(q, i) in candidate.assessment.interview.tech_questions"
            :key="i"
            class="question-item"
          >
            <el-tag size="small" effect="plain">{{ q.category }}</el-tag>
            <span>{{ q.question }}</span>
          </div>
        </div>
        <div class="field-block" v-if="candidate.assessment.interview.behavior_questions.length">
          <div class="field-label">行为问题</div>
          <div
            v-for="(q, i) in candidate.assessment.interview.behavior_questions"
            :key="i"
            class="question-item"
          >
            <el-tag size="small" effect="plain" type="warning">{{ q.category }}</el-tag>
            <span>{{ q.question }}</span>
          </div>
        </div>
      </template>

      <template v-if="candidate.assessment.tech_review">
        <el-divider content-position="left">技术审核</el-divider>
        <template v-if="candidate.assessment.tech_review.no_material">
          <el-empty description="无可评估材料" :image-size="80" />
        </template>
        <template v-else>
          <div class="field-block">
            <div class="field-label">技术栈匹配度</div>
            <div>{{ candidate.assessment.tech_review.tech_stack_match }}</div>
          </div>
          <div class="field-block">
            <div class="field-label">代码质量</div>
            <div>{{ candidate.assessment.tech_review.code_quality }}</div>
          </div>
          <div class="field-block">
            <div class="field-label">简历声称 vs 实际一致性</div>
            <div>{{ candidate.assessment.tech_review.consistency_analysis }}</div>
          </div>
          <div class="field-block">
            <div class="field-label">技术深度评级</div>
            <el-tag type="success">{{ candidate.assessment.tech_review.depth_rating }}</el-tag>
          </div>
        </template>
      </template>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import type { Candidate } from '../types'

defineProps<{
  visible: boolean
  candidate: Candidate | null
}>()

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
}>()

function tierLabel(tier: string) {
  return (
    { first: '第一梯队', second: '第二梯队', third: '第三梯队', pending: '待决策' } as Record<string, string>
  )[tier] ?? tier
}

function tierTagType(tier: string): 'success' | 'warning' | 'info' {
  return (
    ({ first: 'success', second: 'warning', third: 'info', pending: 'info' } as Record<string, 'success' | 'warning' | 'info'>)[
      tier
    ] ?? 'info'
  )
}

function progressColor(score: number) {
  if (score >= 80) return '#67c23a'
  if (score >= 60) return '#e6a23c'
  return '#f56c6c'
}
</script>

<style scoped>
.summary-row {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
}

.overall-score {
  font-size: 15px;
  font-weight: 600;
  color: #303133;
}

.file-name {
  margin-left: auto;
  font-size: 12px;
  color: #909399;
}

.field-block {
  margin-bottom: 16px;
}

.field-label {
  font-size: 13px;
  font-weight: 600;
  color: #606266;
  margin-bottom: 6px;
}

.skill-tag {
  margin: 0 6px 6px 0;
}

.dimension-row {
  display: flex;
  align-items: center;
  margin-bottom: 8px;
  font-size: 13px;
}

.dim-name {
  width: 120px;
  color: #606266;
  flex-shrink: 0;
}

.dim-score {
  width: 32px;
  text-align: right;
  font-weight: 600;
  color: #303133;
  flex-shrink: 0;
}

.weighted-total {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid #ebeef5;
}

.weighted-score {
  font-size: 16px;
  font-weight: 700;
  color: #303133;
}

.experience-item {
  margin-bottom: 10px;
}

.experience-title {
  font-size: 13px;
  font-weight: 500;
  color: #303133;
  margin-bottom: 4px;
}

.highlight-list {
  margin: 0;
  padding-left: 18px;
  font-size: 13px;
  color: #606266;
  line-height: 1.8;
}

.highlight-list.success li::marker {
  color: #67c23a;
}

.highlight-list.warning li::marker {
  color: #e6a23c;
}

.question-item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 13px;
  color: #606266;
  margin-bottom: 10px;
  line-height: 1.6;
}
</style>
