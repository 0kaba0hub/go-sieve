package interp

import (
	"context"
	"fmt"
	"strings"
)

// VacationResponse represents an autoresponse to be sent.
type VacationResponse struct {
	// From is the address to be used in the From header of the autoresponse.
	From string

	// Subject is the subject to be used in the autoresponse.
	Subject string

	// Body is the message body to be used in the autoresponse.
	Body string

	// IsMime indicates that the body is a MIME-formatted message.
	IsMime bool

	// Handle is a handle that uniquely identifies this vacation action.
	Handle string

	// Days specifies the minimum number of days between autoresponses to the same sender.
	// Zero means :seconds is used instead; see Seconds.
	Days int

	// Seconds specifies the minimum interval in seconds between autoresponses (RFC 6131).
	// Zero means :days is used instead; see Days.
	Seconds int

	// Fcc is the mailbox where a copy of the auto-reply should be filed (RFC 8580).
	// Empty string means no filing.
	Fcc string

	// FccFlags are the IMAP flags to set on the filed copy (requires imap4flags).
	FccFlags Flags

	// FccCreate indicates the mailbox should be created if it doesn't exist (requires mailbox).
	FccCreate bool

	// FccSpecialUse is the special-use attribute used to locate the target mailbox (requires special-use).
	FccSpecialUse string

	// Addresses are the :addresses the script gave: more addresses that are
	// the user's, for the caller to match the message's recipients against.
	Addresses []string

	// SubjectGiven is false when the script gave no :subject or an empty one;
	// Subject then holds the library's default.
	SubjectGiven bool

	// PeriodGiven reports a :days or :seconds in the script; PeriodSeconds is
	// that period in seconds, as given, for the caller to bound.
	PeriodGiven   bool
	PeriodSeconds int
}

// CmdVacation represents the vacation command as defined in RFC 5230.
type CmdVacation struct {
	// Days specifies the minimum number of days between autoresponses to the same sender.
	// Default is 7 days if not specified.
	Days int

	// Subject specifies the subject to be used in the autoresponse.
	// Default is "Automated reply" if not specified.
	Subject string

	// From specifies the address to be used in the From header of the autoresponse.
	// If not specified, the implementation should choose a sensible default.
	From string

	// Addresses specifies additional addresses that are considered "my" addresses.
	// These addresses will not trigger an autoresponse.
	Addresses []string

	// Mime indicates that the reason string is a MIME-formatted message.
	Mime bool

	// Handle specifies a handle that uniquely identifies this vacation action.
	// This can be used to manage multiple vacation responses.
	Handle string

	// Reason is the message body to be used in the autoresponse.
	Reason string

	// Seconds specifies the minimum interval in seconds between autoresponses (RFC 6131).
	// Mutually exclusive with Days; zero means not set.
	Seconds int

	// Fcc is the mailbox where a copy of the auto-reply should be filed (RFC 8580).
	Fcc string

	// FccFlags are the IMAP flags to set on the filed copy (requires imap4flags).
	FccFlags Flags

	// FccCreate indicates the target mailbox should be created if it doesn't exist (requires mailbox).
	FccCreate bool

	// FccSpecialUse is the special-use attribute used to locate the target mailbox (requires special-use).
	FccSpecialUse string

	// DaysGiven and SecondsGiven report which period tag the script used.
	DaysGiven    bool
	SecondsGiven bool

	// defaultHandle stands in for :handle when the script gave none: the
	// arguments as written, never expanded (defaultVacationHandle).
	defaultHandle string
}

// defaultVacationHandle is the handle of a vacation without :handle (RFC 5230
// 4.7): the reason, :subject, :from and :mime as the script writes them, so
// two different vacations answer a sender each, while one whose :subject
// holds a variable stays one vacation whatever the variable expands to.
func defaultVacationHandle(c CmdVacation) string {
	subject, from, kind := "<default-subject>", "<default-from>", "<NO-MIME>"
	if c.Subject != "" {
		subject = c.Subject
	}
	if c.From != "" {
		from = c.From
	}
	if c.Mime {
		kind = "<MIME>"
	}
	return c.Reason + subject + from + kind
}

// Execute implements the vacation command as defined in RFC 5230.
func (c CmdVacation) Execute(ctx context.Context, d *RuntimeData) error {
	// Expand variables in all string fields
	subject := expandVars(d, c.Subject)
	subjectGiven := subject != ""
	if subject == "" {
		subject = "Automated reply"
	}

	from := expandVars(d, c.From)
	reason := expandVars(d, c.Reason)
	handle := expandVars(d, c.Handle)
	if c.Handle == "" {
		handle = c.defaultHandle
	}
	if handle == "" {
		handle = "default"
	}

	addresses := expandVarsList(d, c.Addresses)

	// Get the sender's address from the message
	// We'll use the envelope from address as the sender
	sender := d.Envelope.EnvelopeFrom()
	if sender == "" {
		return fmt.Errorf("vacation: failed to get sender from envelope")
	}

	// Check if the sender is in the list of "my" addresses
	for _, addr := range addresses {
		if strings.EqualFold(addr, sender) {
			// Don't send autoresponse to our own addresses
			return nil
		}
	}

	if d.VacationResponses == nil {
		d.VacationResponses = make(map[string]VacationResponse)
	}

	resp := VacationResponse{
		From:          from,
		Subject:       subject,
		Body:          reason,
		IsMime:        c.Mime,
		Handle:        handle,
		Fcc:           expandVars(d, c.Fcc),
		FccFlags:      c.FccFlags,
		FccCreate:     c.FccCreate,
		FccSpecialUse: expandVars(d, c.FccSpecialUse),
		Addresses:     addresses,
		SubjectGiven:  subjectGiven,
	}
	switch {
	case c.SecondsGiven:
		resp.PeriodGiven, resp.PeriodSeconds = true, c.Seconds
	case c.DaysGiven:
		resp.PeriodGiven, resp.PeriodSeconds = true, c.Days*24*60*60
	}
	if c.Seconds > 0 {
		resp.Seconds = c.Seconds
	} else {
		days := c.Days
		if days <= 0 {
			days = 7
		}
		resp.Days = days
	}

	d.VacationResponses[sender] = resp

	return nil
}
