export type Severity = 'INFO' | 'MINOR' | 'MAJOR' | 'CRITICAL' | 'BLOCKER'
export type IssueType = 'BUG' | 'VULNERABILITY' | 'CODE_SMELL' | 'SECURITY_HOTSPOT'
export type QGStatus = 'NONE' | 'OK' | 'ERROR'

export interface User {
  id: string
  login: string
  name: string
  email: string
  role: 'admin' | 'user'
  authProvider?: string
  active: boolean
  createdAt: string
}

export interface UserToken {
  id: string
  userId: string
  name: string
  tokenPrefix: string
  expiresAt?: string
  lastUsedAt?: string
  createdAt: string
}

export interface QualityGateCondition {
  id: string
  gateId: string
  metricKey: string
  operator: 'GT' | 'LT'
  errorThreshold: number
}

export interface QualityGate {
  id: string
  name: string
  isDefault: boolean
  conditions: QualityGateCondition[]
  createdAt: string
  updatedAt: string
}

export interface QualityGateConditionResult {
  metricKey: string
  operator: 'GT' | 'LT'
  errorThreshold: number
  actualValue: number
  status: 'OK' | 'ERROR'
}

export interface Project {
  id: string
  key: string
  name: string
  description: string
  visibility: 'public' | 'private'
  defaultBranch: string
  qualityGateId?: string
  qualityGateName?: string
  qualityGateStatus: QGStatus
  newCodePeriodType: 'PREVIOUS_VERSION' | 'NUMBER_OF_DAYS' | 'REFERENCE_BRANCH'
  newCodePeriodValue: string
  lastAnalysisAt?: string
  metrics?: Record<string, number>
  createdAt: string
  updatedAt: string
}

export interface ProjectBranch {
  id: string
  projectId: string
  name: string
  isMain: boolean
  lastAnalysisId?: string
  qualityGateStatus: QGStatus
  prNumber?: string
  prTargetBranch?: string
  updatedAt: string
}

export interface Analysis {
  id: string
  projectId: string
  branchId: string
  revision: string
  status: 'SUCCESS' | 'FAILED'
  qualityGateStatus: QGStatus
  qualityGateDetails: QualityGateConditionResult[]
  createdAt: string
}

export interface DuplicatedBlock {
  startLine: number
  endLine: number
  targetPath: string
  targetStartLine: number
  targetEndLine: number
}

export interface BranchComparison {
  projectKey: string
  sourceBranch: string
  targetBranch: string
  source: Record<string, number>
  target: Record<string, number>
  delta: Record<string, number>
}

export interface Component {
  id: string
  projectId: string
  branchId: string
  key: string
  path: string
  name: string
  qualifier: 'TRK' | 'DIR' | 'FIL'
  language: string
  linesCount: number
  coveredLines: number[]
  uncoveredLines: number[]
  duplicatedLines: number[]
  duplicatedBlocks?: DuplicatedBlock[]
  measures?: Record<string, number>
}

export interface SCMIntegration {
  id: string
  projectId: string
  provider: 'github' | 'gitlab' | 'bitbucket' | 'azure_devops'
  repoSlug: string
  apiUrl: string
  hasToken: boolean
  active: boolean
  createdAt: string
}

export interface MeasureHistoryPoint {
  analysisId: string
  date: string
  qualityGateStatus: QGStatus
  metrics: Record<string, number>
}

export interface ProjectPermission {
  projectId: string
  userId: string
  userLogin: string
  userName: string
  permission: 'browse' | 'scan' | 'issueadmin' | 'admin'
}

export interface Portfolio {
  id: string
  key: string
  name: string
  kind?: 'portfolio' | 'application'
  description: string
  projects: Project[]
  metrics: Record<string, number>
  status: QGStatus
  createdAt: string
  updatedAt: string
}

export interface OAuthProvider {
  id?: string
  name: string
  displayName: string
  providerType: 'custom_oauth2' | 'oidc' | 'github' | 'gitlab' | 'saml'
  authUrl: string
  tokenUrl: string
  userinfoUrl: string
  clientId: string
  hasSecret?: boolean
  scopes: string
  loginField: string
  nameField: string
  emailField: string
  roleField: string
  adminRoleValue: string
  groupsField?: string
  usePkce: boolean
  enabled: boolean
}

export interface AuditLog {
  id: string
  actorLogin: string
  action: string
  targetType: string
  targetId: string
  details: unknown
  createdAt: string
}

export interface UserGroup {
  id: string
  name: string
  description: string
  members: string[]
  createdAt: string
}

export interface ProjectGroupPermission {
  projectId: string
  groupId: string
  groupName: string
  permission: 'browse' | 'scan' | 'issueadmin' | 'admin'
}

export interface PermissionTemplateEntry {
  id: string
  templateId: string
  targetType: 'user' | 'group'
  targetName: string
  permission: 'browse' | 'scan' | 'issueadmin' | 'admin'
}

export interface PermissionTemplate {
  id: string
  name: string
  projectKeyPattern: string
  description: string
  entries: PermissionTemplateEntry[]
  createdAt: string
}

