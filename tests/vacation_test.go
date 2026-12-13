package tests

import (
	"context"
	"fmt"
	"net/textproto"
	"strings"
	"testing"

	"github.com/foxcpp/go-sieve"
	"github.com/foxcpp/go-sieve/interp"
)

// TestVacation runs the vacation action through the script API and reads the
// response the runtime records for the envelope sender.
func TestVacation(t *testing.T) {
	cases := []struct {
		name   string
		script string
		from   string
		want   *interp.VacationResponse // nil: no response recorded
	}{
		{
			name:   "basic",
			script: `require ["vacation"]; vacation "I'm on vacation.";`,
			from:   "sender@example.org",
			want:   &interp.VacationResponse{Subject: "Automated reply", Body: "I'm on vacation.", Days: 7, Handle: "I'm on vacation.<default-subject><default-from><NO-MIME>"},
		},
		{
			name: "with parameters",
			script: `require ["vacation"];
			vacation :days 14 :subject "Out of Office" :from "me@example.com"
				:addresses ["me@example.com", "me2@example.com"]
				:mime :handle "vacation-001"
				"I'm on vacation until next week.";`,
			from: "sender@example.org",
			want: &interp.VacationResponse{From: "me@example.com", Subject: "Out of Office", Body: "I'm on vacation until next week.", IsMime: true, Days: 14, Handle: "vacation-001",
				Addresses: []string{"me@example.com", "me2@example.com"}, SubjectGiven: true, PeriodGiven: true, PeriodSeconds: 14 * 86400},
		},
		{
			name:   "seconds given, zero included",
			script: `require ["vacation-seconds"]; vacation :seconds 0 "x";`,
			from:   "sender@example.org",
			want:   &interp.VacationResponse{Subject: "Automated reply", Body: "x", Days: 7, Handle: "x<default-subject><default-from><NO-MIME>", PeriodGiven: true},
		},
		{
			name:   "an empty subject is not given",
			script: `require ["vacation", "variables"]; set "s" ""; vacation :subject "${s}" "x";`,
			from:   "sender@example.org",
			want:   &interp.VacationResponse{Subject: "Automated reply", Body: "x", Days: 7, Handle: "x${s}<default-from><NO-MIME>"},
		},
		{
			name:   "own address matched whatever its case",
			script: `require ["vacation"]; vacation :addresses ["Me@Example.com"] "I'm on vacation.";`,
			from:   "me@example.com",
			want:   nil,
		},
		{
			name:   "no response to own address",
			script: `require ["vacation"]; vacation :addresses ["me@example.com"] "I'm on vacation.";`,
			from:   "me@example.com",
			want:   nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := sieve.DefaultOptions()
			opts.Lexer.Filename = "inline"
			parsed, err := sieve.Load(strings.NewReader(tc.script), opts)
			if err != nil {
				t.Fatal(err)
			}
			env := interp.EnvelopeStatic{From: tc.from, To: "recipient@example.com"}
			data := sieve.NewRuntimeData(parsed, interp.DummyPolicy{}, env, interp.MessageStatic{})
			if err := parsed.Execute(context.Background(), data); err != nil {
				t.Fatal(err)
			}
			got, ok := data.VacationResponses[tc.from]
			if tc.want == nil {
				if ok {
					t.Fatalf("a response was recorded for the script's own address: %+v", got)
				}
				return
			}
			if !ok {
				t.Fatalf("no response recorded for %s; responses: %+v", tc.from, data.VacationResponses)
			}
			got.FccFlags = nil // not set by any case; the field is not comparable
			if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", *tc.want) {
				t.Errorf("response\n got %+v\nwant %+v", got, *tc.want)
			}
		})
	}
}

