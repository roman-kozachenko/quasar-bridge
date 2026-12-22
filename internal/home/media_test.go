package home

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"github.com/skrashevich/quasar-bridge/internal/llm"
)

// mediaFixture is a Home Assistant with one speaker, "Echo Spot".
type mediaFixture struct {
	calls []map[string]any
}

func (f *mediaFixture) Call(_ context.Context, name string, args map[string]any) (jsontext.Value, error) {
	var value any
	switch name {
	case "ha_get_skill_guide":
		value = map[string]any{"success": true, "content": "fixture"}
	case "ha_search":
		value = map[string]any{"entities": []any{map[string]any{"entity_id": "media_player.echo_spot", "friendly_name": "Echo Spot", "state": "idle"}}, "has_more": false}
	case "ha_call_service":
		f.calls = append(f.calls, args)
		value = map[string]any{"success": true}
	case "ha_get_entity_exposure":
		value = map[string]any{"success": true, "exposed_to": map[string]any{"conversation": true}}
	case "ha_get_state":
		value = map[string]any{"data": map[string]any{"entity_id": "media_player.echo_spot", "state": "playing"}}
	default:
		panic("unexpected tool")
	}
	data, _ := json.Marshal(value)
	return data, nil
}

func mediaPlan(data map[string]any) plannerFunc {
	return func(context.Context, []llm.Message, bool) (string, error) {
		b, _ := json.Marshal(map[string]any{"answer": "Включаю", "actions": []any{map[string]any{"domain": "media_player", "service": "play_media", "entity_id": "media_player.echo_spot", "data": data}}})
		return string(b), nil
	}
}

// User story: "Алиса, включи музыку на Echo Spot" starts the music on that speaker.
func TestHomePlaysMusicOnNamedSpeaker(t *testing.T) {
	f := &mediaFixture{}
	c := Controller{Tools: f, Planner: mediaPlan(map[string]any{"media_id": "Земфира", "media_type": "artist"})}
	answer, err := c.Handle(t.Context(), "Включи музыку Земфира на Echo Spot")
	if err != nil || len(f.calls) != 1 {
		t.Fatalf("answer=%q err=%v calls=%d", answer, err, len(f.calls))
	}
	call := f.calls[0]
	data, _ := call["data"].(map[string]any)
	if call["domain"] != "media_player" || call["service"] != "play_media" || call["entity_id"] != "media_player.echo_spot" || data["media_id"] != "Земфира" {
		t.Fatalf("wrong service call: %v", call)
	}
	if !strings.HasPrefix(answer, "Команда отправлена") {
		t.Fatalf("playback must not be reported as confirmed: %q", answer)
	}
}

func TestHomeRejectsUnsafeMediaRequests(t *testing.T) {
	for name, data := range map[string]map[string]any{
		"web address":  {"media_id": "https://example.org/stream.mp3", "media_type": "music"},
		"empty":        {"media_id": " ", "media_type": "track"},
		"unknown type": {"media_id": "Земфира", "media_type": "app"},
		"no type":      {"media_id": "Земфира"},
		"extra key":    {"media_id": "Земфира", "media_type": "artist", "extra": map[string]any{"a": 1}},
		"too long":     {"media_id": strings.Repeat("а", 201), "media_type": "track"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &mediaFixture{}
			c := Controller{Tools: f, Planner: mediaPlan(data)}
			if _, err := c.Handle(t.Context(), "Включи музыку на Echo Spot"); err == nil || len(f.calls) != 0 {
				t.Fatalf("err=%v calls=%d", err, len(f.calls))
			}
		})
	}
}

func TestMusicWordsSelectMediaPlayers(t *testing.T) {
	for _, text := range []string{"включи музыку на кухне", "поставь песню", "включи радио", "включи мой плейлист", "поставь альбом"} {
		if !slices.Contains(controlDomains(text), "media_player") {
			t.Errorf("%q does not look at media players", text)
		}
	}
}
