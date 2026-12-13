// Package notify delivers alert messages to Telegram and Discord.
package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 15 * time.Second}

// Message is one notification.
type Message struct {
	Title string
	Text  string
	Link  string
}

// Send delivers to a channel of the given kind and config.
func Send(kind string, cfg map[string]string, m Message) error {
	switch kind {
	case "telegram":
		return telegram(cfg["botToken"], cfg["chatId"], m)
	case "discord":
		return discord(cfg["webhookUrl"], m)
	}
	return fmt.Errorf("unknown channel %q", kind)
}

func telegram(token, chat string, m Message) error {
	if token == "" || chat == "" {
		return errors.New("Telegram needs a bot token and a chat")
	}
	text := "<b>" + htmlEsc(m.Title) + "</b>\n" + htmlEsc(m.Text)
	if m.Link != "" {
		text += "\n<a href=\"" + htmlEsc(m.Link) + "\">Open in Rouse</a>"
	}
	body, _ := json.Marshal(map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML", "disable_web_page_preview": true})
	resp, err := client.Post("https://api.telegram.org/bot"+url.PathEscape(token)+"/sendMessage", "application/json", bytes.NewReader(body))
	if err != nil {
		return errors.New("couldn't reach Telegram (is the Hub online?)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var e struct {
			Description string `json:"description"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("Telegram said: %s", e.Description)
	}
	return nil
}

// TelegramChats lists chats that recently messaged the bot (setup wizard).
func TelegramChats(token string) ([]map[string]string, error) {
	resp, err := client.Get("https://api.telegram.org/bot" + url.PathEscape(token) + "/getUpdates")
	if err != nil {
		return nil, errors.New("couldn't reach Telegram")
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      []struct {
			Message *struct {
				Chat struct {
					ID        int64  `json:"id"`
					Title     string `json:"title"`
					FirstName string `json:"first_name"`
					Username  string `json:"username"`
					Type      string `json:"type"`
				} `json:"chat"`
			} `json:"message"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if !r.OK {
		return nil, fmt.Errorf("Telegram said: %s (check the bot token)", r.Description)
	}
	seen := map[int64]bool{}
	out := []map[string]string{}
	for _, u := range r.Result {
		if u.Message == nil || seen[u.Message.Chat.ID] {
			continue
		}
		c := u.Message.Chat
		seen[c.ID] = true
		name := c.Title
		if name == "" {
			name = strings.TrimSpace(c.FirstName + " @" + c.Username)
		}
		out = append(out, map[string]string{"id": fmt.Sprint(c.ID), "name": name, "type": c.Type})
	}
	return out, nil
}

func discord(hook string, m Message) error {
	if !strings.HasPrefix(hook, "https://discord.com/api/webhooks/") && !strings.HasPrefix(hook, "https://discordapp.com/api/webhooks/") && !strings.HasPrefix(hook, "https://ptb.discord.com/api/webhooks/") && !strings.HasPrefix(hook, "https://canary.discord.com/api/webhooks/") {
		return errors.New("that doesn't look like a Discord webhook URL")
	}
	desc := m.Text
	if m.Link != "" {
		desc += "\n[Open in Rouse](" + m.Link + ")"
	}
	body, _ := json.Marshal(map[string]any{
		"username": "Rouse",
		"embeds":   []map[string]any{{"title": m.Title, "description": desc, "color": 0xFF8A4C}},
	})
	resp, err := client.Post(hook, "application/json", bytes.NewReader(body))
	if err != nil {
		return errors.New("couldn't reach Discord (is the Hub online?)")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("Discord said %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func htmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
