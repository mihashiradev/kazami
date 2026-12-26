package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"time"

	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/service/account"
	"github.com/mihashiradev/kazami/internal/service/ai"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/service/setup"
	"github.com/mihashiradev/kazami/internal/version"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	auditPage    = 50
	auditPageMax = 200
)

// routes is the whole API. The OpenAPI document is generated from the same table.
func (a *api) routes() []route {
	return []route{
		{"GET", "/instance", public, "", 0, "instance", "State of the hub", on(a.instance)},

		{"GET", "/instance/status", hubOwner, "", 0, "instance", "Version, sizes and the disk of the hub", on(a.hubStatus)},
		{"POST", "/instance/update-check", hubOwner, "", 0, "instance", "Look for a new version of the hub now", on(a.checkUpdates)},
		{"PATCH", "/instance/log-level", hubOwner, "", 0, "instance", "Change the level of the log until the hub is restarted", on(a.setLogLevel)},
		{"PATCH", "/instance/modules", hubOwner, "", 0, "instance", "Turn parts of the hub on and off", on(a.setModules)},
		{"DELETE", "/instance/traces", hubOwner, "", 0, "instance", "Delete the traces of all organizations now", on(a.deleteTraces)},
		{"GET", "/instance/backups/settings", hubOwner, "", 0, "instance", "When and where the hub makes backups", on(a.backupSettings)},
		{"PATCH", "/instance/backups/settings", hubOwner, "", 0, "instance", "Change when and where the hub makes backups", on(a.setBackupSettings)},
		{"POST", "/instance/backups/test", hubOwner, "", 0, "instance", "Check a bucket; without a secret the stored one is used", on(a.testBackupStorage)},
		{"GET", "/instance/backups", hubOwner, "", 0, "instance", "Last backups", on(a.backups)},
		{"POST", "/instance/backups", hubOwner, "", 0, "instance", "Make a backup now", on(a.startBackup)},

		{"GET", "/setup/environment", setupStart, "", 0, "setup", "Check the public address", on(a.environment)},
		{"POST", "/setup/verify", setupStart, "", 0, "setup", "Enter the setup code", on(a.verify)},
		{"POST", "/setup/apply", setupToken, "", 0, "setup", "Finish the setup", stream[setup.Input, applyEvent](a.apply)},

		{"POST", "/auth/login", anonymous, "", 0, "auth", "Sign in with a password", on(a.login)},
		{"POST", "/auth/mfa", anonymous, "", 0, "auth", "Finish signing in with the second factor", on(a.loginMFA)},
		{"GET", "/auth/sso", anonymous, "", 0, "auth", "Ways to sign in through an identity provider", on(a.ssoInfo)},
		{"POST", "/auth/sso/find", anonymous, "", 0, "auth", "Find the identity provider of an address", on(a.findSSO)},
		{"GET", "/auth/sso/link", anonymous, "", 0, "auth", "Connection of accounts that waits for a password", on(a.ssoLink)},
		{"POST", "/auth/logout", personalMFA, "", 0, "auth", "Sign out", on(a.logout)},
		{"POST", "/auth/password/forgot", anonymous, "", 0, "auth", "Send a link to set a new password", on(a.forgot)},
		{"GET", "/auth/password/reset/{token}", anonymous, "", 0, "auth", "Check a password link", on(a.resetInfo)},
		{"POST", "/auth/password/reset", anonymous, "", 0, "auth", "Set a new password by a link", on(a.reset)},
		{"GET", "/invites/{token}", anonymous, "", 0, "auth", "Look at an invitation", on(a.inviteInfo)},
		{"POST", "/invites/{token}", anonymous, "", 0, "auth", "Accept an invitation", on(a.acceptInvite)},

		{"GET", "/me", personalMFA, "", 0, "me", "Profile", on(a.me)},
		{"PATCH", "/me", personalMFA, "", 0, "me", "Change personal data", on(a.updateMe)},
		{"POST", "/me/password", personal, "", 0, "me", "Change the password", on(a.changePassword)},
		{"POST", "/me/mfa/totp/start", personalMFA, "", 0, "me", "Begin to set up the second factor", on(a.startTOTP)},
		{"POST", "/me/mfa/totp/confirm", personalMFA, "", 0, "me", "Turn the second factor on", on(a.confirmTOTP)},
		{"DELETE", "/me/mfa", personal, "", 0, "me", "Turn the second factor off", on(a.disableMFA)},
		{"POST", "/me/mfa/recovery-codes", personal, "", 0, "me", "Replace recovery codes", on(a.recoveryCodes)},
		{"GET", "/me/sessions", personal, "", 0, "me", "Signed-in devices", on(a.sessions)},
		{"DELETE", "/me/sessions/others", personal, "", 0, "me", "Sign out other devices", on(a.endOtherSessions)},
		{"DELETE", "/me/sessions/{id}", personal, "", 0, "me", "Sign out a device", on(a.endSession)},
		{"GET", "/me/prefs/{key}", personal, "", 0, "me", "Read a preference", on(a.pref)},
		{"PATCH", "/me/prefs/{key}", personal, "", 0, "me", "Set a preference", on(a.setPref)},
		{"GET", "/me/notify", personal, "", 0, "me", "Personal notifications", on(a.notify)},
		{"PATCH", "/me/notify", personal, "", 0, "me", "Change personal notifications", on(a.setNotify)},
		{"GET", "/me/telegram", personal, "", 0, "me", "Chats with the bots of my organizations", on(a.telegramLinks)},
		{"POST", "/me/telegram/{org}", personal, "", 0, "me", "Get a link to the bot; it works for 15 minutes", on(a.startTelegram)},
		{"DELETE", "/me/telegram/{org}", personal, "", 0, "me", "Forget the chat", on(a.unlinkTelegram)},
		{"GET", "/me/push", personal, "", 0, "me", "Browsers and phones that get my alerts", on(a.pushState)},
		{"POST", "/me/push", personal, "", 0, "me", "Send my alerts to this browser", on(a.addPush)},
		{"DELETE", "/me/push/{id}", personal, "", 0, "me", "Stop sending alerts to a device", on(a.removePush)},
		{"POST", "/me/push/{id}/test", personal, "", 0, "me", "Send a test message to a device", on(a.testPush)},

		{"GET", "/orgs", personal, "", 0, "org", "My organizations", on(a.orgs)},
		{"POST", "/orgs", personal, "", 0, "org", "Create an organization", on(a.createOrg)},
		{"GET", "/orgs/{org}", inOrg, authz.Org, authz.Read, "org", "Organization settings", on(a.getOrg)},
		{"PATCH", "/orgs/{org}", inOrg, authz.Org, authz.Write, "org", "Change organization settings", on(a.updateOrg)},
		{"DELETE", "/orgs/{org}", inOrgPerson, authz.Org, authz.Write, "org", "Delete an organization, owners only", on(a.deleteOrg)},
		{"POST", "/orgs/{org}/switch", inOrgPerson, "", 0, "org", "Make an organization current", on(a.switchOrg)},
		{"POST", "/orgs/{org}/leave", inOrgPerson, "", 0, "org", "Leave an organization", on(a.leaveOrg)},

		{"GET", "/orgs/{org}/users", inOrg, authz.Users, authz.Read, "org", "Members and invitations", on(a.users)},
		{"PATCH", "/orgs/{org}/users/{id}", inOrg, authz.Users, authz.Write, "org", "Change a role or turn access off", on(a.updateUser)},
		{"DELETE", "/orgs/{org}/users/{id}", inOrg, authz.Users, authz.Write, "org", "Remove a person", on(a.removeUser)},
		{"POST", "/orgs/{org}/users/{id}/reset-mfa", inOrg, authz.Users, authz.Write, "org", "Turn the second factor of a person off", on(a.resetMFA)},
		{"GET", "/orgs/{org}/roles", inOrg, authz.Users, authz.Read, "org", "Roles", on(a.roles)},
		{"POST", "/orgs/{org}/roles", inOrg, authz.Users, authz.Write, "org", "Create a role", on(a.createRole)},
		{"PATCH", "/orgs/{org}/roles/{id}", inOrg, authz.Users, authz.Write, "org", "Change a role", on(a.updateRole)},
		{"DELETE", "/orgs/{org}/roles/{id}", inOrg, authz.Users, authz.Write, "org", "Delete a role", on(a.deleteRole)},

		{"GET", "/orgs/{org}/projects", inOrg, "", 0, "projects", "Projects the caller may see", on(a.projects)},
		{"POST", "/orgs/{org}/projects", inOrg, authz.Projects, authz.Write, "projects", "Create a project", on(a.createProject)},
		{"GET", "/orgs/{org}/projects/{id}", inProject, authz.Projects, authz.Read, "projects", "Project", on(a.project)},
		{"PATCH", "/orgs/{org}/projects/{id}", inProject, authz.Projects, authz.Write, "projects", "Change a project", on(a.updateProject)},
		{"DELETE", "/orgs/{org}/projects/{id}", inProject, authz.Projects, authz.Write, "projects", "Delete a project", on(a.deleteProject)},
		{"POST", "/orgs/{org}/projects/{id}/members", inProject, authz.Projects, authz.Write, "projects", "Add a person to a project", on(a.addMember)},
		{"PATCH", "/orgs/{org}/projects/{id}/members/{userId}", inProject, authz.Projects, authz.Write, "projects", "Change a role in a project", on(a.updateMember)},
		{"DELETE", "/orgs/{org}/projects/{id}/members/{userId}", inProject, authz.Projects, authz.Write, "projects", "Take a person out of a project", on(a.removeMember)},

		{"GET", "/orgs/{org}/projects/{id}/usage", inProject, authz.Projects, authz.Read, "projects", "Volume of data of a project", on(a.usage)},

		{"GET", "/orgs/{org}/sources", inOrg, "", 0, "sources", "Sources the caller may see, rejected ones too", on(a.sourceList)},
		{"POST", "/orgs/{org}/sources", inOrg, "", 0, "sources", "Add a target of scrape or a syslog sender", on(a.addSource)},
		{"POST", "/orgs/{org}/sources/check", inOrg, "", 0, "sources", "Read a target once without saving it", on(a.checkTarget)},
		{"POST", "/orgs/{org}/sources/restore", inOrg, "", 0, "sources", "Accept the data of all rejected sources again", on(a.restoreSources)},
		{"GET", "/orgs/{org}/sources/settings", inOrg, "", 0, "sources", "Settings of sources", on(a.sourceSettings)},
		{"PUT", "/orgs/{org}/sources/settings", inOrg, "", 0, "sources", "Change the settings of sources", on(a.setSourceSettings)},
		{"GET", "/orgs/{org}/sources/{id}", inOrg, "", 0, "sources", "A source", on(a.sourceOne)},
		{"PATCH", "/orgs/{org}/sources/{id}", inOrg, "", 0, "sources", "Bind, rename, pause or filter a source", on(a.updateSource)},
		{"DELETE", "/orgs/{org}/sources/{id}", inOrg, "", 0, "sources", "Delete a source; its data lives until its retention ends", on(a.removeSource)},
		{"POST", "/orgs/{org}/sources/{id}/reject", inOrg, "", 0, "sources", "Stop accepting the data of a source", on(a.rejectSource)},
		{"POST", "/orgs/{org}/sources/{id}/scrape", inOrg, "", 0, "sources", "Read the target of a source now", on(a.scrapeSource)},
		{"GET", "/orgs/{org}/sources/{id}/families", inOrg, "", 0, "sources", "Metrics of a source with their series", on(a.sourceFamilies)},
		{"GET", "/orgs/{org}/checks", inOrg, "", 0, "checks", "Checks of sites and other addresses that the caller may see", on(a.checkList)},
		{"POST", "/orgs/{org}/checks", inOrg, "", 0, "checks", "Add a check", on(a.createCheck)},
		{"POST", "/orgs/{org}/checks/try", inOrg, "", 0, "checks", "Ask an address once from the hub without saving it", on(a.tryCheck)},
		{"GET", "/orgs/{org}/checks/{id}", inOrg, "", 0, "checks", "A check with its days and incidents", on(a.checkOne)},
		{"PUT", "/orgs/{org}/checks/{id}", inOrg, "", 0, "checks", "Change or pause a check", on(a.updateCheck)},
		{"DELETE", "/orgs/{org}/checks/{id}", inOrg, "", 0, "checks", "Delete a check with its history", on(a.removeCheck)},
		{"GET", "/orgs/{org}/status-pages", inOrg, "", 0, "checks", "Public pages with states of checks", on(a.statusPages)},
		{"POST", "/orgs/{org}/status-pages", inOrg, "", 0, "checks", "Add a status page", on(a.createStatusPage)},
		{"PUT", "/orgs/{org}/status-pages/{id}", inOrg, "", 0, "checks", "Change a status page", on(a.updateStatusPage)},
		{"DELETE", "/orgs/{org}/status-pages/{id}", inOrg, "", 0, "checks", "Delete a status page", on(a.removeStatusPage)},
		{"GET", "/status/{slug}", anonymous, "", 0, "checks", "A status page as visitors see it", on(a.publicStatus)},
		{"GET", "/orgs/{org}/ingest-keys", inOrg, "", 0, "sources", "Ingest keys the caller may see", on(a.ingestKeys)},
		{"POST", "/orgs/{org}/ingest-keys", inOrg, "", 0, "sources", "Create an ingest key", on(a.createIngestKey)},
		{"POST", "/orgs/{org}/ingest-keys/{id}/revoke", inOrg, "", 0, "sources", "Revoke an ingest key", on(a.revokeIngestKey)},
		{"DELETE", "/orgs/{org}/ingest-keys/{id}", inOrg, "", 0, "sources", "Delete a revoked ingest key", on(a.deleteIngestKey)},

		{"GET", "/orgs/{org}/ingest-keys/{id}/first-seen", inOrg, "", 0, "sources", "Whether data has come with a key", on(a.firstSeen)},

		{"GET", "/orgs/{org}/hosts", inOrg, "", 0, "hosts", "Hosts the caller may see", on(a.hosts)},
		{"GET", "/orgs/{org}/hosts/{id}", inOrg, "", 0, "hosts", "A host by its name, an old name works too", on(a.host)},
		{"GET", "/orgs/{org}/hosts/{id}/storage", inOrg, "", 0, "hosts", "Health of the disks, RAID arrays and ZFS pools of a host", on(a.hostStorage)},
		{"GET", "/orgs/{org}/hosts/{id}/processes", inOrg, "", 0, "hosts", "Which programs loaded a host in a period", on(a.hostProcesses)},
		{"GET", "/orgs/{org}/clusters", inOrg, "", 0, "clusters", "Clusters with their machines and services", on(a.clusters)},
		{"PATCH", "/orgs/{org}/clusters/{id}", inOrg, "", 0, "clusters", "Rename a cluster", on(a.renameCluster)},
		{"DELETE", "/orgs/{org}/clusters/{id}", inOrg, "", 0, "clusters", "Take a cluster off the list; it comes back if an agent tells about it again", on(a.forgetCluster)},
		{"GET", "/orgs/{org}/clusters/{id}/events", inOrg, "", 0, "clusters", "What has happened to a cluster in the last 30 days", on(a.clusterEvents)},
		{"PATCH", "/orgs/{org}/hosts/{id}", inOrg, "", 0, "hosts", "Move a host to another project", on(a.updateHost)},
		{"PUT", "/orgs/{org}/hosts/{id}/logs", inOrg, "", 0, "hosts", "Choose which logs the agent of a host collects", on(a.setHostLogs)},
		{"DELETE", "/orgs/{org}/hosts/{id}", inOrg, "", 0, "hosts", "Remove a host by its name, the data stays until the end of its term", on(a.removeHost)},
		{"GET", "/orgs/{org}/containers", inOrg, "", 0, "hosts", "Containers of all hosts or of one", on(a.containers)},
		{"GET", "/orgs/{org}/hosts/{id}/containers/{name}", inOrg, "", 0, "hosts", "A container", on(a.container)},
		{"GET", "/orgs/{org}/hosts/{id}/containers/{name}/events", inOrg, "", 0, "hosts", "What has happened to a container in the last 30 days", on(a.containerEvents)},
		{"POST", "/orgs/{org}/hosts/{id}/containers/{name}/actions", inOrgPerson, "", 0, "hosts", "Start, stop or restart a container, if its host allows it; the answer comes when it is done", on(a.actOnContainer)},
		{"GET", "/orgs/{org}/services", inOrg, "", 0, "hosts", "Services: programs with all their containers, and programs that send their data themselves", on(a.services)},
		{"GET", "/orgs/{org}/services/{id}", inOrg, "", 0, "hosts", "A service", on(a.service)},
		{"GET", "/orgs/{org}/services/{id}/events", inOrg, "", 0, "hosts", "What has happened to the containers of a service in the last 30 days", on(a.serviceEvents)},
		{"PATCH", "/orgs/{org}/services/{id}", inOrg, "", 0, "hosts", "Join the services with the same name on the hosts of a project or split them again, or tell what the program is", on(a.changeService)},
		{"PUT", "/orgs/{org}/sources/{id}/service", inOrg, "", 0, "sources", "Tell which service a program that sends its data itself is, or which one the metrics of an exporter are about", on(a.linkSource)},
		{"GET", "/orgs/{org}/dashboards", inOrg, "", 0, "dashboards", "Dashboards the caller may see", on(a.dashboards)},
		{"POST", "/orgs/{org}/dashboards", inOrg, "", 0, "dashboards", "Create a dashboard", on(a.createDashboard)},
		{"POST", "/orgs/{org}/dashboards/render", inOrg, "", 0, "dashboards", "Read the data of a widget, saved or not", on(a.renderWidget)},
		{"POST", "/orgs/{org}/dashboards/values", inOrg, "", 0, "dashboards", "What a variable with the values of a label can be", on(a.dashboardValues)},
		{"GET", "/orgs/{org}/dashboards/export", inOrg, "", 0, "dashboards", "A file with all dashboards the caller may see", dashboardFile(a.exportDashboards)},
		{"POST", "/orgs/{org}/dashboards/import", inOrg, "", 0, "dashboards", "Add dashboards from a file of Kazami or of Grafana, or replace with them; a dry run tells what would be there", on(a.importDashboards)},
		{"GET", "/orgs/{org}/dashboards/{id}", inOrg, "", 0, "dashboards", "A dashboard with its widgets", on(a.dashboard)},
		{"GET", "/orgs/{org}/dashboards/{id}/export", inOrg, "", 0, "dashboards", "A file with a dashboard, for another hub or for Git", dashboardFile(a.exportDashboard)},
		{"PATCH", "/orgs/{org}/dashboards/{id}", inOrg, "", 0, "dashboards", "Change a dashboard; widgets are replaced as a whole", on(a.updateDashboard)},
		{"DELETE", "/orgs/{org}/dashboards/{id}", inOrg, "", 0, "dashboards", "Delete a dashboard", on(a.deleteDashboard)},
		{"PUT", "/orgs/{org}/dashboards/{id}/favorite", inOrgPerson, "", 0, "dashboards", "Add a dashboard to my favorites", on(a.addFavorite)},
		{"DELETE", "/orgs/{org}/dashboards/{id}/favorite", inOrgPerson, "", 0, "dashboards", "Take a dashboard out of my favorites", on(a.removeFavorite)},
		{"GET", "/orgs/{org}/ai", inOrgPerson, authz.AI, authz.Read, "ai", "Whether Kazami AI is on and how many questions are left for today", on(a.aiStatus)},
		{"GET", "/orgs/{org}/ai/chats", inOrgPerson, authz.AI, authz.Read, "ai", "My chats, the newest first", on(a.aiChats)},
		{"POST", "/orgs/{org}/ai/messages", inOrgPerson, authz.AI, authz.Read, "ai", "Ask a question; the answer is written in the background, watch its events", on(a.askAI)},
		{"GET", "/orgs/{org}/ai/chats/{id}", inOrgPerson, authz.AI, authz.Read, "ai", "A chat with its messages", on(a.aiChat)},
		{"PATCH", "/orgs/{org}/ai/chats/{id}", inOrgPerson, authz.AI, authz.Read, "ai", "Rename a chat", on(a.renameAIChat)},
		{"DELETE", "/orgs/{org}/ai/chats/{id}", inOrgPerson, authz.AI, authz.Read, "ai", "Delete a chat", on(a.deleteAIChat)},
		{"POST", "/orgs/{org}/ai/chats/{id}/stop", inOrgPerson, authz.AI, authz.Read, "ai", "Stop the answer, what is written stays", on(a.stopAI)},
		{"GET", "/orgs/{org}/ai/chats/{id}/messages/{message}/events", inOrgPerson, authz.AI, authz.Read, "ai", "The state of an answer and then its changes until it is ready", stream[answerPath, ai.Update](a.watchAI)},

		{"GET", "/orgs/{org}/search", inOrg, "", 0, "org", "Find hosts, services, containers, alerts, dashboards, projects, sources and people", on(a.search)},
		{"GET", "/orgs/{org}/presets", inOrg, "", 0, "metrics", "Queries behind the graphs of the UI", on(a.presets)},
		{"GET", "/orgs/{org}/events", inOrg, "", 0, "org", "What to read again; the first event and events without a topic mean everything", stream[orgPath, live.Event](a.events)},

		{"GET", "/orgs/{org}/metrics/catalog", inOrg, "", 0, "metrics", "Metrics that have data", on(a.catalog)},
		{"GET", "/orgs/{org}/prom/api/v1/query", inOrg, "", 0, "metrics", "Evaluate a PromQL query at a moment", on(a.orgQuery)},
		{"GET", "/orgs/{org}/prom/api/v1/query_range", inOrg, "", 0, "metrics", "Evaluate a PromQL query over a period", on(a.orgQueryRange)},
		{"GET", "/orgs/{org}/prom/api/v1/series", inOrg, "", 0, "metrics", "Find series", on(a.series)},
		{"GET", "/orgs/{org}/prom/api/v1/labels", inOrg, "", 0, "metrics", "Names of labels", on(a.labelNames)},
		{"GET", "/orgs/{org}/prom/api/v1/label/{name}/values", inOrg, "", 0, "metrics", "Values of a label", on(a.labelValues)},
		{"GET", "/orgs/{org}/prom/api/v1/metadata", inOrg, "", 0, "metrics", "Types and descriptions of metrics", on(a.metadata)},
		{"GET", "/orgs/{org}/prom/api/v1/format_query", inOrg, "", 0, "metrics", "Format a query", on(a.formatQuery)},
		{"GET", "/orgs/{org}/prom/api/v1/parse_query", inOrg, "", 0, "metrics", "Check a query without running it", on(a.parseQuery)},

		{"POST", "/orgs/{org}/logs/search", inOrg, "", 0, "logs", "Find lines of logs, new ones first", on(a.searchLogs)},
		{"POST", "/orgs/{org}/logs/histogram", inOrg, "", 0, "logs", "Count lines over time by level", on(a.logHistogram)},
		{"POST", "/orgs/{org}/logs/facets", inOrg, "", 0, "logs", "Count lines by the values of the filters", on(a.logFacets)},
		{"POST", "/orgs/{org}/logs/stats", inOrg, "", 0, "logs", "Count lines by the steps after | in the query", on(a.logStats)},
		{"POST", "/orgs/{org}/logs/fields", inOrg, "", 0, "logs", "Fields of the newest lines that fit", on(a.logFields)},
		{"GET", "/orgs/{org}/logs/patterns", inOrg, "", 0, "logs", "Patterns that read fields from lines", on(a.logPatterns)},
		{"POST", "/orgs/{org}/logs/patterns", inOrg, "", 0, "logs", "Save a pattern for a container or a service", on(a.createLogPattern)},
		{"PUT", "/orgs/{org}/logs/patterns/{id}", inOrg, "", 0, "logs", "Change a pattern", on(a.updateLogPattern)},
		{"DELETE", "/orgs/{org}/logs/patterns/{id}", inOrg, "", 0, "logs", "Delete a pattern", on(a.deleteLogPattern)},
		{"GET", "/orgs/{org}/logs/queries", inOrg, "", 0, "logs", "Saved queries: personal ones and those of projects", on(a.savedQueries)},
		{"POST", "/orgs/{org}/logs/queries", inOrg, "", 0, "logs", "Save a query", on(a.saveQuery)},
		{"PUT", "/orgs/{org}/logs/queries/{id}", inOrg, "", 0, "logs", "Change a saved query", on(a.updateQuery)},
		{"DELETE", "/orgs/{org}/logs/queries/{id}", inOrg, "", 0, "logs", "Delete a saved query", on(a.deleteQuery)},
		{"GET", "/orgs/{org}/logs/metrics", inOrg, "", 0, "logs", "Metrics that are made of new lines", on(a.logMetrics)},
		{"POST", "/orgs/{org}/logs/metrics", inOrg, "", 0, "logs", "Make a metric of new lines", on(a.createLogMetric)},
		{"DELETE", "/orgs/{org}/logs/metrics/{id}", inOrg, "", 0, "logs", "Stop making a metric, its points stay", on(a.deleteLogMetric)},
		{"POST", "/orgs/{org}/traces/search", inOrg, "", 0, "traces", "Find traces by their spans", on(a.searchTraces)},
		{"POST", "/orgs/{org}/traces/histogram", inOrg, "", 0, "traces", "Count spans by time and duration", on(a.traceHistogram)},
		{"POST", "/orgs/{org}/traces/operations", inOrg, "", 0, "traces", "Count spans by service and name", on(a.traceOperations)},
		{"GET", "/orgs/{org}/traces/{trace}", inOrg, "", 0, "traces", "A trace with all its spans", on(a.trace)},
		{"GET", "/orgs/{org}/logs/context", inOrg, "", 0, "logs", "Neighbours of a line in its source", on(a.logContext)},
		{"GET", "/orgs/{org}/logs/tail", inOrg, "", 0, "logs", "New lines of a source as they come", stream[logSourceIn, tailEvent](a.tailLogs)},

		{"GET", "/orgs/{org}/alerts", inOrg, "", 0, "alerts", "Alerts that are on now", on(a.alerts)},
		{"GET", "/orgs/{org}/alerts/{id}", inOrg, "", 0, "alerts", "An alert with its chart and history", on(a.alert)},
		{"POST", "/orgs/{org}/alerts/{id}/ack", inOrg, "", 0, "alerts", "Say that you work on an alert", on(a.ackAlert)},
		{"DELETE", "/orgs/{org}/alerts/{id}/ack", inOrg, "", 0, "alerts", "Say that you do not work on an alert any more", on(a.unackAlert)},
		{"GET", "/orgs/{org}/alert-events", inOrg, "", 0, "alerts", "History of alerts, 90 days", on(a.alertEvents)},
		{"GET", "/orgs/{org}/alert-rules", inOrg, "", 0, "alerts", "Rules of alerts", on(a.alertRules)},
		{"POST", "/orgs/{org}/alert-rules", inOrg, "", 0, "alerts", "Create a rule", on(a.createAlertRule)},
		{"PUT", "/orgs/{org}/alert-rules/templates", inOrg, "", 0, "alerts", "Turn on or off the ready rules of a type of programs in a project", on(a.setTemplateRules)},
		{"POST", "/orgs/{org}/alert-rules/preview", inOrg, "", 0, "alerts", "What a rule would have done in the last 6 hours", on(a.previewAlertRule)},
		{"POST", "/orgs/{org}/alert-rules/preview-logs", inOrg, "", 0, "alerts", "Which lines of the last 6 hours a rule on logs would find", on(a.previewLogRule)},
		{"PUT", "/orgs/{org}/alert-rules/{id}", inOrg, "", 0, "alerts", "Change a rule", on(a.updateAlertRule)},
		{"DELETE", "/orgs/{org}/alert-rules/{id}", inOrg, "", 0, "alerts", "Delete a rule, its alerts end without messages", on(a.deleteAlertRule)},
		{"GET", "/orgs/{org}/silences", inOrg, "", 0, "alerts", "Silences", on(a.silences)},
		{"POST", "/orgs/{org}/silences", inOrg, "", 0, "alerts", "Mute messages about alerts for a while", on(a.createSilence)},
		{"PUT", "/orgs/{org}/silences/{id}", inOrg, "", 0, "alerts", "Change a silence", on(a.updateSilence)},
		{"DELETE", "/orgs/{org}/silences/{id}", inOrg, "", 0, "alerts", "End a silence now, or delete one that is over", on(a.endSilence)},

		{"GET", "/orgs/{org}/channels", inOrg, authz.Notifications, authz.Read, "notifications", "Channels without their secrets", on(a.channels)},
		{"POST", "/orgs/{org}/channels", inOrg, authz.Notifications, authz.Write, "notifications", "Add a channel", on(a.createChannel)},
		{"POST", "/orgs/{org}/channels/test", inOrg, authz.Notifications, authz.Write, "notifications", "Send a test message at once", on(a.testChannel)},
		{"POST", "/orgs/{org}/channels/give", inOrgPerson, authz.Notifications, authz.Write, "notifications", "Channels with their secrets for an agent that watches the hub", on(a.giveChannels)},
		{"PUT", "/orgs/{org}/channels/{id}", inOrg, authz.Notifications, authz.Write, "notifications", "Change a channel", on(a.updateChannel)},
		{"DELETE", "/orgs/{org}/channels/{id}", inOrg, authz.Notifications, authz.Write, "notifications", "Delete a channel, also from the routes", on(a.deleteChannel)},
		{"GET", "/orgs/{org}/routes", inOrg, authz.Notifications, authz.Read, "notifications", "Routes in their order, the default one is the last", on(a.notifyRoutes)},
		{"POST", "/orgs/{org}/routes", inOrg, authz.Notifications, authz.Write, "notifications", "Add a route", on(a.createRoute)},
		{"POST", "/orgs/{org}/routes/reorder", inOrg, authz.Notifications, authz.Write, "notifications", "Set the order of the routes", on(a.reorderRoutes)},
		{"POST", "/orgs/{org}/routes/simulate", inOrg, authz.Notifications, authz.Read, "notifications", "Which routes and channels an alert would take", on(a.simulateRoutes)},
		{"PUT", "/orgs/{org}/routes/{id}", inOrg, authz.Notifications, authz.Write, "notifications", "Change a route; the id \"default\" always exists", on(a.updateRoute)},
		{"DELETE", "/orgs/{org}/routes/{id}", inOrg, authz.Notifications, authz.Write, "notifications", "Delete a route", on(a.deleteRoute)},
		{"GET", "/orgs/{org}/deliveries", inOrg, authz.Notifications, authz.Read, "notifications", "Messages of the last 30 days", on(a.deliveries)},

		{"GET", "/query", tokenOrg, "", 0, "metrics", "Evaluate a query in the organization of the token", on(a.query)},
		{"GET", "/query_range", tokenOrg, "", 0, "metrics", "Evaluate a query over a period in the organization of the token", on(a.queryRange)},

		{"GET", "/orgs/{org}/settings/retention", inOrg, authz.Org, authz.Read, "org", "How long data is kept", on(a.retention)},
		{"PATCH", "/orgs/{org}/settings/retention", inOrg, authz.Org, authz.Write, "org", "Change how long data is kept", on(a.setRetention)},
		{"GET", "/orgs/{org}/settings/mail", inOrg, authz.Org, authz.Read, "org", "Mail server", on(a.mail)},
		{"PATCH", "/orgs/{org}/settings/mail", inOrg, authz.Org, authz.Write, "org", "Change the mail server", on(a.setMail)},
		{"POST", "/orgs/{org}/settings/mail/test", inOrgPerson, authz.Org, authz.Write, "org", "Send a test letter to yourself", on(a.testMail)},
		{"GET", "/orgs/{org}/settings/ai", inOrg, authz.Org, authz.Read, "org", "Settings of Kazami AI", on(a.aiSettings)},
		{"PATCH", "/orgs/{org}/settings/ai", inOrg, authz.Org, authz.Write, "org", "Change the settings of Kazami AI", on(a.setAI)},
		{"GET", "/orgs/{org}/settings/ai/models", inOrg, authz.Org, authz.Read, "org", "Models of the connected providers", on(a.aiModels)},
		{"PUT", "/orgs/{org}/settings/ai/providers/{provider}", inOrg, authz.Org, authz.Write, "org", "Connect a provider of models or change its key", on(a.connectAI)},
		{"POST", "/orgs/{org}/settings/ai/providers/{provider}/check", inOrg, authz.Org, authz.Write, "org", "Check the saved key of a provider", on(a.checkAIKey)},
		{"DELETE", "/orgs/{org}/settings/ai/providers/{provider}", inOrg, authz.Org, authz.Write, "org", "Disconnect a provider of models", on(a.disconnectAI)},
		{"GET", "/orgs/{org}/settings/security", inOrg, authz.Org, authz.Read, "org", "Sign-in rules", on(a.security)},
		{"PATCH", "/orgs/{org}/settings/security", inOrg, authz.Org, authz.Write, "org", "Change sign-in rules", on(a.setSecurity)},
		{"GET", "/orgs/{org}/settings/sso", inOrg, authz.Org, authz.Read, "org", "Identity provider", on(a.sso)},
		{"PATCH", "/orgs/{org}/settings/sso", inOrg, authz.Org, authz.Write, "org", "Change the identity provider, all rights of an administrator are needed", on(a.setSSO)},
		{"POST", "/orgs/{org}/settings/sso/test", inOrg, authz.Org, authz.Write, "org", "Check the connection to the identity provider", on(a.testSSO)},
		{"GET", "/orgs/{org}/audit", inOrg, authz.Org, authz.Read, "org", "Change log", on(a.audit)},
		{"GET", "/orgs/{org}/audit.csv", inOrg, authz.Org, authz.Read, "org", "Change log as a table", file("text/csv", a.exportAudit)},
		{"GET", "/orgs/{org}/api-tokens", inOrgPerson, authz.Org, authz.Read, "org", "API tokens", on(a.tokens)},
		{"POST", "/orgs/{org}/api-tokens", inOrgPerson, authz.Org, authz.Write, "org", "Create an API token", on(a.createToken)},
		{"DELETE", "/orgs/{org}/api-tokens/{id}", inOrgPerson, authz.Org, authz.Write, "org", "Revoke an API token", on(a.revokeToken)},
		{"POST", "/orgs/{org}/invites", inOrg, authz.Users, authz.Write, "org", "Invite people", on(a.invite)},
		{"POST", "/orgs/{org}/invites/{id}/resend", inOrg, authz.Users, authz.Write, "org", "Send an invitation again", on(a.resendInvite)},
		{"DELETE", "/orgs/{org}/invites/{id}", inOrg, authz.Users, authz.Write, "org", "Revoke an invitation", on(a.revokeInvite)},
	}
}

