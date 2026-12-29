package rules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	pb "github.com/vmartinv/opensnitch-zenity/proto"
)

var now = time.Unix(1700000000, 0)

func curl() *pb.Connection {
	return &pb.Connection{
		Protocol: "tcp", DstIp: "93.184.216.34", DstHost: "example.com", DstPort: 443,
		UserId: 1000, ProcessId: 42, ProcessPath: "/usr/bin/curl", ProcessArgs: []string{"curl", "-O", "example.com/A"},
	}
}

type op struct{ typ, operand, data string }

func flatten(o *pb.Operator) []op {
	if o.Type != "list" {
		return []op{{o.Type, o.Operand, o.Data}}
	}
	var out []op
	for _, l := range o.List {
		out = append(out, op{l.Type, l.Operand, l.Data})
	}
	return out
}

func TestBuildScopes(t *testing.T) {
	tests := []struct {
		scope Scope
		want  []op
	}{
		{ScopeProgram, []op{{"simple", "process.path", "/usr/bin/curl"}}},
		{ScopeHost, []op{{"simple", "dest.host", "example.com"}}},
		{ScopeProgramHost, []op{{"simple", "process.path", "/usr/bin/curl"}, {"simple", "dest.host", "example.com"}}},
		{ScopeCommand, []op{{"simple", "process.path", "/usr/bin/curl"}, {"simple", "process.command", "curl -O example.com/A"}}},
		{ScopeCommandHost, []op{{"simple", "process.path", "/usr/bin/curl"}, {"simple", "process.command", "curl -O example.com/A"}, {"simple", "dest.host", "example.com"}}},
	}
	for _, tt := range tests {
		t.Run(string(tt.scope), func(t *testing.T) {
			r, err := Build("allow", "always", tt.scope, curl(), now)
			if err != nil {
				t.Fatal(err)
			}
			got := flatten(r.Operator)
			if len(got) != len(tt.want) {
				t.Fatalf("operators = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("operator %d = %v, want %v", i, got[i], tt.want[i])
				}
			}
			if !r.Enabled || r.Action != "allow" || r.Duration != "always" || r.Created != now.Unix() {
				t.Errorf("rule header wrong: %v", r)
			}
		})
	}
}

