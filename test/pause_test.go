package test

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/vmartinv/opensnitch-zenity/internal/prompt"
	"github.com/vmartinv/opensnitch-zenity/internal/rules"
	"github.com/vmartinv/opensnitch-zenity/internal/server"
	pb "github.com/vmartinv/opensnitch-zenity/proto"
)

// daemon does what opensnitchd does with one connection to the UI: subscribe,
// then act on notifications until the UI closes the stream.
type daemon struct {
	t      *testing.T
	client pb.UIClient
	rules  []*pb.Rule
}

// connect returns the default action the UI set, and a channel that gets the
// deleted rule names once the UI closes the stream.
func (d *daemon) connect() (config string, closed chan []string) {
	d.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	d.t.Cleanup(cancel)
	cfg, err := d.client.Subscribe(ctx, &pb.ClientConfig{Config: `{"DefaultAction":"allow"}`, Rules: d.rules})
	if err != nil {
		d.t.Fatal(err)
	}
	stream, err := d.client.Notifications(ctx)
	if err != nil {
		d.t.Fatal(err)
	}
	stream.Send(&pb.NotificationReply{Code: pb.NotificationReplyCode_OK})
	closed = make(chan []string, 1)
	go func() {
		var deleted []string
		for {
			n, err := stream.Recv()
			if err != nil {
				if err != io.EOF && ctx.Err() == nil { // not the end of the test
					d.t.Errorf("stream: %v", err)
				}
				closed <- deleted
				return
			}
			if n.Type != pb.Action_DELETE_RULE {
				d.t.Errorf("unexpected notification %v", n)
			}
			for _, r := range n.Rules {
				deleted = append(deleted, r.Name)
			}
			stream.Send(&pb.NotificationReply{Id: n.Id, Code: pb.NotificationReplyCode_OK})
		}
	}()
	return cfg.Config, closed
}

func (d *daemon) wait(closed chan []string) []string {
	d.t.Helper()
	select {
	case deleted := <-closed:
		return deleted
	case <-time.After(10 * time.Second):
		d.t.Fatal("the UI did not close the stream")
		return nil
	}
}

func startPausable(t *testing.T, p prompt.Prompter) (*daemon, chan func(), chan struct{}) {
	sock := filepath.Join(t.TempDir(), "osui.sock")
	lis, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	resume, ended := make(chan func(), 1), make(chan struct{}, 1)
	s := server.New(p, gate{}, "deny", nil)
	s.OnPause = func(_ time.Time, r func()) func() {
		resume <- r
		return func() { ended <- struct{}{} }
	}
	srv := grpc.NewServer()
	pb.RegisterUIServer(srv, s)
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("unix://"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &daemon{t: t, client: pb.NewUIClient(conn)}, resume, ended
}

const (
	allowing = `{"DefaultAction":"allow"}`
	denying  = `{"DefaultAction":"deny"}`
)

func TestPauseAndResume(t *testing.T) {
	t.Parallel()
	p := &fakePrompter{choice: prompt.Choice{Action: "allow", Duration: "1h", Scope: rules.ScopeEverything}}
	d, resume, ended := startPausable(t, p)

	config, closed := d.connect()
	if config != denying {
		t.Errorf("before: %s", config)
	}
	r, err := d.client.AskRule(context.Background(), curl())
	if err != nil || r.Name != rules.PauseName || !r.Precedence || r.Duration != "1h0m0s" {
		t.Fatalf("pause rule = %v, %v", r, err)
	}
	if deleted := d.wait(closed); len(deleted) != 0 {
		t.Errorf("deleted %v at the start", deleted)
	}

	d.rules = []*pb.Rule{r}
	config, closed = d.connect()
	if config != allowing {
		t.Errorf("while paused: %s", config)
	}
	// As after a daemon restart, which loses the rule.
	other := curl()
	other.DstHost = "other.example"
	if r, err := d.client.AskRule(context.Background(), other); err != nil || r.Name != rules.PauseName {
		t.Errorf("asked while paused: %v, %v", r, err)
	}
	if n := p.calls.Load(); n != 1 {
		t.Errorf("prompted %d times, want 1", n)
	}

	(<-resume)()
	if deleted := d.wait(closed); len(deleted) != 1 || deleted[0] != rules.PauseName {
		t.Errorf("resume deleted %v", deleted)
	}
	<-ended
	d.rules = nil
	if config, _ = d.connect(); config != denying {
		t.Errorf("after: %s", config)
	}
}

func TestPauseEndsByItself(t *testing.T) {
	t.Parallel()
	d, resume, ended := startPausable(t, &fakePrompter{choice: prompt.Choice{Action: "allow", Duration: "2s", Scope: rules.ScopeEverything}})
	_, closed := d.connect()
	if _, err := d.client.AskRule(context.Background(), curl()); err != nil {
		t.Fatal(err)
	}
	d.wait(closed)
	config, closed := d.connect()
	if config != allowing {
		t.Errorf("while paused: %s", config)
	}
	d.wait(closed)
	<-ended
	if config, _ = d.connect(); config != denying {
		t.Errorf("after: %s", config)
	}
	(<-resume)() // too late, must do nothing
	select {
	case <-ended:
		t.Error("ended twice")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestRestartEndsPause(t *testing.T) {
	t.Parallel()
	d, _, _ := startPausable(t, &fakePrompter{})
	left := rules.Pause(time.Hour, time.Now())
	left.Name += "-2"
	keep := &pb.Rule{Name: "allow-always-simple-example-com"}
	d.rules = []*pb.Rule{left, keep}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg, err := d.client.Subscribe(ctx, &pb.ClientConfig{Config: allowing, Rules: d.rules})
	if err != nil || cfg.Config != denying {
		t.Fatalf("got %v, %v", cfg, err)
	}
	stream, err := d.client.Notifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	n, err := stream.Recv()
	if err != nil || n.Type != pb.Action_DELETE_RULE || len(n.Rules) != 1 || n.Rules[0].Name != left.Name {
		t.Fatalf("got %v, %v", n, err)
	}
	stream.Send(&pb.NotificationReply{Id: n.Id})
}