// ——— Instance and setup ———

type none struct{}

type instanceOut struct {
	Configured    bool      `json:"configured"`
	Version       string    `json:"version"`
	PublicURL     string    `json:"publicUrl"`
	SecretKey     secretKey `json:"secretKey"`
	PasswordReset bool      `json:"passwordReset" description:"Mail works, so a forgotten password can be reset"`
	LocalAgent    bool      `json:"localAgent" description:"An agent runs next to the hub and starts to send data once the setup is finished"`
	Endpoints     endpoints `json:"endpoints"`
}

type endpoints struct {
	RemoteWrite   string `json:"remoteWrite" description:"Prometheus remote write 1.0"`
	OTLPHTTP      string `json:"otlpHttp" description:"Base address of OTLP/HTTP, programs add /v1/metrics, /v1/logs and /v1/traces to it"`
	OTLPGRPC      string `json:"otlpGrpc" description:"Host and port of OTLP/gRPC without TLS, empty if it is off"`
	Syslog        string `json:"syslog" description:"Host and port of syslog over UDP and TCP, empty if it is off"`
	AgentImage    string `json:"agentImage" description:"Container image of the agent"`
	AgentChart    string `json:"agentChart" description:"Helm chart that installs the agent in Kubernetes: an address, or a folder of the sources if the hub is not a release"`
	ChartVersion  string `json:"chartVersion" description:"Empty if the chart is a folder"`
	AgentManifest string `json:"agentManifest" description:"The same for kubectl, without Helm: an address or a file of the sources"`
	Pin           string `json:"pin" description:"Key of a hub that signs its certificate itself, for KAZAMI_HUB_PIN of agents. Empty when an authority vouches for the hub"`
}