func TestListOperatorMatchesStockUI(t *testing.T) {
	r, err := Build("deny", "once", ScopeProgramHost, curl(), now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Operator.Type != "list" || r.Operator.Operand != "list" {
		t.Fatalf("type/operand = %s/%s, want list/list", r.Operator.Type, r.Operator.Operand)
	}
	var data []map[string]string
	if err := json.Unmarshal([]byte(r.Operator.Data), &data); err != nil {
		t.Fatalf("Data is not JSON: %v", err)
	}
	if len(data) != 2 || data[1]["operand"] != "dest.host" || data[1]["data"] != "example.com" {
		t.Errorf("Data = %s", r.Operator.Data)
	}
}

func TestCommandIsCaseSensitive(t *testing.T) {
	r, err := Build("allow", "always", ScopeCommandHost, curl(), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range r.Operator.List {
		if o.Sensitive != (o.Operand == "process.command") {
			t.Errorf("%s: sensitive = %v", o.Operand, o.Sensitive)
		}
	}
}

func TestBuildWrapped(t *testing.T) {
	c := curl()
	c.ProcessPath = "/usr/bin/passt.avx2"
	c.ProcessArgs = strings.Fields("pasta -q -- bwrap --args 9 -- claude --resume")
	r, err := Build("allow", "always", ScopeWrappedHost, c, now)
	if err != nil {
		t.Fatal(err)
	}
	want := []op{
		{"simple", "process.path", "/usr/bin/passt.avx2"},
		{"regexp", "process.command", `(?s)^pasta -q -- bwrap --args [^ ]* -- claude(?: .*)?$`},
		{"simple", "dest.host", "example.com"},
	}
	if got := flatten(r.Operator); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !r.Operator.List[1].Sensitive {
		t.Error("the daemon would lowercase the expression")
	}
	if r.Name != "allow-always-list-usr-bin-passt-avx2-example-com-claude" {
		t.Errorf("name %q", r.Name)
	}
	if r, err = Build("allow", "always", ScopeWrapped, c, now); err != nil || len(r.Operator.List) != 2 {
		t.Errorf("got %v, %v", r, err)
	}
	if _, err := Build("allow", "always", ScopeWrapped, curl(), now); err == nil {
		t.Error("curl wraps nothing")
	}
}

func TestBuildUsesIPWithoutHostname(t *testing.T) {
	c := curl()
	c.DstHost = ""
	r, err := Build("allow", "once", ScopeHost, c, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Operator.Operand != "dest.ip" || r.Operator.Data != "93.184.216.34" {
		t.Errorf("operator = %v", r.Operator)
	}
}

func TestBuildRejectsBadInput(t *testing.T) {
	noPath := curl()
	noPath.ProcessPath = ""
	noArgs := curl()
	noArgs.ProcessArgs = nil
	tests := []struct {
		name             string
		action, duration string
		scope            Scope
		conn             *pb.Connection
	}{
		{"action", "accept", "once", ScopeProgram, curl()},
		{"duration", "allow", "forever", ScopeProgram, curl()},
		{"scope", "allow", "once", "everything", curl()},
		{"missing path", "allow", "once", ScopeProgram, noPath},
		{"missing command", "allow", "once", ScopeCommand, noArgs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Build(tt.action, tt.duration, tt.scope, tt.conn, now); err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestBuildAcceptsDaemonDurations(t *testing.T) {
	for _, d := range Durations {
		if _, err := Build("allow", d, ScopeProgram, curl(), now); err != nil {
			t.Errorf("duration %q: %v", d, err)
		}
	}
}

func TestNameIsFilesystemSafe(t *testing.T) {
	c := curl()
	c.ProcessPath = "/tmp/../evil prog/$(rm -rf)"
	c.DstHost = "a.b/../../etc"
	r, err := Build("allow", "always", ScopeProgramHost, c, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(r.Name, "/. $()") || r.Name == "" {
		t.Errorf("unsafe name %q", r.Name)
	}
	if !strings.HasPrefix(r.Name, "allow-always-list-") {
		t.Errorf("name %q does not follow stock UI pattern", r.Name)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"allow always simple /usr/bin/curl": "allow-always-simple-usr-bin-curl",
		"--Weird__ input!!":                 "weird-input",
		"":                                  "",
		strings.Repeat("a", 200):            strings.Repeat("a", 128),
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDescribe(t *testing.T) {
	list, err := Build("deny", "until restart", ScopeProgramHost, curl(), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		rule *pb.Rule
		want string
	}{
		{list, `deny until restart: "process.path /usr/bin/curl + dest.host example.com" (` + list.Name + `)`},
		{Pause(time.Hour, now), `allow 1h0m0s: "everything" (` + PauseName + `)`},
		{&pb.Rule{Action: "allow", Duration: "5m", Name: "x"}, `allow 5m: "" (x)`},
	} {
		if got := Describe(tt.rule); got != tt.want {
			t.Errorf("got %s, want %s", got, tt.want)
		}
	}
}

func TestPause(t *testing.T) {
	r := Pause(5*time.Minute, now)
	if r.Action != "allow" || !r.Precedence || !r.Enabled || r.Operator.Operand != "true" || r.Name != Slug(r.Name) {
		t.Errorf("rule = %v", r)
	}
	if d, err := time.ParseDuration(r.Duration); err != nil || d != 5*time.Minute {
		t.Errorf("the daemon would not drop it in time: %q", r.Duration)
	}
	// Name order decides which rule the daemon sees first.
	if r.Name >= Slug("allow") {
		t.Errorf("%q does not come first", r.Name)
	}
	if Pause(-time.Second, now).Duration != "1s" {
		t.Error("a pause must always end")
	}
}

func TestFallback(t *testing.T) {
	r := Fallback("deny", curl(), now)
	if r.Duration != "once" || r.Action != "deny" || !r.Enabled || r.Operator.Operand != "process.path" {
		t.Errorf("fallback = %v", r)
	}

	kernel := &pb.Connection{Protocol: "udp", DstIp: "1.1.1.1", DstPort: 53}
	if r := Fallback("allow", kernel, now); r.Operator.Operand != "dest.ip" {
		t.Errorf("fallback without process = %v", r.Operator)
	}

	empty := &pb.Connection{Protocol: "udp"}
	if r := Fallback("deny", empty, now); r.Operator == nil || r.Operator.Data != "udp" || r.Name == "" {
		t.Errorf("fallback for empty connection = %v", r)
	}
}
