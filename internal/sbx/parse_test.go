package sbx

import (
	"reflect"
	"testing"
	"time"
)

func TestParseListJSON(t *testing.T) {
	fixed := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	now = func() time.Time { return fixed }
	defer func() { now = time.Now }()

	tests := []struct {
		name string
		in   string
		want []Sandbox
	}{
		{"empty", ``, []Sandbox{}},
		{"null", `null`, []Sandbox{}},
		{"empty array", `[]`, []Sandbox{}},
		{
			"array with string ports",
			`[{"name":"a","agent":"claude","status":"running","ports":["127.0.0.1:8080->3000/tcp4"],"workspace":"/w","created":"2m"}]`,
			[]Sandbox{{Name: "a", Agent: "claude", Status: "running", Ports: []string{"127.0.0.1:8080->3000/tcp4"}, Workspace: "/w", Created: "2m"}},
		},
		{
			"wrapper object, capitalised keys, structured ports, timestamp",
			`{"Sandboxes":[{"Name":"b","Agent":{"name":"codex"},"State":"stopped","PublishedPorts":[{"HostIP":"127.0.0.1","HostPort":8080,"SandboxPort":3000,"Protocol":"tcp"}],"Workspaces":["/x","/y"],"CreatedAt":"2026-01-01T11:00:00Z"}]}`,
			[]Sandbox{{Name: "b", Agent: "codex", Status: "stopped", Ports: []string{"127.0.0.1:8080->3000/tcp"}, Workspace: "/x, /y", Created: "1h"}},
		},
		{
			"ndjson",
			"{\"name\":\"a\",\"status\":\"running\"}\n{\"name\":\"b\",\"status\":\"stopped\"}\n",
			[]Sandbox{{Name: "a", Status: "running"}, {Name: "b", Status: "stopped"}},
		},
		{
			"wrapper skips empty non-sandbox arrays",
			`{"errors":[],"sandboxes":[{"name":"a"}]}`,
			[]Sandbox{{Name: "a"}},
		},
		{
			"single object with a nested object field",
			`{"name":"solo","agent":{"name":"claude"},"status":"running"}`,
			[]Sandbox{{Name: "solo", Agent: "claude", Status: "running"}},
		},
		{
			"map keyed by name",
			`{"alpha":{"agent":"shell","status":"running"}}`,
			[]Sandbox{{Name: "alpha", Agent: "shell", Status: "running"}},
		},
		{
			"comma-separated port string and unix created",
			`[{"sandbox":"c","ports":"a:1->1/tcp, b:2->2/tcp","created":1767261600}]`,
			[]Sandbox{{Name: "c", Ports: []string{"a:1->1/tcp", "b:2->2/tcp"}, Created: "2h"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseListJSON([]byte(tt.in))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %#v\nwant %#v", got, tt.want)
			}
		})
	}
}

func TestParseListJSONInvalid(t *testing.T) {
	if _, err := ParseListJSON([]byte("SANDBOX AGENT\nfoo bar")); err == nil {
		t.Fatal("expected an error for non-JSON input")
	}
}

func TestParseListTable(t *testing.T) {
	in := `SANDBOX      AGENT    STATUS      PORTS                       WORKSPACE         CREATED
my-sandbox   claude   ● running   127.0.0.1:8080->3000/tcp4   /home/user/proj   2m
other        codex    ○ stopped                               /tmp              3d
`
	got := ParseListTable(in)
	want := []Sandbox{
		{Name: "my-sandbox", Agent: "claude", Status: "● running", Ports: []string{"127.0.0.1:8080->3000/tcp4"}, Workspace: "/home/user/proj", Created: "2m"},
		{Name: "other", Agent: "codex", Status: "○ stopped", Workspace: "/tmp", Created: "3d"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
	if !got[0].Running() || got[1].Running() {
		t.Error("Running() misclassified rows")
	}
	if got[0].CleanStatus() != "running" {
		t.Errorf("CleanStatus = %q", got[0].CleanStatus())
	}
}

func TestParseListTableEmpty(t *testing.T) {
	if got := ParseListTable("SANDBOX   AGENT   STATUS\n"); len(got) != 0 {
		t.Errorf("expected no sandboxes, got %v", got)
	}
	if got := ParseListTable(""); len(got) != 0 {
		t.Errorf("expected no sandboxes, got %v", got)
	}
}