func (a *api) endpoints() endpoints {
	out := endpoints{RemoteWrite: a.Link(agentproto.PathMetrics), OTLPHTTP: a.Link("/otlp"), AgentImage: a.AgentImage, Pin: a.OwnPin, AgentChart: "deploy/helm/kazami-agent", AgentManifest: "deploy/kubernetes/agent.yaml"}
	if v := version.Release(); v != "" {
		out.AgentChart, out.ChartVersion = "oci://ghcr.io/mihashiradev/charts/kazami-agent", v
		out.AgentManifest = version.Repository + "/releases/download/v" + v + "/kubernetes-agent.yaml"
	}
	if _, port, err := net.SplitHostPort(a.OTLPGRPCAddr); err == nil {
		out.OTLPGRPC = net.JoinHostPort(a.PublicURL.Hostname(), port)
	}
	if _, port, err := net.SplitHostPort(a.SyslogAddr); err == nil {
		out.Syslog = net.JoinHostPort(a.PublicURL.Hostname(), port)
	}
	return out
}

type secretKey struct {
	Set         bool   `json:"set"`
	Bits        int    `json:"bits"`
	Fingerprint string `json:"fingerprint" description:"Only while the hub is not configured"`
}

func (a *api) instance(ctx context.Context, _ *call, _ none) (instanceOut, error) {
	out := instanceOut{
		Configured: a.Setup.Configured(), Version: version.Version, PublicURL: a.PublicURL.String(),
		SecretKey: secretKey{Set: true, Bits: 256}, LocalAgent: a.AgentToken != "", Endpoints: a.endpoints(),
	}
	if !out.Configured {
		out.SecretKey.Fingerprint = a.Keys.Fingerprint()
		return out, nil
	}
	_, on, err := a.MailServer(ctx, "")
	out.PasswordReset = on
	return out, err
}

