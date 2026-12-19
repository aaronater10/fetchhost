package tools

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// ProcessOutput turns the host results into the text to print and the exit
// code. The parts come in a fixed order: JSON, YAML, CSV, then normal and raw
// text. Print each one as it is, to its own stream.
func ProcessOutput(plan models.Plan, results []models.HostResult, isMulti bool, conf models.ConfOutput) ([]models.OutputSegment, int, *models.AppError) {
	hosts := make([]hostOutput, 0, len(results))
	code := models.ExitOK
	anyRan := false
	for _, r := range results {
		hosts = append(hosts, newHostOutput(plan, r))
		anyRan = anyRan || r.Status == models.StatusOK
		if !isMulti {
			code = r.ExitCode
		}
	}
	if !anyRan {
		code = models.ExitError
		if !isMulti {
			return nil, code, nil // the error is already logged
		}
	}

	var blocks []models.OutputSegment
	add := func(text string, stream models.Stream) {
		if text != "" {
			blocks = append(blocks, models.OutputSegment{Text: text, Stream: stream})
		}
	}

	for _, format := range []struct {
		kind  models.ResponseType
		build func() (string, error)
	}{
		{models.ResponseJSON, func() (string, error) { return buildJSON(hosts, isMulti, conf.JSONIndent) }},
		{models.ResponseYAML, func() (string, error) { return buildYAML(hosts, isMulti) }},
		{models.ResponseCSV, func() (string, error) { return buildCSV(plan, hosts, conf.CSVInitialColumns), nil }},
	} {
		if !planHas(plan, format.kind) {
			continue
		}
		text, err := format.build()
		if err != nil {
			return nil, models.ExitError, models.NewAppError("errman.internal", err)
		}
		add(text, models.StreamStdout)
	}
	for _, h := range hosts {
		text := h.plainText()
		if text != "" && isMulti {
			text = "[" + h.name + "]\n" + text
		}
		add(text, h.stream)
	}

	// Every block ends its last line, and a blank line goes between blocks.
	for i := range blocks {
		blocks[i].Text = pkgman.Strings_TrimSuffix(blocks[i].Text, "\n") + "\n"
		if i > 0 {
			blocks[i].Text = "\n" + blocks[i].Text
		}
	}
	return blocks, code, nil
}

func planHas(plan models.Plan, kind models.ResponseType) bool {
	for _, item := range plan.Items {
		if item.Type == kind {
			return true
		}
	}
	return false
}

////////////////////////////////////////////////////////////////////
// Results per command

// cmdOutput is the one result of one command, even when it ran several OS
// commands.
type cmdOutput struct {
	kind                      models.ResponseType
	cmd, fhCmd, osCmd, header string
	output                    string
	exitCode                  int
	isNote                    bool
}

// hostOutput is one host, ready to be written in any format. failure is set
// when the host could not run, and it then has no commands.
type hostOutput struct {
	name    string
	stream  models.Stream
	failure string
	cmds    []cmdOutput
}

func newHostOutput(plan models.Plan, r models.HostResult) hostOutput {
	h := hostOutput{name: r.Target.Label(), stream: r.Stream}
	if r.Status != models.StatusOK {
		h.failure = r.Status.String()
		if r.Err != nil {
			h.failure = errman.Text(r.Err)
		}
		return h
	}

	lastGroup := -1
	for _, res := range r.Items {
		item := plan.Items[res.Index]
		text := res.Output
		if res.Failed {
			text = failText(res, plan.ActionRaw)
		}
		if item.Group != lastGroup {
			lastGroup = item.Group
			h.cmds = append(h.cmds, cmdOutput{
				kind: item.Type, cmd: item.UserCmd, fhCmd: item.RootCmd, osCmd: item.RootOSCmd,
				header: item.Header, output: text, exitCode: res.ExitCode, isNote: item.ParentNote != "",
			})
			continue
		}
		c := &h.cmds[len(h.cmds)-1]
		c.osCmd += "," + item.RootOSCmd
		c.header += ", " + item.Header
		c.output += "\n" + text
		c.exitCode = max(c.exitCode, res.ExitCode)
	}
	return h
}

// failText is what a failed command shows in place of its output.
func failText(r models.ItemResult, actionRaw string) string {
	if r.Err != nil {
		errman.Resolve(r.Err)
		return errman.Inline(r.Err.Title, r.Err.Msg)
	}
	return errman.Inline(r.FailReason, "Command: ", actionRaw)
}

////////////////////////////////////////////////////////////////////
// Normal and raw

func (h hostOutput) plainText() string {
	var b pkgman.Strings_Builder
	for _, c := range h.cmds {
		switch c.kind {
		case models.ResponseNormal:
			b.WriteString("--- " + c.header + " ------------------------- \n" + c.output + " \n\n")
		case models.ResponseRaw:
			b.WriteString(c.output + "\n\n")
		}
	}
	return pkgman.Strings_TrimSuffix(b.String(), "\n\n")
}

