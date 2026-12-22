package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/service/ai"
)

// ——— Settings ———

func translatedAI(c *call, s ai.Settings) ai.Settings {
	for i := range s.Providers {
		if p := &s.Providers[i]; p.Problem != nil {
			p.Error = i18n.T(c.client.Lang, *p.Problem)
		}
	}
	return s
}

func (a *api) aiSettings(ctx context.Context, c *call, _ orgPath) (ai.Settings, error) {
	out, err := a.AI.Settings(ctx, c.org)
	return translatedAI(c, out), err
}

type setAIIn struct {
	orgPath
	ifMatch
	ai.Patch
}

func (a *api) setAI(ctx context.Context, c *call, in setAIIn) (ai.Settings, error) {
	out, err := a.AI.SetSettings(ctx, c.who, c.org, in.IfMatch, in.Patch)
	return translatedAI(c, out), err
}

type aiProviderPath struct {
	orgPath
	Provider string `path:"provider" json:"-" enum:"anthropic,openai,google,local"`
}

type connectAIIn struct {
	aiProviderPath
	ai.KeyInput
}

func (a *api) connectAI(ctx context.Context, c *call, in connectAIIn) (ai.Settings, error) {
	out, err := a.AI.Connect(ctx, c.who, c.org, in.Provider, in.KeyInput)
	return translatedAI(c, out), err
}

func (a *api) checkAIKey(ctx context.Context, c *call, in aiProviderPath) (ai.Settings, error) {
	out, err := a.AI.CheckKey(ctx, c.org, in.Provider)
	return translatedAI(c, out), err
}

func (a *api) disconnectAI(ctx context.Context, c *call, in aiProviderPath) (ai.Settings, error) {
	out, err := a.AI.Disconnect(ctx, c.who, c.org, in.Provider)
	return translatedAI(c, out), err
}

func (a *api) aiModels(ctx context.Context, c *call, _ orgPath) (list[llm.Model], error) {
	items, err := a.AI.Models(ctx, c.org)
	return list[llm.Model]{items}, err
}

// ——— Chats ———

func (a *api) aiStatus(ctx context.Context, c *call, _ orgPath) (ai.Status, error) {
	return a.AI.Status(ctx, c.who, c.org)
}

func (a *api) aiChats(ctx context.Context, c *call, _ orgPath) (list[ai.Chat], error) {
	items, err := a.AI.Chats(ctx, c.who, c.org)
	return list[ai.Chat]{items}, err
}

func (a *api) aiChat(ctx context.Context, c *call, in orgItemPath) (ai.Thread, error) {
	out, err := a.AI.Read(ctx, c.who, c.org, in.ID)
	for i := range out.Messages {
		if m := &out.Messages[i]; m.Problem != nil {
			m.Error = i18n.T(c.client.Lang, *m.Problem)
		}
	}
	return out, err
}

type renameChatIn struct {
	orgItemPath
	Title string `json:"title" maxLength:"60"`
}

func (a *api) renameAIChat(ctx context.Context, c *call, in renameChatIn) (empty, error) {
	return empty{}, a.AI.Rename(ctx, c.who, c.org, in.ID, in.Title)
}

func (a *api) deleteAIChat(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.AI.Delete(ctx, c.who, c.org, in.ID)
}

type askIn struct {
	orgPath
	ai.Question
}

func (a *api) askAI(ctx context.Context, c *call, in askIn) (ai.Asked, error) {
	return a.AI.Ask(ctx, c.who, c.org, in.Question)
}

func (a *api) stopAI(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.AI.Stop(ctx, c.who, c.org, in.ID)
}

type answerPath struct {
	orgItemPath
	Message string `path:"message" json:"-"`
}

func (a *api) watchAI(ctx context.Context, c *call, in answerPath) error {
	var send func(text string) bool
	return a.AI.Watch(ctx, c.who, c.org, in.ID, in.Message, eventsPing,
		func() bool { return send(eventAlive) },
		func(u ai.Update) bool {
			if send == nil { // from now on an error has no way to the page
				send = openEvents(c)
			}
			if u.Problem != nil {
				u.Error = i18n.T(c.client.Lang, *u.Problem)
			}
			return send(eventText(u))
		})
}