type environmentOut struct {
	PublicURL string `json:"publicUrl" enum:"ok,unreachable,tls_error,mismatch"`
}

func (a *api) environment(ctx context.Context, _ *call, _ none) (environmentOut, error) {
	return environmentOut{PublicURL: a.Setup.CheckPublicURL(ctx)}, nil
}

type codeIn struct {
	Code string `json:"code"`
}

type verifyOut struct {
	ExpiresAt time.Time `json:"expiresAt"`
}

func (a *api) verify(ctx context.Context, c *call, in codeIn) (verifyOut, error) {
	token, expires, err := a.Setup.Verify(ctx, c.client, in.Code)
	if err != nil {
		return verifyOut{}, err
	}
	//nolint:gosec // see setCookie
	a.setCookie(c.w, http.Cookie{Name: cookieSetup, Value: token, Path: setupPath, Expires: expires, SameSite: http.SameSiteStrictMode})
	return verifyOut{ExpiresAt: expires.UTC()}, nil
}

type checkOut struct {
	OK    bool      `json:"ok"`
	Steps []stepOut `json:"steps"`
	Error string    `json:"error,omitempty"`
}

type stepOut struct {
	ID string `json:"id"`
	OK bool   `json:"ok"`
	Ms int64  `json:"ms"`
}

