package gmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/node"
)

const (
	// ModifyEmailType is the type of the reaction that labels or reads an email.
	ModifyEmailType = "gmail.modify_email"

	paramAddLabel   = "add_label"
	paramMarkAsRead = "mark_as_read"
	keyLabels       = "labels"

	// maxLabelRunes is the longest label name Gmail accepts.
	maxLabelRunes = 225
	// unreadLabel is the label Gmail removes to mark a message as read.
	unreadLabel = "UNREAD"
)

var (
	// errMessageNotFound is wrapped by the error of a step whose message does
	// not exist in the mailbox of the user: deleted, or belonging to another
	// account, which Gmail does not tell apart.
	errMessageNotFound = errors.New("gmail: the message does not exist in this mailbox")
	// errLabelNotFound is wrapped by the error of a step whose label does not
	// exist: the reaction never creates one in the mailbox of the user.
	errLabelNotFound = errors.New("gmail: the label does not exist in this mailbox")
)

var modifyEmailDefinition = node.Definition{
	Type:        ModifyEmailType,
	Kind:        node.KindReaction,
	Name:        "Label an email or mark it as read",
	Description: "Adds a label to an email of your Gmail account, marks it as read, or both.",
	Params: []node.Param{
		{Name: keyMessageID, Type: node.TypeString, Required: true, Description: "The id of the email, usually {{ trigger.message_id }}."},
		{Name: paramAddLabel, Type: node.TypeString, Description: "The name of a label that already exists. Required unless the email is marked as read."},
		{Name: paramMarkAsRead, Type: node.TypeBoolean, Description: "Remove the email from the unread ones."},
	},
	Keys: []string{keyLabels, keyMessageID},
}

// ModifyEmail is the node gmail.modify_email: it adds a label to one email of
// the user's Gmail account, marks it as read, or both. Gmail leaves an email
// that already has the label, or is already read, as it is, so running the step
// twice changes nothing and a retry is harmless.
type ModifyEmail struct {
	baseURL string // of the Gmail API of the user "me"; tests replace it
}

// NewModifyEmail returns the node that calls Gmail's users.messages.modify.
func NewModifyEmail() ModifyEmail { return ModifyEmail{baseURL: defaultBaseURL} }

func (ModifyEmail) Definition() node.Definition { return modifyEmailDefinition }

// Validate refuses a step that does nothing (no label and not marked as read),
// and a label name that is blank, longer than maxLabelRunes or holds U+0000. A
// name holding a {{ }} reference is checked by Execute, once resolved.
func (ModifyEmail) Validate(params node.Values) []node.FieldError {
	errs := node.CheckParams(modifyEmailDefinition, params)
	if len(errs) > 0 {
		return errs
	}
	label, hasLabel := params[paramAddLabel].(string)
	hasLabel = hasLabel && !node.Missing(params, paramAddLabel)
	read, err := markAsRead(params)
	switch {
	case err != nil:
		errs = append(errs, node.FieldError{Param: paramMarkAsRead, Message: err.Error()})
	case !hasLabel && !read:
		errs = append(errs, node.FieldError{Param: paramAddLabel, Message: "is required unless mark_as_read is true"})
	}
	if hasLabel && !node.HasReference(label) {
		if problem := labelProblem(label); problem != "" {
			errs = append(errs, node.FieldError{Param: paramAddLabel, Message: problem})
		}
	}
	return errs
}

// labelProblem says why name is no label name, or returns "".
func labelProblem(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "is empty"
	case utf8.RuneCountInString(name) > maxLabelRunes:
		return fmt.Sprintf("is longer than %d characters", maxLabelRunes)
	case node.HasNUL(name):
		return "holds the character U+0000, which cannot be stored"
	}
	return ""
}

// markAsRead reads the parameter: a boolean, or the text a reference resolved
// to. An absent one is false.
func markAsRead(params node.Values) (bool, error) {
	switch v := params[paramMarkAsRead].(type) {
	case nil:
		return false, nil
	case bool:
		return v, nil
	case string:
		if v == "" || node.HasReference(v) {
			return false, nil
		}
		read, err := strconv.ParseBool(v)
		if err != nil {
			return false, errors.New("is neither true nor false")
		}
		return read, nil
	}
	return false, errors.New("is neither true nor false")
}

// Execute adds the label and marks the email as read, in one call to Gmail,
// then publishes the id of the email and the ids of its labels after the call,
// separated by commas. A label is found by its name, case aside, and never
// created.
func (m ModifyEmail) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	id, _ := in.Params[keyMessageID].(string)
	if strings.TrimSpace(id) == "" || node.HasNUL(id) {
		return nil, fmt.Errorf("gmail: %s is empty or holds U+0000", keyMessageID)
	}
	name, _ := in.Params[paramAddLabel].(string)
	if node.Missing(in.Params, paramAddLabel) {
		name = ""
	} else if problem := labelProblem(name); problem != "" {
		return nil, fmt.Errorf("gmail: %s %s", paramAddLabel, problem)
	}
	read, err := markAsRead(in.Params)
	if err != nil {
		return nil, fmt.Errorf("gmail: %s %w", paramMarkAsRead, err)
	}
	if name == "" && !read {
		return nil, fmt.Errorf("gmail: neither %s nor %s is given", paramAddLabel, paramMarkAsRead)
	}
	token, err := accessToken(ctx, in)
	if err != nil {
		return nil, err
	}

	change := map[string][]string{}
	if name != "" {
		labelID, err := m.labelID(ctx, in, token, name)
		if err != nil {
			return nil, err
		}
		change["addLabelIds"] = []string{labelID}
	}
	if read {
		change["removeLabelIds"] = []string{unreadLabel}
	}
	payload, err := json.Marshal(change)
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/messages/"+url.PathEscape(id)+"/modify", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	answer, err := call(ctx, in.HTTP, token, req)
	if err != nil {
		return nil, notFound(err, errMessageNotFound)
	}
	var modified struct {
		ID       string   `json:"id"`
		LabelIDs []string `json:"labelIds"`
	}
	if err := json.Unmarshal(answer, &modified); err != nil || modified.ID == "" {
		return nil, errors.New("gmail answered 200 without the id of the message")
	}
	return node.Values{keyMessageID: modified.ID, keyLabels: strings.Join(modified.LabelIDs, ",")}, nil
}

// labelID finds the id of the label called name, or errLabelNotFound.
func (m ModifyEmail) labelID(ctx context.Context, in node.Input, token, name string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.baseURL+"/labels", nil)
	if err != nil {
		return "", fmt.Errorf("gmail: %w", err)
	}
	answer, err := call(ctx, in.HTTP, token, req)
	if err != nil {
		return "", err
	}
	var labels struct {
		Labels []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal(answer, &labels); err != nil {
		return "", fmt.Errorf("gmail: the list of labels: %w: %w", errUnreadable, err)
	}
	for _, l := range labels.Labels {
		if strings.EqualFold(l.Name, name) {
			return l.ID, nil
		}
	}
	return "", errLabelNotFound
}

// notFound wraps sentinel around the error of Gmail answering 404.
func notFound(err, sentinel error) error {
	var api *apiError
	if errors.As(err, &api) && api.status == http.StatusNotFound {
		return fmt.Errorf("%w: %w", sentinel, err)
	}
	return err
}
