package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/notify"
)

const (
	logPage    = 100
	logPageMax = 300
)

// ——— Rules ———

func (a *api) alertRules(ctx context.Context, c *call, _ orgPath) (list[alerts.Rule], error) {
	items, err := a.Alerts.Rules(ctx, c.org)
	return list[alerts.Rule]{items}, err
}

type createRuleIn struct {
	orgPath
	alerts.RuleInput
}

func (a *api) createAlertRule(ctx context.Context, c *call, in createRuleIn) (alerts.Rule, error) {
	return a.Alerts.CreateRule(ctx, c.who, c.org, in.RuleInput)
}

type templateRulesIn struct {
	orgPath
	alerts.TemplateInput
}

func (a *api) setTemplateRules(ctx context.Context, c *call, in templateRulesIn) (list[alerts.Rule], error) {
	items, err := a.Alerts.SetTemplates(ctx, c.who, c.org, in.TemplateInput)
	return list[alerts.Rule]{items}, err
}

type updateRuleIn struct {
	orgItemPath
	ifMatch
	alerts.RuleInput
}

func (a *api) updateAlertRule(ctx context.Context, c *call, in updateRuleIn) (alerts.Rule, error) {
	return a.Alerts.UpdateRule(ctx, c.who, c.org, in.IfMatch, in.ID, in.RuleInput)
}

func (a *api) deleteAlertRule(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Alerts.DeleteRule(ctx, c.who, c.org, in.ID)
}

type previewRuleIn struct {
	orgPath
	alerts.PreviewInput
}

func (a *api) previewAlertRule(ctx context.Context, c *call, in previewRuleIn) (alerts.Preview, error) {
	return a.Alerts.Preview(ctx, c.org, in.PreviewInput)
}

type previewLogRuleIn struct {
	orgPath
	alerts.LogPreviewInput
}

func (a *api) previewLogRule(ctx context.Context, c *call, in previewLogRuleIn) (alerts.LogPreview, error) {
	return a.Alerts.PreviewLogs(ctx, c.org, in.LogPreviewInput)
}

// ——— Alerts ———

func (a *api) alerts(ctx context.Context, c *call, _ orgPath) (list[alerts.Alert], error) {
	items, err := a.Alerts.Active(ctx, c.org)
	return list[alerts.Alert]{items}, err
}

func (a *api) alert(ctx context.Context, c *call, in orgItemPath) (alerts.Details, error) {
	return a.Alerts.Get(ctx, c.org, in.ID)
}

type ackIn struct {
	orgItemPath
	Note string `json:"note,omitempty" maxLength:"500"`
}

func (a *api) ackAlert(ctx context.Context, c *call, in ackIn) (empty, error) {
	return empty{}, a.Alerts.Acknowledge(ctx, c.who, c.org, in.ID, true, in.Note)
}

func (a *api) unackAlert(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Alerts.Acknowledge(ctx, c.who, c.org, in.ID, false, "")
}

type cursorIn struct {
	orgPath
	Cursor string `query:"cursor" json:"-"`
	Limit  int64  `query:"limit" json:"-" description:"300 at most"`
}

func (in cursorIn) limit() int64 {
	if in.Limit <= 0 {
		return logPage
	}
	return min(in.Limit, logPageMax)
}

type eventsIn struct {
	cursorIn
	Project string `query:"project" json:"-"`
	Who     string `query:"who" json:"-" enum:"people,alerts" description:"What people did, or what happened by itself"`
}

func (a *api) alertEvents(ctx context.Context, c *call, in eventsIn) (alerts.EventPage, error) {
	return a.Alerts.Events(ctx, c.org, alerts.EventFilter{Project: in.Project, Who: in.Who, Cursor: in.Cursor, Limit: in.limit()})
}

// ——— Silences ———

func (a *api) silences(ctx context.Context, c *call, _ orgPath) (list[alerts.Silence], error) {
	items, err := a.Alerts.Silences(ctx, c.org)
	return list[alerts.Silence]{items}, err
}

type createSilenceIn struct {
	orgPath
	alerts.SilenceInput
}

func (a *api) createSilence(ctx context.Context, c *call, in createSilenceIn) (alerts.Silence, error) {
	return a.Alerts.SaveSilence(ctx, c.who, c.org, "", in.SilenceInput)
}

type updateSilenceIn struct {
	orgItemPath
	alerts.SilenceInput
}

func (a *api) updateSilence(ctx context.Context, c *call, in updateSilenceIn) (alerts.Silence, error) {
	return a.Alerts.SaveSilence(ctx, c.who, c.org, in.ID, in.SilenceInput)
}

func (a *api) endSilence(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Alerts.EndSilence(ctx, c.who, c.org, in.ID)
}

// ——— Channels ———

func (a *api) channels(ctx context.Context, c *call, _ orgPath) (list[notify.Channel], error) {
	items, err := a.Notify.Channels(ctx, c.org)
	return list[notify.Channel]{items}, err
}

type createChannelIn struct {
	orgPath
	notify.ChannelInput
}