func checked(c *call, r check.Result, err error) (checkOut, error) {
	out := checkOut{OK: r.OK(), Steps: []stepOut{}}
	for _, s := range r.Steps {
		out.Steps = append(out.Steps, stepOut(s))
	}
	if r.Err != nil {
		out.Error = i18n.T(c.client.Lang, *r.Err)
	}
	return out, err
}

type applyEvent struct {
	Type  string     `json:"type" enum:"task,done,failed"`
	Task  string     `json:"task,omitempty" enum:"org,owner,data,agent" description:"The task that has finished"`
	Error *errorInfo `json:"error,omitempty"`
}

func (a *api) apply(ctx context.Context, c *call, in setup.Input) error {
	started := false
	send := func(e applyEvent) {
		raw, _ := json.Marshal(e) // plain fields always encode
		_, _ = c.w.Write([]byte("data: " + string(raw) + "\n\n"))
		_ = http.NewResponseController(c.w).Flush() // the client may be gone, the setup must finish anyway
	}
	// Closing the tab in the middle must not leave the person without a clear result.
	err := a.Setup.Apply(context.WithoutCancel(ctx), c.client, in, func(s *auth.NewSession) {
		started = true
		a.startSession(c.w, s) // cookies are headers, so they go before the first event
		a.dropCookie(c.w, cookieSetup, setupPath, http.SameSiteStrictMode)
		h := c.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Accel-Buffering", "no") // nginx would hold the events back
		c.w.WriteHeader(http.StatusOK)
	}, func(task string) { send(applyEvent{Type: "task", Task: task}) })
	switch {
	case !started:
		return err
	case err != nil:
		info := errorInfoOf(a.expected(c.r, c.w, err), c.client.Lang)
		send(applyEvent{Type: "failed", Error: &info})
	default:
		send(applyEvent{Type: "done"})
	}
	return nil
}

