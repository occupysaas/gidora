package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/audit"
)

// Classify every write, including POST reads. A new route needs a decision
// even if it lives in a package that has never done administration before.
func TestAdministrativeWrites(t *testing.T) {
	writers := map[string]string{
		"devinfo/routes":          "deleteRepository deleteByProperties deleteDeploymentsByProperty deleteBuildsByProperty",
		"boards/manage":           "createBoard updateBoard deleteBoard createQuickFilter updateQuickFilter deleteQuickFilter",
		"auth/people":             "registerProgram editProgram deleteProgram renewProgramSecret createUser invitePerson changeAccount passwordLink unlinkPersonOidc releaseAccount emailPasswordLink changeSignInSettings removeProvisioning createProvisioningToken",
		"auth/email":              "changeEmailSettings",
		"notifications/devices":   "setDeviceSettings",
		"users/groups":            "createGroup removeGroup addUserToGroup removeUserFromGroup renameGroup",
		"projects/role_admin":     "createProjectRole partialUpdateProjectRole fullyUpdateProjectRole deleteProjectRole setRoleDetails",
		"projects/roles":          "addProjectMember removeProjectMember addActorUsers deleteActor setActors",
		"projects/projects":       "createProject updateProject deleteProject",
		"projects/archive":        "archiveProject",
		"trash/trash":             "restore restoreProject",
		"schemes/schemes":         "createPermissionScheme updatePermissionScheme deletePermissionScheme createPermissionGrant deletePermissionSchemeEntity assignPermissionScheme setDefaultPermissionScheme createIssueSecurityScheme deleteSecurityScheme saveIssueSecurity setDefaultLevels associateSchemesToProjects updateIssueSecurityScheme addSecurityLevel removeLevel updateSecurityLevel addSecurityLevelMembers removeMemberFromSecurityLevel createNotificationScheme updateNotificationScheme addNotifications deleteNotificationScheme removeNotificationFromNotificationScheme",
		"fields/fields":           "createCustomField updateCustomField deleteCustomField restoreCustomField trashCustomField",
		"fields/contexts":         "createCustomFieldContext setContextDefaultValues updateCustomFieldContext deleteCustomFieldContext addIssueTypesToContext removeIssueTypesFromContext assignProjectsToCustomFieldContext removeCustomFieldContextFromProjects addFieldSettings changeFieldSettings",
		"fields/options":          "createCustomFieldOption updateCustomFieldOption reorderCustomFieldOptions deleteCustomFieldOption",
		"fields/screens":          "changeScreens",
		"fields/associations":     "createFieldAssociationScheme removeFieldsAssociatedWithSchemes updateFieldsAssociatedWithSchemes removeFieldAssociationSchemeItemParameters updateFieldAssociationSchemeItemParameters associateProjectsToFieldAssociationSchemes deleteFieldAssociationScheme updateFieldAssociationScheme cloneFieldAssociationScheme removeAssociations createAssociations",
		"search/replace_option":   "replaceCustomFieldOption",
		"fields/operations":       "createIssueTypeScreenScheme assignIssueTypeScreenSchemeToProject deleteIssueTypeScreenScheme updateIssueTypeScreenScheme appendMappingsForIssueTypeScreenScheme updateDefaultScreenScheme removeMappingsFromIssueTypeScreenScheme createScreen addFieldToDefaultScreen deleteScreen updateScreen addScreenTab deleteScreenTab renameScreenTab addScreenTabField removeScreenTabField moveScreenTabField moveScreenTab createScreenScheme deleteScreenScheme updateScreenScheme",
		"workflows/service":       "createStatuses updateStatuses deleteStatusesById saveStatuses deleteInactiveWorkflow createWorkflows updateWorkflows setProjectWorkflow renameWorkflow",
		"workflows/operations":    "copyWorkflow",
		"workflows/schemes":       "createWorkflowScheme assignSchemeToProject switchWorkflowSchemeForProject updateSchemes deleteWorkflowScheme updateWorkflowScheme deleteDefaultWorkflow updateDefaultWorkflow deleteWorkflowSchemeIssueType setWorkflowSchemeIssueType deleteWorkflowMapping updateWorkflowMapping",
		"workflows/drafts":        "saveWorkflowDraft discardWorkflowDraft publishWorkflowDraft",
		"resolutions/resolutions": "createResolution setDefaultResolution moveResolutions updateResolution deleteResolution",
		"priorities/priorities":   "createPriority updatePriority deletePriority movePriorities setDefaultPriority createPriorityScheme updatePriorityScheme deletePriorityScheme",
		"attachments/limits":      "setDefaultFileLimit setProjectFileLimit",
		"issuetypes/types":        "createIssueType updateIssueType deleteIssueType",
		"issuetypes/schemes":      "createIssueTypeScheme assignIssueTypeSchemeToProject updateIssueTypeScheme deleteIssueTypeScheme addIssueTypesToIssueTypeScheme reorderIssueTypesInIssueTypeScheme removeIssueTypeFromIssueTypeScheme",
		"linktypes/linktypes":     "createIssueLinkType deleteIssueLinkType updateIssueLinkType",
		"automation/automation":   "createAutomationRule changeAutomationRule deleteAutomationRule",
		"webhooks/webhooks":       "createWebhook changeWebhook deleteWebhook",
		"webhooks/apps":           "registerDynamicWebhooks refreshWebhooks deleteWebhookById",
		"jira/import":             "changeJiraRun",
		"server/administration":   "setBanner setServerSettings",
		"avatars/avatars":         "createIssueTypeAvatar createProjectAvatar updateProjectAvatar deleteProjectAvatar storeAvatar deleteAvatar",
		"projects/details":        "createProjectCategory updateProjectCategory removeProjectCategory",
	}
	exceptions := map[string]string{
		"program data":                        "storeDevelopmentInformation submitDeployments submitBuilds deleteEntity deleteDeploymentByKey deleteBuildByKey setIssueCard deleteIssueCard",
		"read or trial":                       "getCustomFieldContextsForProjectsAndIssueTypes parseJqlQueries getBulkPermissions getPermittedProjects countIssues searchAndReconsileIssuesUsingJqlPost readWorkflows readWorkflowSchemes getRequiredWorkflowSchemeMappings getWorklogsForIds getWorklogsByIssueIdAndWorklogId tryAutomationRule bulkFetchIssues getIsWatchingIssueBulk countIssuesByField getBulkChangelogs getCommentsByIds getChangeLogsByIds getAutoCompletePost matchIssues sanitiseJqlQueries readWorkflowFromHistory listWorkflowHistory validateCreateWorkflows readWorkflowPreviews validateUpdateWorkflows",
		"fixed options, no writes":            "setSharedTimeTrackingConfiguration",
		"delivery only":                       "testEmail emailInvitation sendWebhookAgain testWebhook",
		"personal settings or session":        "programConsent withdrawGrant setAutoWatch setPreference removePreference setDevice removeDevice setEmailNotifications setEmailSchedule stopEmails setLanguage setOwnAvatar setNotificationSettings setProjectNotificationSettings readNotifications setNotificationRead linkOidc unlinkOidc changePassword resetPassword forgottenPassword signIn signOut createApiToken deleteApiToken",
		"board or sprint":                     "moveIssuesToBacklogForBoard moveIssuesToBacklog toggleFeatures moveIssuesToBoard removeIssuesFromEpic moveIssuesToEpic rankIssues estimateIssueForBoard createSprint partiallyUpdateSprint updateSprint deleteSprint moveIssuesToSprintAndRank swapSprint setBacklogSettings setBoardColumns createProjectBoard setEstimation completeSprint",
		"dashboard or filter":                 "createDashboard bulkEditDashboards addGadget removeGadget updateGadget deleteDashboardItemProperty setDashboardItemProperty deleteDashboard updateDashboard copyDashboard createFilter setDefaultShareScope updateFilter deleteFilter setColumns resetColumns setFavouriteForFilter deleteFavouriteForFilter changeFilterOwner addSharePermission deleteSharePermission setIssueNavigatorDefaultColumns setHomeDashboard deleteHomeDashboard setDashboardFavourite deleteDashboardFavourite",
		"issue data, components and releases": "removeAttachment createComponent deleteComponent updateComponent createIssue editIssue deleteIssue assignIssue addAttachment addComment updateComment deleteComment deleteRemoteIssueLinkByGlobalId createOrUpdateRemoteIssueLink deleteRemoteIssueLinkById updateRemoteIssueLink doTransition addVote removeVote addWatcher removeWatcher addWorklog deleteWorklog updateWorklog linkIssues deleteIssueLink createVersion updateVersion mergeVersions moveVersion deleteAndReplaceVersion createIssues submitBulkDelete submitBulkEdit submitBulkMove submitBulkTransition submitBulkUnwatch submitBulkWatch cancelTask notify archiveIssues unarchiveIssues archiveIssuesAsync submitBulkArchive",
		"properties of things":                "setIssueProperty deleteIssueProperty bulkSetIssueProperty bulkDeleteIssueProperty bulkSetIssuePropertiesByIssue bulkSetIssuesPropertiesList setCommentProperty deleteCommentProperty setProjectProperty deleteProjectProperty setBoardProperty deleteBoardProperty setProperty deleteProperty setIssueTypeProperty deleteIssueTypeProperty setUserProperty deleteUserProperty",
	}
	known := map[string]bool{}
	for file, names := range writers {
		src, err := os.ReadFile("../" + file + ".go")
		if err != nil || !strings.Contains(string(src), "audit.Record(") {
			t.Errorf("missing audit writer in %s", file)
		}
		for _, name := range strings.Fields(names) {
			known[name] = true
		}
	}
	for _, names := range exceptions {
		for _, name := range strings.Fields(names) {
			known[name] = true
		}
	}
	var contract struct {
		Paths map[string]map[string]struct{ OperationID string }
	}
	data, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	for path, methods := range contract.Paths {
		for method, op := range methods {
			if method == "get" {
				continue
			}
			if !known[op.OperationID] {
				t.Errorf("%s %s: record %s or explain its exclusion", method, path, op.OperationID)
			}
			delete(known, op.OperationID)
		}
	}
	if len(known) > 0 {
		t.Errorf("stale classifications %v", known)
	}
}

