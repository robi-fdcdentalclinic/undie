package domain

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrConflict     = errors.New("resource already exists")
	ErrInvalidInput = errors.New("invalid input")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

const (
	SeverityInfo     = "INFO"
	SeverityMinor    = "MINOR"
	SeverityMajor    = "MAJOR"
	SeverityCritical = "CRITICAL"
	SeverityBlocker  = "BLOCKER"

	IssueTypeBug             = "BUG"
	IssueTypeVulnerability   = "VULNERABILITY"
	IssueTypeCodeSmell       = "CODE_SMELL"
	IssueTypeSecurityHotspot = "SECURITY_HOTSPOT"

	IssueStatusOpen      = "OPEN"
	IssueStatusConfirmed = "CONFIRMED"
	IssueStatusReopened  = "REOPENED"
	IssueStatusResolved  = "RESOLVED"
	IssueStatusClosed    = "CLOSED"
	IssueStatusDeferred  = "DEFERRED"

	ResolutionNone          = ""
	ResolutionFixed         = "FIXED"
	ResolutionFalsePositive = "FALSE-POSITIVE"
	ResolutionWontFix       = "WONTFIX"

	HotspotToReview = "TO_REVIEW"
	HotspotReviewed = "REVIEWED"

	QGStatusNone  = "NONE"
	QGStatusOK    = "OK"
	QGStatusError = "ERROR"

	TaskStatusPending    = "PENDING"
	TaskStatusInProgress = "IN_PROGRESS"
	TaskStatusSuccess    = "SUCCESS"
	TaskStatusFailed     = "FAILED"
	TaskStatusCanceled   = "CANCELED"
)

// ValidSeverities defines allowed issue severities.
var ValidSeverities = map[string]bool{
	SeverityInfo: true, SeverityMinor: true, SeverityMajor: true, SeverityCritical: true, SeverityBlocker: true,
}

// ValidIssueTypes defines allowed issue categories.
var ValidIssueTypes = map[string]bool{
	IssueTypeBug: true, IssueTypeVulnerability: true, IssueTypeCodeSmell: true, IssueTypeSecurityHotspot: true,
}