// ——— Signing in ———

type loginIn struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember,omitempty"`
	Link     bool   `json:"link,omitempty" description:"Connect the account of the identity provider"`
}

type loginOut struct {
	MFARequired bool   `json:"mfaRequired"`
	Challenge   string `json:"challenge,omitempty" description:"Send it back to /auth/mfa with the code"`
}

func (a *api) login(ctx context.Context, c *call, in loginIn) (loginOut, error) {
	res, err := a.Auth.Login(ctx, c.client, in.Email, in.Password, in.Remember, pendingLink(c, in.Link))
	if err != nil {
		return loginOut{}, err
	}
	if res.Session == nil {
		return loginOut{MFARequired: true, Challenge: res.Challenge}, nil
	}
	a.startSession(c.w, res.Session)
	a.dropLink(c)
	return loginOut{}, nil
}

type mfaIn struct {
	Challenge string `json:"challenge"`
	Code      string `json:"code" description:"Six digits from the app or a recovery code"`
	Link      bool   `json:"link,omitempty" description:"Connect the account of the identity provider"`
}

func (a *api) loginMFA(ctx context.Context, c *call, in mfaIn) (empty, error) {
	s, err := a.Auth.VerifyMFA(ctx, c.client, in.Challenge, in.Code, pendingLink(c, in.Link))
	if err == nil {
		a.startSession(c.w, s)
		a.dropLink(c)
	}
	return empty{}, err
}