////////////////////////////////////////////////////////////////////
// JSON and YAML

// record is one command in JSON. The field order is the output order.
type record struct {
	Cmd          string `json:"cmd"`
	Target       string `json:"target,omitempty"` // single host only
	FHCmd        string `json:"fh_cmd"`
	OSCmd        string `json:"os_cmd"`
	ExitCode     int    `json:"exit_code"`
	OutputHeader string `json:"output_header"`
	Output       string `json:"output"`
}

type hostError struct {
	Error string `json:"error"`
}

// sorted returns the record as a map, which YAML writes in key order.
func (r record) sorted() map[string]any {
	m := map[string]any{
		"cmd": r.Cmd, "fh_cmd": r.FHCmd, "os_cmd": r.OSCmd, "exit_code": r.ExitCode,
		"output_header": r.OutputHeader, "output": r.Output,
	}
	if r.Target != "" {
		m["target"] = r.Target
	}
	return m
}

func (h hostOutput) records(kind models.ResponseType, isMulti bool) []record {
	out := []record{}
	for _, c := range h.cmds {
		if c.kind != kind {
			continue
		}
		r := record{Cmd: c.cmd, FHCmd: c.fhCmd, OSCmd: c.osCmd, ExitCode: c.exitCode,
			OutputHeader: c.header, Output: validText(c.output)}
		if !isMulti {
			r.Target = h.name
		}
		out = append(out, r)
	}
	return out
}

func buildJSON(hosts []hostOutput, isMulti bool, indent int) (string, error) {
	var data any
	if isMulti {
		list := make([]map[string]any, 0, len(hosts))
		for _, h := range hosts {
			if h.failure != "" {
				list = append(list, map[string]any{h.name: hostError{validText(h.failure)}})
				continue
			}
			list = append(list, map[string]any{h.name: h.records(models.ResponseJSON, true)})
		}
		data = list
	} else {
		data = hosts[0].records(models.ResponseJSON, false)
	}

	var b pkgman.Bytes_Buffer
	enc := pkgman.JSON_NewEncoder(&b)
	enc.SetEscapeHTML(false) // keep <, > and & readable
	enc.SetIndent("", pkgman.Strings_Repeat(" ", indent))
	err := enc.Encode(data)
	return b.String(), err
}

func buildYAML(hosts []hostOutput, isMulti bool) (string, error) {
	records := func(h hostOutput) []map[string]any {
		out := []map[string]any{}
		for _, r := range h.records(models.ResponseYAML, isMulti) {
			out = append(out, r.sorted())
		}
		return out
	}

	var data any
	if isMulti {
		list := make([]map[string]any, 0, len(hosts))
		for _, h := range hosts {
			if h.failure != "" {
				list = append(list, map[string]any{h.name: map[string]any{"error": validText(h.failure)}})
				continue
			}
			list = append(list, map[string]any{h.name: records(h)})
		}
		data = list
	} else {
		data = records(hosts[0])
	}

	var b pkgman.Bytes_Buffer
	enc := pkgman.YAML_NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(data); err != nil {
		return "", err
	}
	err := enc.Close()
	return b.String(), err
}

// validText swaps bytes that are not UTF-8, which JSON and YAML cannot hold.
func validText(s string) string {
	return pkgman.Strings_ToValidUTF8(s, "\uFFFD")
}

////////////////////////////////////////////////////////////////////
// CSV

// buildCSV writes one row per host and one column per command. When a command
// ran more than once, its column holds the first real output, or the note if
// there is nothing else.
func buildCSV(plan models.Plan, hosts []hostOutput, firstColumns []string) string {
	var names []string
	column := map[string]int{}
	for _, item := range plan.Items {
		if item.Type != models.ResponseCSV {
			continue
		}
		if _, seen := column[item.RootCmd]; !seen {
			column[item.RootCmd] = len(names)
			names = append(names, item.RootCmd)
		}
	}

	var b pkgman.Strings_Builder
	b.WriteString(pkgman.Strings_Join(append(append([]string{}, firstColumns...), names...), ",") + "\n")
	for _, h := range hosts {
		cells := make([]string, len(names))
		filled := make([]bool, len(names)) // with a real output
		if h.failure != "" {
			cells[0] = h.failure
		}
		for _, c := range h.cmds {
			if c.kind != models.ResponseCSV {
				continue
			}
			i := column[c.fhCmd]
			if filled[i] || (c.isNote && cells[i] != "") {
				continue
			}
			cells[i], filled[i] = c.output, !c.isNote
		}
		b.WriteString(h.name)
		for _, cell := range cells {
			b.WriteString(`,"` + pkgman.Strings_ReplaceAll(cell, `"`, `""`) + `"`)
		}
		b.WriteString("\n")
	}
	return b.String()
}