type User struct {
	ID           string    `json:"id"`
	Login        string    `json:"login"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	AuthProvider string    `json:"authProvider"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"createdAt"`
}

type UserToken struct {
	ID          string     `json:"id"`
	UserID      string     `json:"userId"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type QualityGate struct {
	ID         string                 `json:"id"`
	Name       string                 `json:"name"`
	IsDefault  bool                   `json:"isDefault"`
	Conditions []QualityGateCondition `json:"conditions"`
	CreatedAt  time.Time              `json:"createdAt"`
	UpdatedAt  time.Time              `json:"updatedAt"`
}

type QualityGateCondition struct {
	ID             string  `json:"id"`
	GateID         string  `json:"gateId"`
	MetricKey      string  `json:"metricKey"`
	Operator       string  `json:"operator"`
	ErrorThreshold float64 `json:"errorThreshold"`
}

type QualityGateConditionResult struct {
	MetricKey      string  `json:"metricKey"`
	Operator       string  `json:"operator"`
	ErrorThreshold float64 `json:"errorThreshold"`
	ActualValue    float64 `json:"actualValue"`
	Status         string  `json:"status"` // OK or ERROR
}

type QualityImpact struct {
	SoftwareQuality string `json:"softwareQuality"` // SECURITY, RELIABILITY, MAINTAINABILITY
	Severity        string `json:"severity"`        // HIGH, MEDIUM, LOW
}

type Rule struct {
	Key                 string          `json:"key" mod:"trim" validate:"required"`
	Name                string          `json:"name" mod:"trim" validate:"required"`
	Description         string          `json:"description" mod:"trim"`
	Severity            string          `json:"severity" mod:"trim" validate:"required"`
	IssueType           string          `json:"issueType" mod:"trim" validate:"required"`
	CleanCodeAttribute  string          `json:"cleanCodeAttribute" mod:"trim"`
	Impacts             []QualityImpact `json:"impacts"`
	WhyIssue            string          `json:"whyIssue,omitempty"`
	HowToFix            string          `json:"howToFix,omitempty"`
	NoncompliantExample string          `json:"noncompliantExample,omitempty"`
	CompliantExample    string          `json:"compliantExample,omitempty"`
	CWEIDs              []string        `json:"cweIds"`
	OWASPCategories     []string        `json:"owaspCategories"`
	Language            string          `json:"language"`
	Tags                []string        `json:"tags"`
	RemediationMinutes  int             `json:"remediationMinutes"`
	CreatedAt           time.Time       `json:"createdAt"`
}

type QualityProfile struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Language    string    `json:"language"`
	ParentID    *string   `json:"parentId,omitempty"`
	ParentName  string    `json:"parentName,omitempty"`
	IsDefault   bool      `json:"isDefault"`
	ActiveRules int       `json:"activeRules"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type QualityProfileExportRule struct {
	RuleKey          string  `json:"ruleKey"`
	Active           bool    `json:"active"`
	SeverityOverride *string `json:"severityOverride,omitempty"`
}

type QualityProfileExport struct {
	Name       string                     `json:"name" mod:"trim" validate:"required"`
	Language   string                     `json:"language" mod:"trim" validate:"required"`
	ParentName string                     `json:"parentName,omitempty" mod:"trim"`
	Rules      []QualityProfileExportRule `json:"rules"`
}

type ProjectQualityProfileAssignment struct {
	ProjectID   string `json:"projectId"`
	Language    string `json:"language"`
	ProfileID   string `json:"profileId"`
	ProfileName string `json:"profileName"`
}

type ProfileRule struct {
	ProfileID        string  `json:"profileId"`
	RuleKey          string  `json:"ruleKey"`
	SeverityOverride *string `json:"severityOverride,omitempty"`
	Active           bool    `json:"active"`
	Rule             *Rule   `json:"rule,omitempty"`
}

type Project struct {
	ID                 string             `json:"id"`
	Key                string             `json:"key"`
	Name               string             `json:"name"`
	Description        string             `json:"description"`
	Visibility         string             `json:"visibility"`
	DefaultBranch      string             `json:"defaultBranch"`
	QualityGateID      *string            `json:"qualityGateId,omitempty"`
	QualityGateName    string             `json:"qualityGateName,omitempty"`
	QualityGateStatus  string             `json:"qualityGateStatus"`
	NewCodePeriodType  string             `json:"newCodePeriodType"`
	NewCodePeriodValue string             `json:"newCodePeriodValue"`
	LastAnalysisAt     *time.Time         `json:"lastAnalysisAt,omitempty"`
	Metrics            map[string]float64 `json:"metrics,omitempty"`
	CreatedAt          time.Time          `json:"createdAt"`
	UpdatedAt          time.Time          `json:"updatedAt"`
}

type ProjectBranch struct {
	ID                string    `json:"id"`
	ProjectID         string    `json:"projectId"`
	Name              string    `json:"name"`
	IsMain            bool      `json:"isMain"`
	LastAnalysisID    *string   `json:"lastAnalysisId,omitempty"`
	QualityGateStatus string    `json:"qualityGateStatus"`
	PRNumber          string    `json:"prNumber,omitempty"`
	PRTargetBranch    string    `json:"prTargetBranch,omitempty"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type Analysis struct {
	ID                 string                       `json:"id"`
	ProjectID          string                       `json:"projectId"`
	BranchID           string                       `json:"branchId"`
	Revision           string                       `json:"revision"`
	Status             string                       `json:"status"`
	QualityGateStatus  string                       `json:"qualityGateStatus"`
	QualityGateDetails []QualityGateConditionResult `json:"qualityGateDetails"`
	CreatedAt          time.Time                    `json:"createdAt"`
}

type CETask struct {
	ID              string           `json:"id"`
	ProjectID       string           `json:"projectId"`
	ProjectKey      string           `json:"projectKey,omitempty"`
	ProjectName     string           `json:"projectName,omitempty"`
	BranchName      string           `json:"branchName"`
	TaskType        string           `json:"taskType"`
	Status          string           `json:"status"`
	Payload         json.RawMessage  `json:"-"`
	AnalysisID      *string          `json:"analysisId,omitempty"`
	ErrorMessage    string           `json:"errorMessage,omitempty"`
	ScanAttribution *ScanAttribution `json:"scanAttribution,omitempty"`
	SubmittedAt     time.Time        `json:"submittedAt"`
	StartedAt       *time.Time       `json:"startedAt,omitempty"`
	FinishedAt      *time.Time       `json:"finishedAt,omitempty"`
}

type Component struct {
	ID               string             `json:"id"`
	ProjectID        string             `json:"projectId"`
	BranchID         string             `json:"branchId"`
	Key              string             `json:"key"`
	Path             string             `json:"path"`
	Name             string             `json:"name"`
	Qualifier        string             `json:"qualifier"`
	Language         string             `json:"language"`
	SourceText       string             `json:"-"`
	LinesCount       int                `json:"linesCount"`
	CoveredLines     []int              `json:"coveredLines"`
	UncoveredLines   []int              `json:"uncoveredLines"`
	DuplicatedLines  []int              `json:"duplicatedLines"`
	DuplicatedBlocks []DuplicatedBlock  `json:"duplicatedBlocks"`
	Measures         map[string]float64 `json:"measures,omitempty"`
}

type DuplicatedBlock struct {
	StartLine       int    `json:"startLine"`
	EndLine         int    `json:"endLine"`
	TargetPath      string `json:"targetPath"`
	TargetStartLine int    `json:"targetStartLine"`
	TargetEndLine   int    `json:"targetEndLine"`
}

type BranchComparison struct {
	ProjectKey   string             `json:"projectKey"`
	SourceBranch string             `json:"sourceBranch"`
	TargetBranch string             `json:"targetBranch"`
	Source       map[string]float64 `json:"source"`
	Target       map[string]float64 `json:"target"`
	Delta        map[string]float64 `json:"delta"`
}

type Measure struct {
	MetricKey string  `json:"metricKey"`
	ValueNum  float64 `json:"valueNum"`
	ValueText string  `json:"valueText,omitempty"`
}

type Issue struct {
	ID                 string          `json:"id"`
	ProjectID          string          `json:"projectId"`
	ProjectKey         string          `json:"projectKey,omitempty"`
	BranchID           string          `json:"branchId"`
	ComponentID        *string         `json:"componentId,omitempty"`
	FilePath           string          `json:"filePath"`
	RuleKey            string          `json:"ruleKey"`
	RuleName           string          `json:"ruleName,omitempty"`
	IssueType          string          `json:"issueType"`
	Severity           string          `json:"severity"`
	CleanCodeAttribute string          `json:"cleanCodeAttribute"`
	Impacts            []QualityImpact `json:"impacts"`
	Status             string          `json:"status"`
	Resolution         string          `json:"resolution"`
	HotspotStatus      string          `json:"hotspotStatus,omitempty"`
	Message            string          `json:"message"`
	Line               int             `json:"line"`
	StartCol           int             `json:"startCol"`
	EndCol             int             `json:"endCol"`
	EffortMinutes      int             `json:"effortMinutes"`
	AssigneeID         *string         `json:"assigneeId,omitempty"`
	AssigneeLogin      string          `json:"assigneeLogin,omitempty"`
	Author             string          `json:"author,omitempty"`
	Fingerprint        string          `json:"fingerprint"`
	FirstAnalysisID    *string         `json:"firstAnalysisId,omitempty"`
	LastAnalysisID     *string         `json:"lastAnalysisId,omitempty"`
	CreatedAt          time.Time       `json:"createdAt"`
	UpdatedAt          time.Time       `json:"updatedAt"`
}

type IssueChangelogEntry struct {
	ID         string    `json:"id"`
	IssueID    string    `json:"issueId"`
	ActorLogin string    `json:"actorLogin"`
	Field      string    `json:"field"`
	OldValue   string    `json:"oldValue"`
	NewValue   string    `json:"newValue"`
	CreatedAt  time.Time `json:"createdAt"`
}

type IssueFacets struct {
	Types      map[string]int `json:"types"`
	Severities map[string]int `json:"severities"`
	Statuses   map[string]int `json:"statuses"`
}

type IssueComment struct {
	ID          string    `json:"id"`
	IssueID     string    `json:"issueId"`
	AuthorID    *string   `json:"authorId,omitempty"`
	AuthorLogin string    `json:"authorLogin"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Webhook struct {
	ID        string    `json:"id"`
	ProjectID *string   `json:"projectId,omitempty"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	HasSecret bool      `json:"hasSecret"`
	Secret    string    `json:"-"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
}

type WebhookDelivery struct {
	ID           string          `json:"id"`
	WebhookID    string          `json:"webhookId"`
	ProjectID    string          `json:"projectId"`
	AnalysisID   *string         `json:"analysisId,omitempty"`
	StatusCode   int             `json:"statusCode"`
	Payload      json.RawMessage `json:"payload"`
	ResponseBody string          `json:"responseBody"`
	Success      bool            `json:"success"`
	DeliveredAt  time.Time       `json:"deliveredAt"`
}

type SCMIntegration struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Provider  string    `json:"provider"`
	RepoSlug  string    `json:"repoSlug"`
	APIURL    string    `json:"apiUrl"`
	HasToken  bool      `json:"hasToken"`
	Token     string    `json:"-"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
}

type ProjectPermission struct {
	ProjectID  string `json:"projectId"`
	UserID     string `json:"userId"`
	UserLogin  string `json:"userLogin"`
	UserName   string `json:"userName"`
	Permission string `json:"permission"`
}

type Portfolio struct {
	ID          string             `json:"id"`
	Key         string             `json:"key"`
	Name        string             `json:"name"`
	Kind        string             `json:"kind,omitempty"`
	Description string             `json:"description"`
	Projects    []Project          `json:"projects"`
	Metrics     map[string]float64 `json:"metrics"`
	Status      string             `json:"status"`
	CreatedAt   time.Time          `json:"createdAt"`
	UpdatedAt   time.Time          `json:"updatedAt"`
}

type OAuthProvider struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	DisplayName    string    `json:"displayName"`
	ProviderType   string    `json:"providerType"`
	AuthURL        string    `json:"authUrl"`
	TokenURL       string    `json:"tokenUrl"`
	UserinfoURL    string    `json:"userinfoUrl"`
	ClientID       string    `json:"clientId"`
	HasSecret      bool      `json:"hasSecret"`
	ClientSecret   string    `json:"-"`
	Scopes         string    `json:"scopes"`
	LoginField     string    `json:"loginField"`
	NameField      string    `json:"nameField"`
	EmailField     string    `json:"emailField"`
	RoleField      string    `json:"roleField"`
	AdminRoleValue string    `json:"adminRoleValue"`
	GroupsField    string    `json:"groupsField"`
	UsePKCE        bool      `json:"usePkce"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"createdAt"`
}