func (a *api) logout(ctx context.Context, c *call, _ none) (empty, error) {
	a.dropCookie(c.w, cookieSession, "/", http.SameSiteLaxMode)
	return empty{}, a.Auth.Logout(ctx, c.who)
}

type forgotIn struct {
	Email string `json:"email"`
}

func (a *api) forgot(ctx context.Context, c *call, in forgotIn) (empty, error) {
	return empty{}, a.Auth.Forgot(ctx, c.client, in.Email)
}

type tokenPath struct {
	Token string `path:"token" json:"-"`
}

func (a *api) resetInfo(ctx context.Context, c *call, in tokenPath) (auth.ResetInfo, error) {
	return a.Auth.ResetInfo(ctx, c.client, in.Token)
}

type resetIn struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (a *api) reset(ctx context.Context, c *call, in resetIn) (empty, error) {
	return empty{}, a.Auth.Reset(ctx, c.client, in.Token, in.Password)
}

func (a *api) inviteInfo(ctx context.Context, _ *call, in tokenPath) (auth.InviteInfo, error) {
	return a.Auth.InviteInfo(ctx, in.Token)
}

type acceptIn struct {
	tokenPath
	auth.AcceptInput
}

func (a *api) acceptInvite(ctx context.Context, c *call, in acceptIn) (empty, error) {
	s, err := a.Auth.AcceptInvite(ctx, c.client, c.who, in.Token, in.AcceptInput)
	if err == nil && s != nil {
		a.startSession(c.w, s)
	}
	return empty{}, err
}

// ——— Profile ———

func (a *api) me(ctx context.Context, c *call, _ none) (account.Me, error) {
	return a.Account.Me(ctx, c.who)
}

type ifMatch struct {
	IfMatch int64 `header:"If-Match" json:"-" description:"The version that was read; the change is refused if it is not the last one"`
}

type updateMeIn struct {
	ifMatch
	account.ProfilePatch
}

func (a *api) updateMe(ctx context.Context, c *call, in updateMeIn) (account.Me, error) {
	return a.Account.Update(ctx, c.who, in.IfMatch, in.ProfilePatch)
}