const auditPath = "/rest/api/3/auditing/record"
const bannerPath = "/rest/api/3/announcementBanner"
const administrationSettingsPath = "/rest/gidora/1/server-settings"

func TestAdministrationLog(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	s.anonymous().want(401, "GET", auditPath, "")
	for _, path := range []string{auditPath, bannerPath, administrationSettingsPath} {
		mei.want(403, "GET", path, "")
	}
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SECRET","name":"Secret"}`)
	mei.want(404, "GET", "/rest/api/3/project/SECRET", "")
	mei.want(403, "GET", auditPath+"?filter=Secret", "")
	group := ada.want(201, "POST", "/rest/api/3/group", `{"name":"Developers"}`).at("groupId").(string)
	ada.want(201, "POST", "/rest/api/3/group/user?groupId="+group, `{"accountId":"`+s.mei+`"}`)
	joined := ada.want(200, "GET", auditPath+"?limit=1", "")
	equal(t, "action", joined.at("records", 0, "summary"), "added")
	equal(t, "group", joined.at("records", 0, "objectItem", "name"), "Developers")
	equal(t, "member", joined.at("records", 0, "changedValues", 0, "changedTo"), "Mei Tanaka ("+s.mei+")")
	ada.want(201, "POST", webhookPath, webhookBody("Build", "https://chat.example.com/private?hide=this", `,"secret":"a very quiet secret"`))
	page := ada.want(200, "GET", auditPath+"?limit=1&actor="+s.ada, "")
	equal(t, "actor", page.at("records", 0, "authorKey"), s.ada)
	equal(t, "name", page.at("records", 0, "objectItem", "name"), "Build")
	more := ada.want(200, "GET", auditPath+"?filter=secret&category=projects", "")
	equal(t, "project", more.at("records", 0, "objectItem", "name"), "Secret")
	for _, q := range []string{"limit=1001", "limit=0", "offset=-1", "from=x", "from=2026-12-02&to=2026-12-01", "filter=%00"} {
		ada.want(400, "GET", auditPath+"?"+q, "")
	}
	ctx := t.Context()
	var entries string
	if err := s.db.QueryRow(ctx, "SELECT json_agg(a)::text FROM audit_entries a").Scan(&entries); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"@example.com", "very quiet", "/private", "hide=this", password} {
		if strings.Contains(entries, bad) {
			t.Error("private data in audit storage")
		}
	}
	if !strings.Contains(entries, "chat.example.com") {
		t.Error("missing host")
	}
	for _, sql := range []string{"UPDATE audit_entries SET action='changed'", "DELETE FROM audit_entries"} {
		if _, err := s.db.Exec(ctx, sql); err == nil {
			t.Error("mutable audit log")
		}
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, s.ada, "api"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO groups(name) VALUES('NeverSaved')"); err != nil {
			return err
		}
		var found bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM audit_entries WHERE object_name='NeverSaved')").Scan(&found); err != nil || !found {
			t.Fatal("missing transaction entry", err)
		}
		return pgx.ErrNoRows
	})
	if err != pgx.ErrNoRows {
		t.Fatal(err)
	}
	equal(t, "rolled back", ada.want(200, "GET", auditPath+"?filter=NeverSaved", "").at("total"), 0.0)
}

