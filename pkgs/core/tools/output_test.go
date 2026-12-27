package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

var outConf = models.ConfOutput{JSONIndent: 4, CSVInitialColumns: []string{"host"}}

// item is one planned command of the given format.
func item(group int, cmd, osCmd, header string, kind models.ResponseType) models.RunItem {
	return models.RunItem{Group: group, UserCmd: cmd, RootCmd: cmd, RootOSCmd: osCmd, Header: header, Type: kind}
}

func host(name string, items ...models.ItemResult) models.HostResult {
	return models.HostResult{Target: models.Target{Host: name}, Status: models.StatusOK, Items: items, Stream: models.StreamStdout}
}

func ok(index int, output string) models.ItemResult {
	return models.ItemResult{Index: index, Output: output}
}

func process(t *testing.T, plan models.Plan, multi bool, results ...models.HostResult) ([]models.OutputSegment, int) {
	t.Helper()
	segs, code, err := tools.ProcessOutput(plan, results, multi, outConf)
	if err != nil {
		t.Fatalf("ProcessOutput: %v", err)
	}
	return segs, code
}

func wantSegs(t *testing.T, got []models.OutputSegment, want ...models.OutputSegment) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d segments %q, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("segment %d:\n got %q on %s\nwant %q on %s", i, got[i].Text, got[i].Stream, want[i].Text, want[i].Stream)
		}
	}
}

func out(text string) models.OutputSegment {
	return models.OutputSegment{Text: text, Stream: models.StreamStdout}
}
func errOut(text string) models.OutputSegment {
	return models.OutputSegment{Text: text, Stream: models.StreamStderr}
}

func TestOutputSingleNormal(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{
		item(0, "uptime", "uptime", "Uptime", models.ResponseNormal),
		item(1, "kernel", "uname", "Kernel", models.ResponseNormal),
	}}
	segs, code := process(t, plan, false, host("web1", ok(0, "up 3 days"), ok(1, "6.8.0")))
	wantSegs(t, segs, out("--- Uptime ------------------------- \nup 3 days \n\n--- Kernel ------------------------- \n6.8.0 \n"))
	if code != models.ExitOK {
		t.Errorf("exit code %d", code)
	}
}

func TestOutputSingleRawAndEmpty(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{
		item(0, "uptime", "uptime", "Uptime", models.ResponseRaw),
		item(1, "kernel", "uname", "Kernel", models.ResponseRaw),
	}}
	segs, _ := process(t, plan, false, host("web1", ok(0, "up 3 days\n"), ok(1, "6.8.0")))
	wantSegs(t, segs, out("up 3 days\n\n\n6.8.0\n"))

	// Empty raw output prints nothing at all.
	empty := models.Plan{Items: plan.Items[:1]}
	segs, code := process(t, empty, false, host("web1", ok(0, "")))
	wantSegs(t, segs)
	if code != models.ExitOK {
		t.Errorf("exit code %d", code)
	}

	// Empty normal output still shows its header.
	normal := models.Plan{Items: []models.RunItem{item(0, "uptime", "uptime", "Uptime", models.ResponseNormal)}}
	segs, _ = process(t, normal, false, host("web1", ok(0, "")))
	wantSegs(t, segs, out("--- Uptime ------------------------- \n \n"))
}

func TestOutputSingleFailed(t *testing.T) {
	plan := models.Plan{ActionRaw: "uptime", Items: []models.RunItem{item(0, "uptime", "uptime", "Uptime", models.ResponseNormal)}}
	r := host("web1", models.ItemResult{Index: 0, Failed: true, FailReason: "No output or Non-existent", ExitCode: 1})
	r.Stream, r.ExitCode = models.StreamStderr, models.ExitError
	segs, code := process(t, plan, false, r)
	wantSegs(t, segs, errOut("--- Uptime ------------------------- \n"+errman.Inline("No output or Non-existent", "Command: ", "uptime")+" \n"))
	if code != models.ExitError {
		t.Errorf("exit code %d, want %d", code, models.ExitError)
	}

	// A failure with its own message shows that message.
	e := models.NewAppError("tools.no_terminal", nil)
	r = host("web1", models.ItemResult{Index: 0, Failed: true, Err: e, ExitCode: 1})
	segs, _ = process(t, plan, false, r)
	if len(segs) != 1 || !pkgman.Strings_Contains(segs[0].Text, errman.Inline(e.Title, e.Msg)) || e.Title == "" {
		t.Errorf("got %q", segs)
	}
}

