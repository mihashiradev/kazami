// Package audit writes the change log of an organization.
package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Actions. The UI translates them by the key settings.audit.<action>.
const (
	SetupDone          = "setupDone"
	Login              = "login"
	LoginFailed        = "loginFailed"
	Logout             = "logout"
	SessionRevoked     = "sessionRevoked"
	ChangePassword     = "changePassword"
	ResetPassword      = "resetPassword"
	EnableMFA          = "enableMfa"
	DisableMFA         = "disableMfa"
	NewRecoveryCodes   = "newRecoveryCodes"
	InviteUser         = "inviteUser"
	ResendInvite       = "resendInvite"
	RevokeInvite       = "revokeInvite"
	AcceptInvite       = "acceptInvite"
	SetRole            = "setRole"
	DisableUser        = "disableUser"
	EnableUser         = "enableUser"
	RemoveUser         = "removeUser"
	LeaveOrg           = "leaveOrg"
	ResetMFA           = "resetMfa"
	CreateRole         = "createRole"
	UpdateRole         = "updateRole"
	RemoveRole         = "removeRole"
	CreateOrg          = "createOrg"
	OrgChanged         = "orgChanged"
	CreateProject      = "createProject"
	UpdateProject      = "updateProject"
	RemoveProject      = "removeProject"
	AddToProject       = "addToProject"
	SetProjectRole     = "setProjectRole"
	RemoveFromProject  = "removeFromProject"
	SSOChanged         = "ssoChanged"
	SSOSecret          = "ssoSecret"
	SSOTested          = "ssoTested"
	SSOFailed          = "ssoFailed"
	SSOLinked          = "ssoLinked"
	SSOUserCreated     = "ssoUserCreated"
	CreateToken        = "createToken"
	RevokeToken        = "revokeToken"
	SecurityChanged    = "securityChanged"
	IPAllowlistChanged = "ipAllowlistChanged"
	RetentionChanged   = "retentionChanged"
	CreateIngestKey    = "createIngestKey"
	RevokeIngestKey    = "revokeIngestKey"
	RemoveIngestKey    = "removeIngestKey"
	RemoveHost         = "removeHost"
	MoveHost           = "moveHost"
	RenameCluster      = "renameCluster"
	RemoveCluster      = "removeCluster"
	HostLogs           = "hostLogs"
	StartContainer     = "startContainer"
	StopContainer      = "stopContainer"
	RestartContainer   = "restartContainer"
	JoinServices       = "joinServices"
	SplitServices      = "splitServices"
	ServiceType        = "serviceType"
	LinkSource         = "linkSource"
	// ContainerActionFailed follows one of the three.
	ContainerActionFailed = "containerActionFailed"
	CreateRule            = "createRule"
	UpdateRule            = "updateRule"
	RemoveRule            = "removeRule"
	AckAlert              = "ackAlert"
	UnackAlert            = "unackAlert"
	CreateSilence         = "createSilence"
	UpdateSilence         = "updateSilence"
	RemoveSilence         = "removeSilence"
	CreatePattern         = "createPattern"
	UpdatePattern         = "updatePattern"
	RemovePattern         = "removePattern"
	CreateLogQuery        = "createLogQuery"
	UpdateLogQuery        = "updateLogQuery"
	RemoveLogQuery        = "removeLogQuery"
	CreateLogMetric       = "createLogMetric"
	RemoveLogMetric       = "removeLogMetric"
	CreateChannel         = "createChannel"
	UpdateChannel         = "updateChannel"
	RemoveChannel         = "removeChannel"
	GiveChannel           = "giveChannel"
	CreateRoute           = "createRoute"
	UpdateRoute           = "updateRoute"
	RemoveRoute           = "removeRoute"
	MoveRoutes            = "moveRoutes"
	CreateSource          = "createSource"
	UpdateSource          = "updateSource"
	RemoveSource          = "removeSource"
	RejectSource          = "rejectSource"
	RestoreSources        = "restoreSources"
	SourcesSettings       = "sourcesSettings"
	CreateCheck           = "createCheck"
	UpdateCheck           = "updateCheck"
	RemoveCheck           = "removeCheck"
	CreateStatusPage      = "createStatusPage"
	UpdateStatusPage      = "updateStatusPage"
	RemoveStatusPage      = "removeStatusPage"
	CreateDashboard       = "createDashboard"
	UpdateDashboard       = "updateDashboard"
	RemoveDashboard       = "removeDashboard"
	MailChanged           = "mailChanged"
	MailPassword          = "mailPassword"
	MailTested            = "mailTested"
	BackupsChanged        = "backupsChanged"
	BackupNow             = "backupNow"
	LogLevelChanged       = "logLevelChanged"
	ModulesChanged        = "modulesChanged"
	TracesDeleted         = "tracesDeleted"
	StorageSecret         = "storageSecret"
	StorageTested         = "storageTested"
	StorageFailed         = "storageFailed"
	AIChanged             = "aiChanged"
	AddLLMKey             = "addLlmKey"
	RemoveLLMKey          = "removeLlmKey"
	SetModel              = "setModel"
	SetFastModel          = "setFastModel"
)

// Kinds of actors.
const (
	ActorUser   = "user"
	ActorToken  = "token"
	ActorSystem = "system"
)

// Actor is who did it. The name is copied into the log and outlives the account.
type Actor struct {
	Kind string
	ID   string
	Name string
	IP   string
}

// Entry is one record. Params and Diff must not contain secrets.
type Entry struct {
	OrgID      string
	Actor      Actor
	Action     string
	TargetKind string
	TargetID   string
	TargetName string
	Params     map[string]any
	Diff       map[string]Change
}

// Change is a value before and after.
type Change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// Record writes an entry in the transaction of the change itself.
func Record(ctx context.Context, q *db.Queries, now time.Time, e Entry) error {
	params := []byte("{}")
	var err error
	if e.Params != nil {
		if params, err = json.Marshal(e.Params); err != nil {
			return err
		}
	}
	var diff *string
	if e.Diff != nil {
		raw, err := json.Marshal(e.Diff)
		if err != nil {
			return err
		}
		s := string(raw)
		diff = &s
	}
	var actorID *string
	if e.Actor.ID != "" {
		actorID = &e.Actor.ID
	}
	return q.AddAudit(ctx, db.AddAuditParams{
		ID: id.New(), OrgID: e.OrgID, At: now.UnixMilli(),
		ActorKind: e.Actor.Kind, ActorID: actorID, ActorName: e.Actor.Name, Ip: e.Actor.IP,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID, TargetName: e.TargetName,
		Params: string(params), Diff: diff,
	})
}