// TestVacationDirectly tests the vacation functionality directly using the Go API
func TestVacationDirectly(t *testing.T) {
	ctx := context.Background()

	// Test basic vacation command
	script := `require ["vacation"];
	
	vacation "I'm on vacation.";
	`

	opts := sieve.DefaultOptions()
	opts.Lexer.Filename = "inline"

	parsedScript, err := sieve.Load(strings.NewReader(script), opts)
	if err != nil {
		t.Fatal(err)
	}

	// Create runtime data with a static envelope
	env := interp.EnvelopeStatic{
		From: "sender@example.com",
		To:   "recipient@example.com",
	}

	data := sieve.NewRuntimeData(parsedScript, interp.DummyPolicy{}, env, interp.MessageStatic{})

	// Execute the script
	err = parsedScript.Execute(ctx, data)
	if err != nil {
		t.Fatal(err)
	}

	// Check that a vacation response was added
	if len(data.VacationResponses) != 1 {
		t.Fatalf("Expected 1 vacation response, got %d", len(data.VacationResponses))
	}

	// Check the response details
	resp, ok := data.VacationResponses["sender@example.com"]
	if !ok {
		t.Fatalf("No vacation response for sender@example.com")
	}
	if resp.Body != "I'm on vacation." {
		t.Errorf("Expected body 'I'm on vacation.', got '%s'", resp.Body)
	}
	if resp.Subject != "Automated reply" {
		t.Errorf("Expected subject 'Automated reply', got '%s'", resp.Subject)
	}
	if resp.Days != 7 {
		t.Errorf("Expected days 7, got %d", resp.Days)
	}
}

// Without :handle a vacation is its arguments as the script writes them (RFC
// 5230 4.7): another :subject is another vacation, and a :subject holding a
// variable is one vacation whatever the message makes of it.
func TestVacationDefaultHandle(t *testing.T) {
	handle := func(script, subject string) string {
		t.Helper()
		opts := sieve.DefaultOptions()
		parsed, err := sieve.Load(strings.NewReader(script), opts)
		if err != nil {
			t.Fatal(err)
		}
		env := interp.EnvelopeStatic{From: "bob@example.org", To: "me@example.com"}
		msg := interp.MessageStatic{Header: textproto.MIMEHeader{"Subject": {subject}}}
		data := sieve.NewRuntimeData(parsed, interp.DummyPolicy{}, env, msg)
		if err := parsed.Execute(context.Background(), data); err != nil {
			t.Fatal(err)
		}
		r, ok := data.VacationResponses["bob@example.org"]
		if !ok {
			t.Fatal("no response recorded")
		}
		return r.Handle
	}
	a := handle(`require "vacation"; vacation :subject "Away" "Back Monday.";`, "Hi")
	if b := handle(`require "vacation"; vacation :subject "Out of office" "Back Monday.";`, "Hi"); a == b {
		t.Errorf("two subjects, one handle %q", a)
	}
	if b := handle(`require "vacation"; vacation :subject "Away" "Back Tuesday.";`, "Hi"); a == b {
		t.Errorf("two reasons, one handle %q", a)
	}
	if b := handle(`require "vacation"; vacation :subject "Away" :mime "Back Monday.";`, "Hi"); a == b {
		t.Errorf(":mime did not change the handle %q", a)
	}
	re := `require ["vacation", "variables"]; if header :matches "Subject" "*" { set "s" "${1}"; } vacation :subject "Re: ${s}" "Away.";`
	if x, y := handle(re, "first"), handle(re, "second"); x != y {
		t.Errorf("a variable subject made two handles: %q, %q", x, y)
	}
	if h := handle(`require "vacation"; vacation :handle "mine" "x";`, "Hi"); h != "mine" {
		t.Errorf("explicit handle became %q", h)
	}
}

// TestVacationNullSender: a message with the null envelope sender gets no
// response (RFC 5230 4.6), and the rest of the script still runs.
func TestVacationNullSender(t *testing.T) {
	script := `require ["vacation", "fileinto"]; vacation "I'm on vacation."; fileinto "Kept";`
	opts := sieve.DefaultOptions()
	opts.Lexer.Filename = "inline"
	parsed, err := sieve.Load(strings.NewReader(script), opts)
	if err != nil {
		t.Fatal(err)
	}
	env := interp.EnvelopeStatic{From: "", To: "recipient@example.com"}
	data := sieve.NewRuntimeData(parsed, interp.DummyPolicy{}, env, interp.MessageStatic{})
	if err := parsed.Execute(context.Background(), data); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(data.VacationResponses) != 0 {
		t.Errorf("a response was recorded for the null sender: %+v", data.VacationResponses)
	}
	var filed []string
	for _, a := range data.AppliedActions {
		if f, ok := a.(interp.ActionFileInto); ok {
			filed = append(filed, f.Mailbox)
		}
	}
	if len(filed) != 1 || filed[0] != "Kept" {
		t.Errorf("fileinto after vacation: got %v, want [Kept]", filed)
	}
	if data.ImplicitKeep {
		t.Error("implicit keep is still on after fileinto")
	}
}