func TestOutputSingleNotRun(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{item(0, "uptime", "uptime", "Uptime", models.ResponseJSON)}}
	r := models.HostResult{Target: models.Target{Host: "web1"}, Status: models.StatusConnectFailed, ExitCode: models.ExitError}
	segs, code := process(t, plan, false, r)
	wantSegs(t, segs)
	if code != models.ExitError {
		t.Errorf("exit code %d", code)
	}
}

func TestOutputGroupJoined(t *testing.T) {
	// Several OS commands of one command give one result.
	plan := models.Plan{Items: []models.RunItem{
		item(0, "disk", "df", "Disk", models.ResponseNormal),
		item(0, "disk", "lsblk", "Blocks", models.ResponseNormal),
		item(1, "disk", "df", "Disk", models.ResponseJSON),
		item(1, "disk", "lsblk", "Blocks", models.ResponseJSON),
	}}
	r := host("web1", ok(0, "a"), ok(1, "b"), ok(2, "a"), models.ItemResult{Index: 3, Output: "b", ExitCode: 1})
	segs, _ := process(t, plan, false, r)
	if len(segs) != 2 {
		t.Fatalf("got %q", segs)
	}
	var recs []map[string]any
	if err := pkgman.JSON_Unmarshal([]byte(segs[0].Text), &recs); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"cmd": "disk", "target": "web1", "fh_cmd": "disk", "os_cmd": "df,lsblk",
		"exit_code": float64(1), "output_header": "Disk, Blocks", "output": "a\nb"}
	if len(recs) != 1 || len(recs[0]) != len(want) {
		t.Fatalf("records %v", recs)
	}
	for k, v := range want {
		if recs[0][k] != v {
			t.Errorf("%s = %v, want %v", k, recs[0][k], v)
		}
	}
	if segs[1].Text != "\n--- Disk, Blocks ------------------------- \na\nb \n" {
		t.Errorf("normal block %q", segs[1].Text)
	}
}

func TestOutputJSONSingle(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{item(0, "uptime", "uptime", "Uptime", models.ResponseJSON)}}
	r := host("web1", ok(0, "<up> & \xff"))
	r.Target.Account, r.Target.Port = "alice", 2200
	segs, _ := process(t, plan, false, r)
	want := "[\n    {\n        \"cmd\": \"uptime\",\n        \"target\": \"alice@web1:2200\",\n" +
		"        \"fh_cmd\": \"uptime\",\n        \"os_cmd\": \"uptime\",\n        \"exit_code\": 0,\n" +
		"        \"output_header\": \"Uptime\",\n        \"output\": \"<up> & \uFFFD\"\n    }\n]\n"
	wantSegs(t, segs, out(want))
}

func TestOutputMulti(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{
		item(0, "uptime", "uptime", "Uptime", models.ResponseJSON),
		item(1, "uptime", "uptime", "Uptime", models.ResponseYAML),
		item(2, "uptime", "uptime", "Uptime", models.ResponseCSV),
		item(3, "uptime", "uptime", "Uptime", models.ResponseNormal),
	}}
	web1 := host("web1", ok(0, "up"), ok(1, "up"), ok(2, "up"), ok(3, "up"))
	web2 := models.HostResult{Target: models.Target{Host: "web2"}, Status: models.StatusAuthFailed, Stream: models.StreamStderr}
	web3 := host("web3", ok(0, "up 2"), ok(1, "up 2"), ok(2, `say "hi"`), ok(3, "up 2"))
	web3.Stream = models.StreamStderr
	segs, code := process(t, plan, true, web1, web2, web3)
	if code != models.ExitOK {
		t.Errorf("exit code %d, want 0 when one host ran", code)
	}
	if len(segs) != 5 {
		t.Fatalf("got %d segments: %q", len(segs), segs)
	}

	var list []map[string]any
	if err := pkgman.JSON_Unmarshal([]byte(segs[0].Text), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("JSON hosts %v", list)
	}
	if e, _ := list[1]["web2"].(map[string]any); e["error"] != "auth_failed" {
		t.Errorf("web2 = %v", list[1]["web2"])
	}
	if recs, _ := list[0]["web1"].([]any); len(recs) != 1 || recs[0].(map[string]any)["target"] != nil {
		t.Errorf("web1 = %v (no target field in multi-host output)", list[0]["web1"])
	}

	yaml := segs[1].Text
	for _, part := range []string{"- web1:\n", "- web2:\n", "error: auth_failed", "- web3:\n"} {
		if !pkgman.Strings_Contains(yaml, part) {
			t.Errorf("YAML lacks %q:\n%s", part, yaml)
		}
	}
	// YAML keys come in sorted order.
	last := -1
	for _, k := range []string{"cmd:", "exit_code:", "fh_cmd:", "os_cmd:", "output:", "output_header:"} {
		i := pkgman.Strings_Index(yaml, k)
		if i < last {
			t.Errorf("YAML key %s out of order", k)
		}
		last = i
	}

	wantCSV := "\nhost,uptime\nweb1,\"up\"\nweb2,\"auth_failed\"\nweb3,\"say \"\"hi\"\"\"\n"
	if segs[2].Text != wantCSV {
		t.Errorf("CSV %q, want %q", segs[2].Text, wantCSV)
	}
	if segs[3] != out("\n[web1]\n--- Uptime ------------------------- \nup \n") {
		t.Errorf("web1 block %q", segs[3])
	}
	if segs[4] != errOut("\n[web3]\n--- Uptime ------------------------- \nup 2 \n") {
		t.Errorf("web3 block %q on %s", segs[4].Text, segs[4].Stream)
	}
}

