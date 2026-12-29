package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/vmartinv/opensnitch-zenity/internal/prompt"
	"github.com/vmartinv/opensnitch-zenity/internal/rules"
	pb "github.com/vmartinv/opensnitch-zenity/proto"
)

type fakePrompter struct {
	action string
	calls  int
}

func (f *fakePrompter) Prompt(context.Context, *pb.Connection) (prompt.Choice, error) {
	f.calls++
	return prompt.Choice{Action: f.action, Duration: rules.DurationOnce, Scope: rules.ScopeProgram}, nil
}

type openGate struct{}

func (openGate) Usable(context.Context) error { return nil }

func TestSubscribeSetsDefaultAction(t *testing.T) {
	for action, want := range map[string]string{"deny": "deny", "reject": "deny", "allow": "allow"} {
		cfg := &pb.ClientConfig{Name: "h", Config: `{"DefaultAction":"allow","InterceptUnknown":false,"Stats":{"MaxEvents":250}}`}
		got, err := New(nil, nil, action, nil).Subscribe(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			DefaultAction string
			Stats         struct{ MaxEvents int }
		}
		if err := json.Unmarshal([]byte(got.Config), &c); err != nil {
			t.Fatal(err)
		}
		if c.DefaultAction != want || c.Stats.MaxEvents != 250 || got.Name != "h" {
			t.Errorf("default_action %s: got %v, want %s and the rest unchanged", action, got, want)
		}
	}
	for _, bad := range []string{"", "null", "{"} {
		got, err := New(nil, nil, "deny", nil).Subscribe(context.Background(), &pb.ClientConfig{Config: bad})
		if err != nil || got.Config != bad {
			t.Errorf("config %q: got %v, %v", bad, got, err)
		}
	}
}

func TestDenyOnceCoversResentPackets(t *testing.T) {
	type step struct {
		after   time.Duration
		port    uint32
		prompts int // so far
	}
	for action, steps := range map[string][]step{
		"deny": {
			{0, 50000, 1},
			{10 * time.Second, 50000, 1}, // same connection, sent again
			{0, 50001, 2},                // a new one
			{DeniedWindow + time.Second, 50000, 3},
		},
		"allow": {
			{0, 50000, 1},
			{10 * time.Second, 50000, 2},
		},
	} {
		p := &fakePrompter{action: action}
		s := New(p, openGate{}, "deny", nil)
		now := time.Unix(1700000000, 0)
		s.now = func() time.Time { return now }
		for i, st := range steps {
			now = now.Add(st.after)
			r, err := s.AskRule(context.Background(), &pb.Connection{
				Protocol: "tcp", SrcIp: "10.0.0.2", SrcPort: st.port, DstIp: "1.2.3.4", DstPort: 443, ProcessPath: "/usr/bin/curl",
			})
			if err != nil || r.Action != action {
				t.Fatalf("got %v, %v", r, err)
			}
			if p.calls != st.prompts {
				t.Errorf("%s once, step %d: prompted %d times, want %d", action, i, p.calls, st.prompts)
			}
		}
	}
}