type AuditLog struct {
	ID         string          `json:"id"`
	ActorLogin string          `json:"actorLogin"`
	Action     string          `json:"action"`
	TargetType string          `json:"targetType"`
	TargetID   string          `json:"targetId"`
	Details    json.RawMessage `json:"details"`
	CreatedAt  time.Time       `json:"createdAt"`
}

type UserGroup struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Members     []string  `json:"members"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ProjectGroupPermission struct {
	ProjectID  string `json:"projectId"`
	GroupID    string `json:"groupId"`
	GroupName  string `json:"groupName"`
	Permission string `json:"permission"`
}

type PermissionTemplateEntry struct {
	ID         string `json:"id"`
	TemplateID string `json:"templateId"`
	TargetType string `json:"targetType"`
	TargetName string `json:"targetName"`
	Permission string `json:"permission"`
}

type PermissionTemplate struct {
	ID                string                    `json:"id"`
	Name              string                    `json:"name"`
	ProjectKeyPattern string                    `json:"projectKeyPattern"`
	Description       string                    `json:"description"`
	Entries           []PermissionTemplateEntry `json:"entries"`
	CreatedAt         time.Time                 `json:"createdAt"`
}

type Notification struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

// ScanAttribution records who/what submitted an analysis (e.g. Hunter, CI agent, CLI).
type ScanAttribution struct {
	Agent      string `json:"agent,omitempty" mod:"trim"`
	AgentID    string `json:"agentId,omitempty" mod:"trim"`
	HunterID   string `json:"hunterId,omitempty" mod:"trim"`
	Trigger    string `json:"trigger,omitempty" mod:"trim"`
	Repository string `json:"repository,omitempty" mod:"trim"`
}

// ReportPayload is the canonical analysis submission payload processed by the Compute Engine.
type ReportPayload struct {
	ProjectKey     string             `json:"projectKey" mod:"trim" validate:"required"`
	ProjectName    string             `json:"projectName,omitempty" mod:"trim"`
	Branch         string             `json:"branch,omitempty" mod:"trim"`
	Revision       string             `json:"revision,omitempty" mod:"trim"`
	PRNumber       string             `json:"prNumber,omitempty" mod:"trim"`
	PRTargetBranch string             `json:"prTargetBranch,omitempty" mod:"trim"`
	Attribution    *ScanAttribution   `json:"attribution,omitempty"`
	BOM            json.RawMessage    `json:"bom,omitempty"`
	Architecture   *ArchOrgModelInput `json:"architecture,omitempty"`
	Files          []ReportFile       `json:"files,omitempty"`
	Issues         []ReportIssue      `json:"issues,omitempty"`
	Metrics        map[string]float64 `json:"metrics,omitempty"`
}

type CBOMReport struct {
	ID                string         `json:"id"`
	ProjectID         string         `json:"projectId"`
	BranchID          string         `json:"branchId"`
	SnapshotID        string         `json:"snapshotId,omitempty"`
	BOMFormat         string         `json:"bomFormat"`
	SpecVersion       string         `json:"specVersion"`
	SerialNumber      string         `json:"serialNumber,omitempty"`
	ComponentCount    int            `json:"componentCount"`
	CryptoAssetCount  int            `json:"cryptoAssetCount"`
	AlgorithmsSummary map[string]int `json:"algorithmsSummary"`
	CreatedAt         time.Time      `json:"createdAt"`
}

type SCAAlert struct {
	ID             string     `json:"id"`
	ProjectID      string     `json:"projectId"`
	BranchID       string     `json:"branchId"`
	SnapshotID     string     `json:"snapshotId,omitempty"`
	PackageName    string     `json:"packageName"`
	PackageVersion string     `json:"packageVersion"`
	PURL           string     `json:"purl,omitempty"`
	CVEID          string     `json:"cveId"`
	CWEIDs         []string   `json:"cweIds"`
	CASACategory   string     `json:"casaCategory,omitempty"`
	Severity       string     `json:"severity"`
	Status         string     `json:"status"`
	PRNumber       string     `json:"prNumber,omitempty"`
	PRBranch       string     `json:"prBranch,omitempty"`
	PRTarget       string     `json:"prTarget,omitempty"`
	Description    string     `json:"description,omitempty"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type SCATTRHistoryPoint struct {
	ID                  string    `json:"id"`
	RecordedAt          time.Time `json:"recordedAt"`
	WindowDays          int       `json:"windowDays"`
	AvgTTRHours         float64   `json:"avgTTRHours"`
	RecentResolvedCount int       `json:"recentResolvedCount"`
	RecentAvgTTRHours   float64   `json:"recentAvgTTRHours"`
}