func TestOutputMultiNoneRan(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{
		item(0, "uptime", "uptime", "Uptime", models.ResponseJSON),
		item(1, "uptime", "uptime", "Uptime", models.ResponseNormal),
	}}
	e := models.NewAppError("tools.no_terminal", nil)
	web1 := models.HostResult{Target: models.Target{Host: "web1"}, Status: models.StatusTimeout}
	web2 := models.HostResult{Target: models.Target{Host: "web2"}, Status: models.StatusConnectFailed, Err: e}
	segs, code := process(t, plan, true, web1, web2)
	if code != models.ExitError {
		t.Errorf("exit code %d, want %d", code, models.ExitError)
	}
	if len(segs) != 1 {
		t.Fatalf("want only the JSON block, got %q", segs)
	}
	var list []map[string]map[string]string
	if err := pkgman.JSON_Unmarshal([]byte(segs[0].Text), &list); err != nil {
		t.Fatal(err)
	}
	if list[0]["web1"]["error"] != "timeout" || list[1]["web2"]["error"] != errman.Text(e) {
		t.Errorf("errors %v", list)
	}
}

func TestOutputMultiExitIgnoresItems(t *testing.T) {
	// Item failures on a host that ran do not change the multi-host code.
	plan := models.Plan{Items: []models.RunItem{item(0, "uptime", "uptime", "Uptime", models.ResponseRaw)}}
	r := host("web1", models.ItemResult{Index: 0, Failed: true, FailReason: "timeout", ExitCode: 1})
	r.ExitCode = models.ExitError
	_, code := process(t, plan, true, r)
	if code != models.ExitOK {
		t.Errorf("exit code %d, want 0", code)
	}
}

func TestOutputCSVRepeatsAndNotes(t *testing.T) {
	plan := models.Plan{Items: []models.RunItem{
		{Group: 0, UserCmd: "net", RootCmd: "net", Header: "Net", Type: models.ResponseCSV, ParentNote: "see below"},
		item(1, "net", "ip", "Net", models.ResponseCSV),
		item(2, "net", "ss", "Net", models.ResponseCSV),
		item(3, "kernel", "uname", "Kernel", models.ResponseCSV),
		{Group: 4, UserCmd: "mem", RootCmd: "mem", Header: "Mem", Type: models.ResponseCSV, ParentNote: "a note"},
	}}
	r := host("web1", ok(0, "see below"), ok(1, "first"), ok(2, "second"), ok(3, "6.8.0"), ok(4, "a note"))
	segs, _ := process(t, plan, false, r)
	want := "host,net,kernel,mem\nweb1,\"first\",\"6.8.0\",\"a note\"\n"
	wantSegs(t, segs, out(want))
}

func TestOutputEmptyPlan(t *testing.T) {
	segs, code := process(t, models.Plan{}, false, host("web1"))
	wantSegs(t, segs)
	if code != models.ExitOK {
		t.Errorf("exit code %d", code)
	}
}