type changePasswordIn struct {
	Current string `json:"current"`
	Next    string `json:"next"`
}

func (a *api) changePassword(ctx context.Context, c *call, in changePasswordIn) (empty, error) {
	return empty{}, a.Account.ChangePassword(ctx, c.who, in.Current, in.Next)
}

func (a *api) startTOTP(ctx context.Context, c *call, _ none) (account.TOTPSetup, error) {
	return a.Account.StartTOTP(ctx, c.who)
}

type codesOut struct {
	RecoveryCodes []string `json:"recoveryCodes" description:"Shown only once"`
}

func (a *api) confirmTOTP(ctx context.Context, c *call, in codeIn) (codesOut, error) {
	codes, err := a.Account.ConfirmTOTP(ctx, c.who, in.Code)
	return codesOut{codes}, err
}

type passwordIn struct {
	Password string `json:"password"`
}

// ForceRequestBody tells the OpenAPI generator that DELETE /me/mfa has a body.
func (passwordIn) ForceRequestBody() {}

func (a *api) disableMFA(ctx context.Context, c *call, in passwordIn) (empty, error) {
	return empty{}, a.Account.DisableMFA(ctx, c.who, in.Password)
}

func (a *api) recoveryCodes(ctx context.Context, c *call, in passwordIn) (codesOut, error) {
	codes, err := a.Account.RenewRecoveryCodes(ctx, c.who, in.Password)
	return codesOut{codes}, err
}

type list[T any] struct {
	Items []T `json:"items"`
}

func (a *api) sessions(ctx context.Context, c *call, _ none) (list[account.SessionInfo], error) {
	items, err := a.Account.Sessions(ctx, c.who)
	return list[account.SessionInfo]{items}, err
}

type idPath struct {
	ID string `path:"id" json:"-"`
}

func (a *api) endSession(ctx context.Context, c *call, in idPath) (empty, error) {
	if in.ID == c.who.Session.ID {
		a.dropCookie(c.w, cookieSession, "/", http.SameSiteLaxMode)
	}
	return empty{}, a.Account.EndSession(ctx, c.who, in.ID)
}

func (a *api) endOtherSessions(ctx context.Context, c *call, _ none) (empty, error) {
	return empty{}, a.Account.EndOtherSessions(ctx, c.who)
}

type prefPath struct {
	Key string `path:"key" json:"-"`
}

type prefBody struct {
	Value json.RawMessage `json:"value" description:"Any JSON up to 64 KB"`
}

type setPrefIn struct {
	prefPath
	prefBody
}

func (a *api) pref(ctx context.Context, c *call, in prefPath) (prefBody, error) {
	value, err := a.Account.Pref(ctx, c.who, in.Key)
	return prefBody{value}, err
}

func (a *api) setPref(ctx context.Context, c *call, in setPrefIn) (empty, error) {
	return empty{}, a.Account.SetPref(ctx, c.who, in.Key, in.Value)
}

func (a *api) notify(ctx context.Context, c *call, _ none) (account.Notify, error) {
	return a.Account.Notify(ctx, c.who)
}

func (a *api) setNotify(ctx context.Context, c *call, in account.NotifyPatch) (account.Notify, error) {
	return a.Account.SetNotify(ctx, c.who, in)
}

// ——— Organization ———

type orgPath struct {
	Org string `path:"org" json:"-" description:"Short name of the organization"`
}

type orgItemPath struct {
	orgPath
	idPath
}

func (a *api) security(ctx context.Context, c *call, _ orgPath) (org.Security, error) {
	return a.Org.Security(ctx, c.org)
}

type setSecurityIn struct {
	orgPath
	ifMatch
	org.SecurityPatch
}

func (a *api) setSecurity(ctx context.Context, c *call, in setSecurityIn) (org.Security, error) {
	return a.Org.SetSecurity(ctx, c.who, c.org, in.IfMatch, in.SecurityPatch)
}

type auditFilter struct {
	Actor  string `query:"actor" json:"-" description:"Id of a person or a token, or \"system\""`
	Action string `query:"action" json:"-" description:"One or more actions separated by commas"`
	From   int64  `query:"from" json:"-" description:"Unix milliseconds"`
	To     int64  `query:"to" json:"-" description:"Unix milliseconds, not included"`
}

func (f auditFilter) filter() org.AuditFilter {
	return org.AuditFilter{Actor: f.Actor, Actions: f.Action, From: f.From, To: f.To}
}

type auditIn struct {
	orgPath
	auditFilter
	Cursor string `query:"cursor" json:"-"`
	Limit  int64  `query:"limit" json:"-" minimum:"1" maximum:"200" default:"50"`
}

func (a *api) audit(ctx context.Context, c *call, in auditIn) (org.AuditPage, error) {
	if in.Limit < 1 {
		in.Limit = auditPage
	}
	f := in.filter()
	f.Cursor, f.Limit = in.Cursor, min(in.Limit, auditPageMax)
	return a.Org.ListAudit(ctx, c.org, f)
}

func (a *api) tokens(ctx context.Context, c *call, _ orgPath) (list[org.Token], error) {
	items, err := a.Org.Tokens(ctx, c.org)
	return list[org.Token]{items}, err
}

type createTokenIn struct {
	orgPath
	org.TokenInput
}

func (a *api) createToken(ctx context.Context, c *call, in createTokenIn) (org.NewToken, error) {
	return a.Org.CreateToken(ctx, c.who, c.org, in.TokenInput)
}

func (a *api) revokeToken(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Org.RevokeToken(ctx, c.who, c.org, in.ID)
}

type inviteIn struct {
	orgPath
	org.InviteInput
}

func translated(c *call, inv org.Invite) org.Invite {
	if inv.Problem != nil {
		inv.Error = i18n.T(c.client.Lang, *inv.Problem)
	}
	return inv
}

func (a *api) invite(ctx context.Context, c *call, in inviteIn) (list[org.Invite], error) {
	items, err := a.Org.CreateInvites(ctx, c.who, c.org, in.InviteInput)
	for i := range items {
		items[i] = translated(c, items[i])
	}
	return list[org.Invite]{items}, err
}

func (a *api) resendInvite(ctx context.Context, c *call, in orgItemPath) (org.Invite, error) {
	inv, err := a.Org.ResendInvite(ctx, c.who, c.org, in.ID)
	return translated(c, inv), err
}

func (a *api) revokeInvite(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Org.RevokeInvite(ctx, c.who, c.org, in.ID)
}