type ResolutionHistory struct {
	ProjectKey          string    `json:"projectKey"`
	Branch              string    `json:"branch"`
	WindowDays          int       `json:"windowDays"`
	Since               time.Time `json:"since"`
	TotalResolved       int       `json:"totalResolved"`
	WindowResolved      int       `json:"windowResolved"`
	AvgMTTRHours        float64   `json:"avgMttrHours"`
	WindowAvgMTTRHours  float64   `json:"windowAvgMttrHours"`
	MedianMTTRHours     float64   `json:"medianMttrHours"`
	OpenCount           int       `json:"openCount"`
	DeferredCount       int       `json:"deferredCount"`
}

type IssueCountLatest struct {
	BranchID       string    `json:"branchId"`
	ProjectID      string    `json:"projectId"`
	OpenCount      int       `json:"openCount"`
	ConfirmedCount int       `json:"confirmedCount"`
	ReopenedCount  int       `json:"reopenedCount"`
	DeferredCount  int       `json:"deferredCount"`
	ResolvedCount  int       `json:"resolvedCount"`
	ClosedCount    int       `json:"closedCount"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type PortfolioHistoryPoint struct {
	ID            string    `json:"id"`
	PortfolioID   string    `json:"portfolioId"`
	RecordedAt    time.Time `json:"recordedAt"`
	OpenCount     int       `json:"openCount"`
	ResolvedCount int       `json:"resolvedCount"`
	DeferredCount int       `json:"deferredCount"`
	BlockerCount  int       `json:"blockerCount"`
	CriticalCount int       `json:"criticalCount"`
}

type ArchOrgModelInput struct {
	ModelVersion string   `json:"modelVersion,omitempty"`
	Modules      []string `json:"modules,omitempty"`
	Dependencies [][2]string `json:"dependencies,omitempty"`
	Cycles       [][]string  `json:"cycles,omitempty"`
}

type ArchOrgModel struct {
	ID              string          `json:"id"`
	ProjectID       string          `json:"projectId"`
	BranchID        string          `json:"branchId"`
	SnapshotID      string          `json:"snapshotId,omitempty"`
	ModelVersion    string          `json:"modelVersion"`
	ModuleCount     int             `json:"moduleCount"`
	DependencyCount int             `json:"dependencyCount"`
	CycleCount      int             `json:"cycleCount"`
	ModelJSON       json.RawMessage `json:"modelJson,omitempty"`
	CreatedAt       time.Time       `json:"createdAt"`
}

type CWETop25Entry struct {
	Rank       int    `json:"rank"`
	CWEID      string `json:"cweId"`
	Name       string `json:"name"`
	IssueCount int    `json:"issueCount"`
	SCACount   int    `json:"scaCount"`
	TotalCount int    `json:"totalCount"`
}

type CWETop25Report struct {
	ProjectKey   string          `json:"projectKey"`
	Branch       string          `json:"branch"`
	Year         int             `json:"year"`
	GeneratedAt  time.Time       `json:"generatedAt"`
	TotalMatched int             `json:"totalMatched"`
	Entries      []CWETop25Entry `json:"entries"`
}

type ReportFile struct {
	Path              string            `json:"path"`
	Language          string            `json:"language,omitempty"`
	Content           string            `json:"content,omitempty"`
	ContentHash       string            `json:"contentHash,omitempty"`
	Lines             int               `json:"lines,omitempty"`
	Complexity        int               `json:"complexity,omitempty"`
	Coverage          float64           `json:"coverage,omitempty"`
	HasCoverage       bool              `json:"hasCoverage,omitempty"`
	CoveredLines      []int             `json:"coveredLines,omitempty"`
	UncoveredLines    []int             `json:"uncoveredLines,omitempty"`
	DuplicatedLines   []int             `json:"duplicatedLines,omitempty"`
	DuplicatedBlocks  []DuplicatedBlock `json:"duplicatedBlocks,omitempty"`
	DuplicatedDensity float64           `json:"duplicatedDensity,omitempty"`
	LineAuthors       map[int]string    `json:"lineAuthors,omitempty"`
}

type ReportIssue struct {
	RuleKey       string `json:"ruleKey"`
	RuleName      string `json:"ruleName,omitempty"`
	RuleDesc      string `json:"ruleDescription,omitempty"`
	Severity      string `json:"severity,omitempty"`
	Type          string `json:"type,omitempty"`
	Language      string `json:"language,omitempty"`
	FilePath      string `json:"filePath"`
	Line          int    `json:"line"`
	StartCol      int    `json:"startCol,omitempty"`
	EndCol        int    `json:"endCol,omitempty"`
	Message       string `json:"message"`
	EffortMinutes int      `json:"effortMinutes,omitempty"`
	Author        string   `json:"author,omitempty"`
	Fingerprint   string   `json:"fingerprint,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}