func TestAdministrationSettings(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei, guest := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.anonymous()
	const notice = "/rest/gidora/1/announcement"
	equal(t, "days", ada.want(200, "GET", administrationSettingsPath, "").at("days"), 180.0)
	mei.want(403, "PUT", administrationSettingsPath, `{"days":30}`)
	for _, body := range []string{`{"days":29}`, `{"days":3651}`} {
		ada.want(400, "PUT", administrationSettingsPath, body)
	}
	ada.want(204, "PUT", administrationSettingsPath, `{"days":30}`)
	equal(t, "days", ada.want(200, "GET", administrationSettingsPath, "").at("days"), 30.0)
	for _, message := range []string{strings.Repeat("a", 501), `\u0000`} {
		ada.want(400, "PUT", bannerPath, `{"message":"`+message+`"}`)
	}
	mei.want(403, "PUT", bannerPath, `{"message":"Hi"}`)
	ada.want(204, "PUT", bannerPath, `{"message":"<b>Hi</b>","isEnabled":true,"visibility":"private"}`)
	guest.want(204, "GET", notice, "")
	equal(t, "text", mei.want(200, "GET", notice, "").at("message"), "<b>Hi</b>")
	ada.want(204, "PUT", bannerPath, `{"visibility":"public"}`)
	equal(t, "public", guest.want(200, "GET", notice, "").at("message"), "<b>Hi</b>")
}