export interface Notification {
  id: string
  userId: string
  kind: string
  title: string
  body: string
  link: string
  read: boolean
  createdAt: string
}

export interface QualityImpact {
  softwareQuality: 'SECURITY' | 'RELIABILITY' | 'MAINTAINABILITY'
  severity: 'HIGH' | 'MEDIUM' | 'LOW'
}

export interface Issue {
  id: string
  projectId: string
  projectKey?: string
  branchId: string
  componentId?: string
  filePath: string
  ruleKey: string
  ruleName?: string
  issueType: IssueType
  severity: Severity
  cleanCodeAttribute?: string
  impacts?: QualityImpact[]
  status: 'OPEN' | 'CONFIRMED' | 'REOPENED' | 'RESOLVED' | 'CLOSED' | 'DEFERRED'
  resolution: string
  hotspotStatus?: 'TO_REVIEW' | 'REVIEWED' | ''
  message: string
  line: number
  startCol: number
  endCol: number
  effortMinutes: number
  assigneeId?: string
  assigneeLogin?: string
  author?: string
  fingerprint: string
  createdAt: string
  updatedAt: string
}

export interface IssueChangelogEntry {
  id: string
  issueId: string
  actorLogin: string
  field: string
  oldValue: string
  newValue: string
  createdAt: string
}

export interface IssueFacets {
  types: Record<string, number>
  severities: Record<string, number>
  statuses: Record<string, number>
}

export interface IssueComment {
  id: string
  issueId: string
  authorId?: string
  authorLogin: string
  body: string
  createdAt: string
}

export interface Rule {
  key: string
  name: string
  description: string
  severity: Severity
  issueType: IssueType
  cleanCodeAttribute?: string
  impacts?: QualityImpact[]
  whyIssue?: string
  howToFix?: string
  noncompliantExample?: string
  compliantExample?: string
  cweIds?: string[]
  owaspCategories?: string[]
  language: string
  tags: string[]
  remediationMinutes: number
  createdAt: string
}

export interface QualityProfile {
  id: string
  name: string
  language: string
  parentId?: string
  parentName?: string
  isDefault: boolean
  activeRules: number
  createdAt: string
  updatedAt: string
}

export interface ProjectQualityProfileAssignment {
  projectId: string
  language: string
  profileId: string
  profileName: string
}

export interface ProfileRule {
  profileId: string
  ruleKey: string
  severityOverride?: Severity
  active: boolean
  rule?: Rule
}

export interface ScanAttribution {
  agent?: string
  agentId?: string
  hunterId?: string
  trigger?: string
  repository?: string
}

export interface CETask {
  id: string
  projectId: string
  projectKey?: string
  projectName?: string
  branchName: string
  taskType: string
  status: 'PENDING' | 'IN_PROGRESS' | 'SUCCESS' | 'FAILED' | 'CANCELED'
  analysisId?: string
  errorMessage?: string
  scanAttribution?: ScanAttribution
  submittedAt: string
  startedAt?: string
  finishedAt?: string
}

export interface Webhook {
  id: string
  projectId?: string
  name: string
  url: string
  hasSecret: boolean
  active: boolean
  createdAt: string
}

export interface WebhookDelivery {
  id: string
  webhookId: string
  projectId: string
  analysisId?: string
  statusCode: number
  payload: unknown
  responseBody: string
  success: boolean
  deliveredAt: string
}

export interface SCAAlert {
  id: string
  packageName: string
  packageVersion: string
  purl?: string
  cveId: string
  cweIds: string[]
  casaCategory?: string
  severity: Severity
  status: 'OPEN' | 'RESOLVED' | 'DISMISSED'
  prNumber?: string
  prBranch?: string
  prTarget?: string
  description?: string
  createdAt: string
}

export interface CBOMReport {
  id: string
  bomFormat: string
  specVersion: string
  serialNumber?: string
  componentCount: number
  cryptoAssetCount: number
  algorithmsSummary: Record<string, number>
  createdAt: string
}

export interface ResolutionHistory {
  projectKey: string
  branch: string
  windowDays: number
  since: string
  totalResolved: number
  windowResolved: number
  avgMttrHours: number
  windowAvgMttrHours: number
  medianMttrHours: number
  openCount: number
  deferredCount: number
}

export interface CWETop25Entry {
  rank: number
  cweId: string
  name: string
  issueCount: number
  scaCount: number
  totalCount: number
}

export interface CWETop25Report {
  projectKey: string
  branch: string
  year: number
  generatedAt: string
  totalMatched: number
  entries: CWETop25Entry[]
}

export interface PortfolioHistoryPoint {
  id: string
  portfolioId: string
  recordedAt: string
  openCount: number
  resolvedCount: number
  deferredCount: number
  blockerCount: number
  criticalCount: number
}

export interface SCATTRPoint {
  id: string
  recordedAt: string
  windowDays: number
  avgTtrHours: number
  recentResolvedCount: number
  recentAvgTtrHours: number
}

export interface ArchOrgModel {
  id: string
  modelVersion: string
  moduleCount: number
  dependencyCount: number
  cycleCount: number
  createdAt: string
}