func (a *api) createChannel(ctx context.Context, c *call, in createChannelIn) (notify.Channel, error) {
	return a.Notify.CreateChannel(ctx, c.who, c.org, in.ChannelInput)
}

type updateChannelIn struct {
	orgItemPath
	ifMatch
	notify.ChannelInput
}

func (a *api) updateChannel(ctx context.Context, c *call, in updateChannelIn) (notify.Channel, error) {
	return a.Notify.UpdateChannel(ctx, c.who, c.org, in.IfMatch, in.ID, in.ChannelInput)
}

func (a *api) deleteChannel(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Notify.DeleteChannel(ctx, c.who, c.org, in.ID)
}

type giveChannelsIn struct {
	orgPath
	notify.GiveInput
}

func (a *api) giveChannels(ctx context.Context, c *call, in giveChannelsIn) (notify.Given, error) {
	return a.Notify.Give(ctx, c.who, c.org, in.GiveInput)
}

type testChannelIn struct {
	orgPath
	notify.TestInput
}

func (a *api) testChannel(ctx context.Context, c *call, in testChannelIn) (notify.TestResult, error) {
	return a.Notify.Test(ctx, c.org, in.TestInput)
}

// ——— Routes ———

func (a *api) notifyRoutes(ctx context.Context, c *call, _ orgPath) (list[notify.Route], error) {
	items, err := a.Notify.Routes(ctx, c.org)
	return list[notify.Route]{items}, err
}

type createRouteIn struct {
	orgPath
	notify.RouteInput
}

func (a *api) createRoute(ctx context.Context, c *call, in createRouteIn) (notify.Route, error) {
	return a.Notify.SaveRoute(ctx, c.who, c.org, 0, "", in.RouteInput)
}

type updateRouteIn struct {
	orgItemPath
	ifMatch
	notify.RouteInput
}

func (a *api) updateRoute(ctx context.Context, c *call, in updateRouteIn) (notify.Route, error) {
	return a.Notify.SaveRoute(ctx, c.who, c.org, in.IfMatch, in.ID, in.RouteInput)
}

func (a *api) deleteRoute(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Notify.DeleteRoute(ctx, c.who, c.org, in.ID)
}

type reorderIn struct {
	orgPath
	IDs []string `json:"ids" description:"All routes except the default one, the first one is checked first"`
}

func (a *api) reorderRoutes(ctx context.Context, c *call, in reorderIn) (list[notify.Route], error) {
	items, err := a.Notify.ReorderRoutes(ctx, c.who, c.org, in.IDs)
	return list[notify.Route]{items}, err
}

type simulateIn struct {
	orgPath
	Labels map[string]string `json:"labels"`
}

func (a *api) simulateRoutes(ctx context.Context, c *call, in simulateIn) (notify.Way, error) {
	if len(in.Labels) > 100 {
		return notify.Way{}, apperr.Field("labels", "err.tooMany", "n", 100)
	}
	way, err := a.Notify.Ways(ctx, c.org.Org.ID)
	if err != nil {
		return notify.Way{}, err
	}
	return way(in.Labels), nil
}

type deliveriesIn struct {
	cursorIn
	Channel string `query:"channel" json:"-" description:"Id of a channel, all of them by default"`
	Status  string `query:"status" json:"-" enum:"queued,ok,error,silenced,skipped"`
	Alert   string `query:"alert" json:"-" description:"Id of an alert"`
}

func (a *api) deliveries(ctx context.Context, c *call, in deliveriesIn) (notify.DeliveryPage, error) {
	return a.Notify.Deliveries(ctx, c.org, notify.DeliveryFilter{Channel: in.Channel, Status: in.Status, Alert: in.Alert, Cursor: in.Cursor, Limit: in.limit()})
}

// ——— Personal messages ———

func (a *api) telegramLinks(ctx context.Context, c *call, _ none) (list[notify.TelegramLink], error) {
	items, err := a.Notify.TelegramLinks(ctx, c.who)
	return list[notify.TelegramLink]{items}, err
}

type telegramIn struct {
	Org string `path:"org" json:"-" description:"Short name of the organization whose bot writes"`
}

func (a *api) startTelegram(ctx context.Context, c *call, in telegramIn) (notify.StartedLink, error) {
	return a.Notify.StartTelegram(ctx, c.who, in.Org)
}

func (a *api) unlinkTelegram(ctx context.Context, c *call, in telegramIn) (empty, error) {
	return empty{}, a.Notify.UnlinkTelegram(ctx, c.who, in.Org)
}

func (a *api) pushState(ctx context.Context, c *call, _ none) (notify.PushState, error) {
	return a.Notify.PushState(ctx, c.who)
}

func (a *api) addPush(ctx context.Context, c *call, in notify.Subscription) (notify.PushDevice, error) {
	return a.Notify.AddPush(ctx, c.who, in)
}

func (a *api) removePush(ctx context.Context, c *call, in idPath) (empty, error) {
	return empty{}, a.Notify.RemovePush(ctx, c.who, in.ID)
}

func (a *api) testPush(ctx context.Context, c *call, in idPath) (notify.TestResult, error) {
	return a.Notify.TestPush(ctx, c.who, in.ID)
}
